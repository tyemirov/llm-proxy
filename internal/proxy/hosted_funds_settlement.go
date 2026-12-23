package proxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/MarkoPoloResearchLab/ledger/pkg/ledger"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	fundsSettlementInsufficient = "settlement_insufficient_funds"
	fundsResolutionAbsorbed     = "failed_work_absorbed"
)

type managedFundsSettlementRecord struct {
	RequestID                  string                        `gorm:"primaryKey"`
	Reservation                managedFundsReservationRecord `gorm:"belongsTo:Reservation;foreignKey:RequestID;references:RequestID;constraint:OnDelete:RESTRICT"`
	BillingAccountID           string                        `gorm:"not null;index"`
	BillingAccount             managedBillingAccountRecord   `gorm:"foreignKey:BillingAccountID;references:ID;constraint:OnDelete:RESTRICT"`
	ChargeNumerator            string                        `gorm:"not null"`
	ChargeDenominator          string                        `gorm:"not null"`
	AdjustmentIDs              []byte                        `gorm:"not null"`
	SettledCents               int64                         `gorm:"not null;check:settled_cents >= 0"`
	RemainderBeforeNumerator   string                        `gorm:"not null"`
	RemainderBeforeDenominator string                        `gorm:"not null"`
	RemainderAfterNumerator    string                        `gorm:"not null"`
	RemainderAfterDenominator  string                        `gorm:"not null"`
	CreatedAt                  time.Time                     `gorm:"not null"`
}

// The journal owns this transaction and its delivery acknowledgment. Completed
// work settles after every attempt has a final, bounded customer charge.
func deliverHostedFunds(transaction *gorm.DB, observation managedJournalObservationRecord) error {
	charge, err := rateJournalObservation(transaction, observation)
	if err != nil {
		return err
	}
	if err := recordHostedFundsExposure(transaction, charge.BillingAccountID, charge.RequestID, charge.authorizedMaximum, observation.ObservedAt); err != nil {
		return err
	}
	return settleHostedFunds(transaction, charge.RequestID, observation.ObservedAt)
}

func settleHostedFunds(transaction *gorm.DB, requestID string, now time.Time) error {
	var request managedJournalRequestRecord
	if err := transaction.Where("id = ?", requestID).First(&request).Error; err != nil {
		return fmt.Errorf("read settlement request %s: %w", requestID, err)
	}
	lock := lockManagedBillingAccount(transaction, request.BillingAccountID)
	if lock.Error != nil {
		return fmt.Errorf("lock settlement account %s: %w", request.BillingAccountID, lock.Error)
	}
	var reservation managedFundsReservationRecord
	if err := transaction.Where("request_id = ? AND billing_account_id = ?", request.ID, request.BillingAccountID).First(&reservation).Error; err != nil {
		return fmt.Errorf("read settlement reservation %s: %w", request.ID, err)
	}
	if reservation.State == fundsReservationSettled || reservation.State == fundsReservationReconciliation {
		return nil
	}
	if reservation.State != fundsReservationHeld {
		return fmt.Errorf("request %s has no held reservation", request.ID)
	}
	// Provider usage can arrive before the request ends. Only the final request
	// state selects the settlement.
	switch request.State {
	case journalRequestCompleted:
		if request.ResultPublishedAt == nil {
			return nil
		}
	case journalRequestFailed:
		if !cancelledByCustomer(request) {
			return absorbHostedFunds(transaction, reservation, now)
		}
	case journalRequestUncertain:
		if request.ExecutionKind == journalExecutionMedia {
			// An uncertain media operation can still own a provider result.
			return nil
		}
		return absorbHostedFunds(transaction, reservation, now)
	default:
		return nil
	}
	var charges []managedChargeRecord
	if err := transaction.Where("request_id = ? AND billing_account_id = ?", request.ID, request.BillingAccountID).Order("id").Find(&charges).Error; err != nil {
		return fmt.Errorf("read settlement charges %s: %w", request.ID, err)
	}
	dispatched, err := countDispatchedAttempts(transaction, request.ID)
	if err != nil {
		return err
	}
	if unresolved := unresolvedChargeState(charges); unresolved != "" {
		if request.State == journalRequestFailed && unresolved != chargeLimitUnresolved {
			previews, err := countMediaPreviews(transaction, request)
			if err != nil {
				return err
			}
			if previews == 0 {
				// A cancellation without measured usage has no customer charge.
				return absorbHostedFunds(transaction, reservation, now)
			}
		}
		return retainHostedFundsForReconciliation(transaction, reservation, unresolved, now)
	}
	if int64(len(charges)) != dispatched || dispatched == 0 {
		return nil
	}
	total := new(big.Rat)
	creditIDs := []string{}
	reader := &gormManagedTenantDatabase{database: transaction}
	for _, charge := range charges {
		rating, err := decodeRetainedCharge(charge)
		if err != nil {
			return err
		}
		credits, err := reader.billingChargeAdjustments(transaction.Statement.Context, request.BillingAccountID, []string{charge.ID})
		if err != nil {
			return err
		}
		for _, credit := range credits {
			creditIDs = append(creditIDs, credit.ID)
		}
		net, err := netCustomerCharge(rating.customerAmount, credits)
		if err != nil {
			return err
		}
		total.Add(total, net)
	}
	// Roll back the release with the rejected charge before retaining a deficit.
	// The outer delivery transaction still owns the usage evidence and case.
	err = transaction.Transaction(func(settlement *gorm.DB) error {
		return commitHostedFundsSettlement(settlement, reservation, total, creditIDs, now)
	})
	if errors.Is(err, ledger.ErrInsufficientFunds) {
		return retainHostedFundsForReconciliation(transaction, reservation, fundsSettlementInsufficient, now)
	}
	return err
}

// unresolvedChargeState selects a charge above its limit before other states.
func unresolvedChargeState(charges []managedChargeRecord) string {
	unresolved := ""
	for _, charge := range charges {
		if charge.State == chargeLimitUnresolved {
			return charge.State
		}
		if charge.State != chargeRated {
			unresolved = charge.State
		}
	}
	return unresolved
}

// countMediaPreviews reads the partial outputs that the customer already owns.
func countMediaPreviews(transaction *gorm.DB, request managedJournalRequestRecord) (int64, error) {
	var previews int64
	if request.ExecutionKind != journalExecutionMedia {
		return previews, nil
	}
	if err := transaction.Model(&mediaOperationPartialReferenceRecord{}).Where("operation_id = ?", request.ExecutionID).Count(&previews).Error; err != nil {
		return 0, fmt.Errorf("read partial outputs of request %s: %w", request.ID, err)
	}
	return previews, nil
}

func cancelledByCustomer(request managedJournalRequestRecord) bool {
	return request.State == journalRequestFailed && (request.FailureCode == journalFailureCustomerCancelled || request.FailureCode == journalFailureOperationCancelled)
}

// countDispatchedAttempts excludes an attempt that never left upstream admission.
func countDispatchedAttempts(transaction *gorm.DB, requestID string) (int64, error) {
	var dispatched int64
	if err := transaction.Model(&managedJournalAttemptRecord{}).Where("request_id = ? AND (state <> ? OR dispatch_at IS NOT NULL)", requestID, journalAttemptPrepared).Count(&dispatched).Error; err != nil {
		return 0, fmt.Errorf("count dispatched attempts for request %s: %w", requestID, err)
	}
	return dispatched, nil
}

// absorbHostedFunds returns the complete hold of failed work and closes its
// cases. The known provider cost becomes platform exposure.
func absorbHostedFunds(transaction *gorm.DB, reservation managedFundsReservationRecord, now time.Time) error {
	creditIDs, err := retainedChargeCreditIDs(transaction, reservation.RequestID)
	if err != nil {
		return err
	}
	if err := commitHostedFundsSettlement(transaction, reservation, new(big.Rat), creditIDs, now); err != nil {
		return err
	}
	if err := transaction.Model(&managedJournalCaseRecord{}).Where("request_id = ? AND resolved_at IS NULL", reservation.RequestID).
		Updates(map[string]any{"resolved_at": now, "resolution": fundsResolutionAbsorbed}).Error; err != nil {
		return fmt.Errorf("close cases of absorbed request %s: %w", reservation.RequestID, err)
	}
	return recordHostedFundsExposure(transaction, reservation.BillingAccountID, reservation.RequestID, new(big.Rat), now)
}

// absorbedHostedFunds selects the automatic zero settlements of failed work.
// An operator decision has its own retained record.
func absorbedHostedFunds(transaction *gorm.DB) *gorm.DB {
	failed := transaction.Model(&managedJournalRequestRecord{}).Select("id").Where("state IN ?", []journalRequestState{journalRequestFailed, journalRequestUncertain})
	decided := transaction.Model(&managedFundsResolutionRecord{}).Select("request_id")
	return transaction.Model(&managedFundsSettlementRecord{}).Where("charge_numerator = ? AND request_id IN (?) AND request_id NOT IN (?)", "0", failed, decided)
}

// retainedChargeCreditIDs lists the credits that a final amount includes.
// Later credits cannot apply the same financial reduction twice.
func retainedChargeCreditIDs(transaction *gorm.DB, requestID string) ([]string, error) {
	creditIDs := []string{}
	charges := transaction.Model(&managedChargeRecord{}).Select("id").Where("request_id = ?", requestID)
	if err := transaction.Model(&managedChargeAdjustmentRecord{}).Where("charge_id IN (?)", charges).Order("id").Pluck("id", &creditIDs).Error; err != nil {
		return nil, fmt.Errorf("read credits of request %s: %w", requestID, err)
	}
	return creditIDs, nil
}

func commitHostedFundsSettlement(transaction *gorm.DB, reservation managedFundsReservationRecord, total *big.Rat, creditIDs []string, now time.Time) error {
	var financial managedFundsAccountRecord
	if err := transaction.Where("billing_account_id = ?", reservation.BillingAccountID).First(&financial).Error; err != nil {
		return fmt.Errorf("read settlement account %s: %w", reservation.BillingAccountID, err)
	}
	cents, remainder, err := settleUSDCents(total, ExactMoney{Numerator: financial.RemainderNumerator, Denominator: financial.RemainderDenominator})
	if err != nil {
		return fmt.Errorf("calculate settlement %s: %w", reservation.RequestID, err)
	}
	if cents > reservation.MaximumCents {
		return retainHostedFundsForReconciliation(transaction, reservation, chargeLimitUnresolved, now)
	}
	if err := postHostedFundsSettlement(transaction, reservation, cents, now); err != nil {
		return err
	}
	encodedCreditIDs, _ := json.Marshal(creditIDs)
	exact := ratingMoney(total)
	settlement := managedFundsSettlementRecord{RequestID: reservation.RequestID, BillingAccountID: reservation.BillingAccountID,
		ChargeNumerator: exact.Numerator, ChargeDenominator: exact.Denominator, AdjustmentIDs: encodedCreditIDs, SettledCents: cents,
		RemainderBeforeNumerator: financial.RemainderNumerator, RemainderBeforeDenominator: financial.RemainderDenominator,
		RemainderAfterNumerator: remainder.Numerator, RemainderAfterDenominator: remainder.Denominator, CreatedAt: now}
	if err := transaction.Omit(clause.Associations).Create(&settlement).Error; err != nil {
		return fmt.Errorf("retain settlement %s: %w", reservation.RequestID, err)
	}
	if err := transaction.Model(&financial).Updates(map[string]any{"remainder_numerator": remainder.Numerator, "remainder_denominator": remainder.Denominator}).Error; err != nil {
		return fmt.Errorf("retain settlement remainder %s: %w", reservation.RequestID, err)
	}
	if err := adjustHostedTenantUsage(transaction, reservation.BillingAccountID, reservation.RequestID, total); err != nil {
		return err
	}
	return updateHostedFundsReservation(transaction, reservation, fundsReservationSettled, now)
}

func postHostedFundsSettlement(transaction *gorm.DB, reservation managedFundsReservationRecord, cents int64, now time.Time) error {
	account, err := newHostedLedgerAccount(transaction, reservation.BillingAccountID, now)
	if err != nil {
		return err
	}
	metadata := newHostedLedgerMetadata(hostedLedgerRequestMetadata{RequestID: reservation.RequestID})
	if reservation.MaximumCents > 0 {
		input, err := newHostedLedgerReleaseInput(reservation.RequestID, "settle-release:"+reservation.RequestID)
		if err != nil {
			return fmt.Errorf("construct ledger release for request %s: %w", reservation.RequestID, err)
		}
		if err := account.service.Release(transaction.Statement.Context, account.tenant, account.user, account.namespace, input.reservation, input.key, metadata); err != nil {
			return fmt.Errorf("release settled reservation %s: %w", reservation.RequestID, err)
		}
	}
	if cents > 0 {
		// The amount is positive and the generated key always has its prefix.
		input, _ := newHostedLedgerAmountInput(cents, "settle-charge:"+reservation.RequestID)
		if err := account.service.Spend(transaction.Statement.Context, account.tenant, account.user, account.namespace, input.amount, input.key, metadata); err != nil {
			return fmt.Errorf("post settled charge %s: %w", reservation.RequestID, err)
		}
	}
	return nil
}

func updateHostedFundsReservation(transaction *gorm.DB, reservation managedFundsReservationRecord, state string, now time.Time) error {
	result := transaction.Model(&managedFundsReservationRecord{}).Where("request_id = ? AND revision = ?", reservation.RequestID, reservation.Revision).
		Updates(map[string]any{"state": state, "revision": reservation.Revision + 1, "updated_at": now})
	if result.Error != nil {
		return fmt.Errorf("update funds reservation %s: %w", reservation.RequestID, result.Error)
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("update funds reservation %s: %w", reservation.RequestID, errUsageJournalConflict)
	}
	return nil
}

func retainHostedFundsForReconciliation(transaction *gorm.DB, reservation managedFundsReservationRecord, reason string, now time.Time) error {
	record := managedJournalCaseRecord{ID: journalCaseIDPrefix + sha256Hex(reservation.RequestID + ":" + reason)[:32], RequestID: reservation.RequestID, Reason: reason, CreatedAt: now}
	if err := transaction.Omit(clause.Associations).Clauses(clause.OnConflict{DoNothing: true}).Create(&record).Error; err != nil {
		return fmt.Errorf("retain financial case for request %s: %w", reservation.RequestID, err)
	}
	return updateHostedFundsReservation(transaction, reservation, fundsReservationReconciliation, now)
}
