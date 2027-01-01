package main

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestHiggsEvaluationGrantRejectsUnstructuredYAML(t *testing.T) {
	for _, value := range []string{"reader", "[1]", "[false]", "[null]", "[{tenant: owner}]"} {
		reader := viper.New()
		reader.SetConfigType("yaml")
		if err := reader.ReadConfig(strings.NewReader("server:\n  higgs_evaluation_tenant_ids: " + value)); err != nil {
			t.Fatal(err)
		}
		if err := validateExplicitConfiguration(reader); err == nil || !strings.Contains(err.Error(), "higgs_evaluation_tenant_ids") {
			t.Errorf("accepted %q or lost field location: %v", value, err)
		}
	}
}

func TestHiggsEvaluationStartupGrants(t *testing.T) {
	const first = "managed-123456789abcdef0123456789abcdef0"
	for _, test := range []struct {
		ids   string
		valid bool
	}{
		{"[]", true},
		{"[" + first + ", preserved-tenant]", true},
		{"[" + first + ", " + first + "]", false},
		{"['']", false}, {"[' " + first + "']", false}, {"['*']", false}, {"[reader/one]", false},
	} {
		t.Run(test.ids, func(t *testing.T) {
			contents := "server:\n  higgs_evaluation_tenant_ids: " + test.ids + "\n" + completeManagementYAML()
			configuration, err := loadRuntimeConfiguration(writeTestConfig(t, t.TempDir(), contents))
			if !test.valid {
				if err == nil || !strings.Contains(err.Error(), "higgs_evaluation_tenant_ids") {
					t.Fatalf("invalid grant: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if ids := configuration.HiggsEvaluationTenantIDs; test.ids == "[]" && len(ids) != 0 || test.ids != "[]" && (len(ids) != 2 || ids[0] != first || ids[1] != "preserved-tenant") {
				t.Errorf("grants=%q", ids)
			}
		})
	}
}

func TestHiggsEvaluationRefusesHostedConfiguration(t *testing.T) {
	for _, scope := range []string{
		"model: higgs-tts-3, operation: speech_generation",
		"model: whisper-base, operation: voice_extraction",
	} {
		contents := "server:\n  higgs_evaluation_tenant_ids: [preserved-tenant]\nhosted:\n  offerings:\n    - {provider: dictator, " + scope + ", maximum_attempts: 1, conditions: {}}\n" + completeManagementYAML()
		if _, err := loadRuntimeConfiguration(writeTestConfig(t, t.TempDir(), contents)); err == nil || !strings.Contains(err.Error(), "hosted.offerings excludes owner-only") {
			t.Errorf("hosted route %s: %v", scope, err)
		}
	}
}
