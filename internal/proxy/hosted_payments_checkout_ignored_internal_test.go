package proxy

import (
	"testing"
)

func TestHostedPaymentsCheckoutIgnoredWritesKeepServiceAndRecover(t *testing.T) {
	for _, scenario := range []struct {
		name, condition string
		creates         int64
	}{
		{"dispatch-intent", "NEW.transaction_dispatched_at IS NOT NULL", 0},
		{"uncertain-outcome", "NEW.state = 'reconciliation_required'", 1},
		{"delivery-completion", "NEW.state = 'delivered'", 1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			fixture := newCheckoutRecoveryFixture(t)
			before := fixture.funds(t)
			if scenario.name == "uncertain-outcome" {
				fixture.processor.dropResponse.Store(true)
			}
			if err := fixture.database.database.Exec("CREATE TRIGGER ignore_checkout_write BEFORE UPDATE ON managed_payment_delivery_records WHEN " + scenario.condition + " BEGIN SELECT RAISE(IGNORE); END").Error; err != nil {
				t.Fatal(err)
			}
			fixture.failStartup(t, errFundingConflict.Error())
			fixture.assertUnavailable(t, before, scenario.creates)
			if err := fixture.database.database.Exec("DROP TRIGGER ignore_checkout_write").Error; err != nil {
				t.Fatal(err)
			}
			fixture.processor.dropResponse.Store(false)
			fixture.recover(t, before)
		})
	}
}
