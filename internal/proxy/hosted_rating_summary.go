package proxy

import (
	"context"
	"fmt"
	"math/big"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const managementRequestChargeSummaryPath = managementJournalRequestPath + "/charge-summary"

type requestChargeSummaryState string

const (
	requestChargePending    requestChargeSummaryState = "pending"
	requestChargeUnresolved requestChargeSummaryState = "unresolved"
	requestChargeRated      requestChargeSummaryState = "rated"
)

type requestChargeSummary struct {
	customerAmount          *big.Rat
	netCustomerAmount       *big.Rat
	knownProviderCost       *big.Rat
	knownCustomerQuote      *big.Rat
	retainedCustomerCredits *big.Rat
	providerCostComplete    bool
	RequestID               string                    `json:"request_id"`
	State                   requestChargeSummaryState `json:"state"`
	AttemptCount            int64                     `json:"attempt_count"`
	ChargeCount             int64                     `json:"charge_count"`
	ProviderCost            *ExactMoney               `json:"provider_cost"`
	CustomerCharge          *ExactMoney               `json:"customer_charge"`
	CustomerCredits         *ExactMoney               `json:"customer_credits"`
	NetCustomerCharge       *ExactMoney               `json:"net_customer_charge"`
}

// One SQLite read transaction gives the request, attempts, charges, and credits
// one snapshot. Charge pages limit the number of attempts held in memory.
func (database *gormManagedTenantDatabase) billingRequestChargeSummary(ctx context.Context, accountID, requestID string) (requestChargeSummary, error) {
	var summary requestChargeSummary
	err := database.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		reader := &gormManagedTenantDatabase{database: transaction}
		var err error
		summary, err = reader.billingUsageChargeSummary(ctx, accountID, requestID)
		if err != nil {
			return err
		}
		var corrections []managedFundsCorrectionRecord
		if err := transaction.Where("billing_account_id = ? AND request_id = ?", accountID, requestID).Find(&corrections).Error; err != nil {
			return fmt.Errorf("read request credits for %s: %w", requestID, err)
		}
		net := new(big.Rat).Set(summary.netCustomerAmount)
		for _, correction := range corrections {
			credit, err := decodeRetainedFundsCorrection(correction)
			if err != nil {
				return fmt.Errorf("read request credit %s: %w", correction.ID, err)
			}
			net.Sub(net, credit)
		}
		if summary.State == requestChargeRated {
			if net.Sign() < 0 {
				return fmt.Errorf("request %s credits exceed its customer charge", requestID)
			}
			credits, adjusted := ratingMoney(new(big.Rat).Sub(summary.customerAmount, net)), ratingMoney(net)
			summary.CustomerCredits, summary.NetCustomerCharge = &credits, &adjusted
		}
		return nil
	})
	if err != nil {
		return requestChargeSummary{}, fmt.Errorf("read customer charge summary for request %s: %w", requestID, err)
	}
	return summary, nil
}

// Usage totals retain the accepted charge and charge-level adjustments used by
// financial authorization. Later request credits affect the customer view.
func (database *gormManagedTenantDatabase) billingUsageChargeSummary(ctx context.Context, accountID, requestID string) (requestChargeSummary, error) {
	var summary requestChargeSummary
	err := database.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		reader := &gormManagedTenantDatabase{database: transaction}
		request, err := reader.journalRequest(ctx, accountID, requestID)
		if err != nil {
			return err
		}
		summary.RequestID = request.ID
		if err := transaction.Model(&managedJournalAttemptRecord{}).Where("request_id = ?", request.ID).Count(&summary.AttemptCount).Error; err != nil {
			return fmt.Errorf("count attempts for request %s: %w", request.ID, err)
		}
		provider, customer, net, quoted := new(big.Rat), new(big.Rat), new(big.Rat), new(big.Rat)
		providerComplete, customerComplete := true, true
		const batchSize = 100
		cursor := ""
		for {
			var records []managedChargeRecord
			if err := transaction.Where("billing_account_id = ? AND request_id = ? AND id > ?", accountID, request.ID, cursor).Order("id").Limit(batchSize).Find(&records).Error; err != nil {
				return fmt.Errorf("read charges for request %s: %w", request.ID, err)
			}
			ids := make([]string, 0, len(records))
			for _, record := range records {
				ids = append(ids, record.ID)
			}
			adjustments, err := reader.billingChargeAdjustments(ctx, accountID, ids)
			if err != nil {
				return err
			}
			byCharge := map[string][]managedChargeAdjustmentRecord{}
			for _, adjustment := range adjustments {
				byCharge[adjustment.ChargeID] = append(byCharge[adjustment.ChargeID], adjustment)
			}
			for _, record := range records {
				charge, err := chargeResponse(record, byCharge[record.ID])
				if err != nil {
					return fmt.Errorf("read charge %s for request %s: %w", record.ID, request.ID, err)
				}
				for _, amount := range []struct {
					total *big.Rat
					value *big.Rat
				}{{provider, charge.providerAmount}, {customer, charge.customerAmount}, {net, charge.netCustomerAmount}, {quoted, charge.quotedAmount}} {
					if amount.value == nil {
						continue
					}
					amount.total.Add(amount.total, amount.value)
				}
				providerComplete = providerComplete && charge.Rating.ProviderCost != nil
				customerComplete = customerComplete && charge.CustomerCharge != nil
				summary.ChargeCount++
				cursor = record.ID
			}
			if len(records) < batchSize {
				break
			}
		}
		if summary.ChargeCount > summary.AttemptCount {
			return fmt.Errorf("request %s has more charges than attempts", request.ID)
		}
		dispatched, err := countDispatchedAttempts(transaction, request.ID)
		if err != nil {
			return err
		}
		allRated := summary.ChargeCount == dispatched
		summary.customerAmount, summary.netCustomerAmount = customer, net
		summary.knownProviderCost = provider
		summary.knownCustomerQuote = quoted
		summary.retainedCustomerCredits = new(big.Rat).Sub(customer, net)
		summary.providerCostComplete = request.State != journalRequestAccepted && request.State != journalRequestExecuting && allRated && providerComplete
		switch request.State {
		case journalRequestAccepted, journalRequestExecuting:
			summary.State = requestChargePending
		case journalRequestFailed, journalRequestUncertain:
			free, err := readFailedRequestCharge(transaction, request, allRated && customerComplete, &summary)
			if err != nil {
				return err
			}
			if free {
				customer, net = new(big.Rat), new(big.Rat)
				summary.customerAmount, summary.netCustomerAmount = customer, net
			}
		case journalRequestCompleted:
			switch {
			case request.ResultPublishedAt == nil || !allRated:
				summary.State = requestChargePending
			case !customerComplete:
				summary.State = requestChargeUnresolved
			default:
				summary.State = requestChargeRated
			}
		default:
			return fmt.Errorf("request %s has an invalid journal state", request.ID)
		}
		if summary.State != requestChargePending && allRated && providerComplete {
			cost := ratingMoney(provider)
			summary.ProviderCost = &cost
		}
		if summary.State == requestChargeRated {
			gross, credits, adjusted := ratingMoney(customer), ratingMoney(new(big.Rat).Sub(customer, net)), ratingMoney(net)
			summary.CustomerCharge, summary.CustomerCredits, summary.NetCustomerCharge = &gross, &credits, &adjusted
		}
		return nil
	})
	if err != nil {
		return requestChargeSummary{}, fmt.Errorf("read charge summary for request %s: %w", requestID, err)
	}
	return summary, nil
}

// readFailedRequestCharge selects the summary state of failed or uncertain work.
// It reports whether the customer pays nothing.
func readFailedRequestCharge(transaction *gorm.DB, request managedJournalRequestRecord, measured bool, summary *requestChargeSummary) (bool, error) {
	summary.State = requestChargeUnresolved
	var reservation managedFundsReservationRecord
	if err := transaction.Where("request_id = ?", request.ID).Limit(1).Find(&reservation).Error; err != nil {
		return false, fmt.Errorf("read funds of failed request %s: %w", request.ID, err)
	}
	switch reservation.State {
	case fundsReservationHeld:
		summary.State = requestChargePending
	case fundsReservationReleased:
		summary.State = requestChargeRated
		return true, nil
	case fundsReservationSettled:
		var absorbed int64
		if err := absorbedHostedFunds(transaction).Where("request_id = ?", request.ID).Count(&absorbed).Error; err != nil {
			return false, fmt.Errorf("read settlement of failed request %s: %w", request.ID, err)
		}
		if absorbed != 0 || (measured && cancelledByCustomer(request)) {
			summary.State = requestChargeRated
		}
		return absorbed != 0, nil
	}
	return false, nil
}

func (service *managementService) getRequestChargeSummaryHandler() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		account, ok := service.ownedBillingAccount(ctx)
		if !ok {
			return
		}
		summary, err := service.store.database.billingRequestChargeSummary(ctx.Request.Context(), account.ID, ctx.Param("request_id"))
		if err != nil {
			writeUsageJournalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, summary)
	}
}
