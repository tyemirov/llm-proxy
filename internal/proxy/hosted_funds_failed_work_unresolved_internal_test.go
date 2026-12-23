package proxy

import "testing"

// The order of the charges does not select the settlement of a request.
func TestHostedFundsUnresolvedChargePrefersLimit(t *testing.T) {
	rated, unknown, limit := managedChargeRecord{State: chargeRated}, managedChargeRecord{State: chargeUsageUnresolved}, managedChargeRecord{State: chargeLimitUnresolved}
	for _, scenario := range []struct {
		name    string
		charges []managedChargeRecord
		want    string
	}{
		{"no charge", nil, ""},
		{"rated", []managedChargeRecord{rated}, ""},
		{"unknown after rated", []managedChargeRecord{rated, unknown}, chargeUsageUnresolved},
		{"limit before unknown", []managedChargeRecord{limit, unknown}, chargeLimitUnresolved},
		{"limit after unknown", []managedChargeRecord{unknown, limit}, chargeLimitUnresolved},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			if got := unresolvedChargeState(scenario.charges); got != scenario.want {
				t.Fatalf("state=%q want=%q", got, scenario.want)
			}
		})
	}
}
