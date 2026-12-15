package proxy

import (
	"errors"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestCatalogReplacementDocument(t *testing.T) {
	document, err := yaml.Marshal(internalCanonicalProviderCatalog().Schema())
	if err != nil {
		t.Fatal(err)
	}
	document = append(document, []byte(`
model_replacements:
  - {provider: openai, operation: text, source_model: removed-test-model, target_model: gpt-6.2-astra}
`)...)
	catalog, err := ParseProviderCatalog(document)
	if err != nil {
		t.Fatal(err)
	}
	registry := newProviderRegistry(Configuration{ProviderCatalog: catalog})
	if _, _, err := registry.resolveTextModel("openai", "removed-test-model", "", "", false); err == nil {
		t.Fatal("retired caller selection resolved")
	}
	if target, changed := managedTextCutoverTarget(registry, "openai", "removed-test-model"); !changed || target != "gpt-6.2-astra" {
		t.Fatalf("saved selection maps to %q, changed=%v", target, changed)
	}
}

func replacementRegistry(t *testing.T, schema ProviderCatalogSchema) *providerRegistry {
	t.Helper()
	catalog, err := NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	return newProviderRegistry(Configuration{ProviderCatalog: catalog})
}

func TestCatalogReplacementRejectsInvalidGraph(t *testing.T) {
	source := ProviderCatalogModelReplacement{ProviderNameOpenAI, ModelOperationText, "old", "gpt-6.2-astra"}
	for _, test := range []struct {
		name, reason string
		entries      []ProviderCatalogModelReplacement
	}{
		{"blank source", "source_model", []ProviderCatalogModelReplacement{{"openai", "text", "", source.TargetModel}}},
		{"noncanonical", "not_canonical", []ProviderCatalogModelReplacement{{"openai", "text", "Old", source.TargetModel}}},
		{"invalid provider", "dangling_reference", []ProviderCatalogModelReplacement{{"missing", "text", "old", source.TargetModel}}},
		{"wrong operation", "dangling_reference", []ProviderCatalogModelReplacement{{"openai", "dictation", "old", source.TargetModel}}},
		{"disabled target", "dangling_reference", []ProviderCatalogModelReplacement{{"openai", "text", "old", "inactive"}}},
		{"active source", "active_source", []ProviderCatalogModelReplacement{{"openai", "text", "gpt-6-luna", source.TargetModel}}},
		{"duplicate", "duplicate_source", []ProviderCatalogModelReplacement{source, source}},
		{"historical shadow", "duplicate_source", []ProviderCatalogModelReplacement{{"openai", "text", "gpt-5.5-pro", source.TargetModel}}},
		{"cycle", "cycle", []ProviderCatalogModelReplacement{{"openai", "text", "old", "later"}, {"openai", "text", "later", "old"}}},
		{"conflicting shared default", "ambiguous_selection", []ProviderCatalogModelReplacement{{"dictator", "audio_transcription", "retired", "whisper-small"}, {"dictator", "audio_diarization", "retired", "whisper-medium"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			schema := internalCanonicalProviderCatalog().Schema()
			if test.name == "disabled target" {
				for _, model := range schema.Models {
					if model.ID == source.TargetModel {
						model.ID, model.Enabled = "inactive", ModelDisabled
						schema.Models = append(schema.Models, model)
						break
					}
				}
				for index := range schema.Providers {
					provider := &schema.Providers[index]
					if provider.ID == ProviderNameOpenAI {
						for _, offering := range provider.Offerings {
							if offering.Model == source.TargetModel {
								offering.Model, offering.UpstreamModel = "inactive", "inactive"
								provider.Offerings = append(provider.Offerings, offering)
								break
							}
						}
					}
				}
			}
			schema.ModelReplacements = test.entries
			_, err := NewProviderCatalog(schema)
			if !errors.Is(err, ErrInvalidModelCatalog) || !strings.Contains(err.Error(), test.reason) {
				t.Fatalf("want %s, got %v", test.reason, err)
			}
		})
	}
}

func replacementSchema(entries ...ProviderCatalogModelReplacement) ProviderCatalogSchema {
	schema := internalCanonicalProviderCatalog().Schema()
	schema.ModelReplacements = entries
	return schema
}

func TestCatalogReplacementHistoryByOperation(t *testing.T) {
	registry := replacementRegistry(t, replacementSchema(
		ProviderCatalogModelReplacement{"typesafe", "typed_decision", "past", "jev-1.14.0"},
		ProviderCatalogModelReplacement{"openai", "text", "past", "gpt-6.2-astra"},
		ProviderCatalogModelReplacement{"openai", "dictation", "prior-transcriber", "gpt-transcribe"},
		ProviderCatalogModelReplacement{"dictator", "subtitle_creation", "past", "whisper-small"},
		ProviderCatalogModelReplacement{"openai", "image_editing", "past-image", "gpt-image-2.6-flare"},
	))
	for _, test := range []struct {
		provider, model, endpoint string
		want                      bool
	}{
		{"typesafe", "past", usageEndpointSystemOne, true},
		{"openai", "past", usageEndpointText, true},
		{"openai", "past", usageEndpointV2, true},
		{"openai", "past", usageEndpointMCP, true},
		{"openai", "prior-transcriber", usageEndpointDictation, true},
		{"dictator", "past", usageEndpointMedia, true},
		{"openai", "past-image", usageEndpointMedia, true},
		{"openai", "past", usageEndpointMedia, false},
		{"openai", "past", usageEndpointDictation, false},
		{"openai", "past", usageEndpointSystemOne, false},
		{"openai", "past-image", usageEndpointV2, false},
		{"openai", "past", "unknown", false},
		{"other", "past", usageEndpointMCP, false},
	} {
		record := managedUsageEventRecord{ProviderID: test.provider, ModelID: test.model, Endpoint: test.endpoint}
		if got := managedUsageRouteIsCurrent(record, registry); got != test.want {
			t.Errorf("%+v got %v", test, got)
		}
	}
}

func TestCatalogReplacementAudioDefaults(t *testing.T) {
	registry := replacementRegistry(t, replacementSchema(
		ProviderCatalogModelReplacement{"openai", "dictation", "old-audio", "gpt-transcribe"},
		ProviderCatalogModelReplacement{"elevenlabs", "speech_generation", "old-voice", "eleven_flash_v2_5"},
		ProviderCatalogModelReplacement{"dictator", "audio_diarization", "past", "whisper-base"},
		ProviderCatalogModelReplacement{"dictator", "subtitle_creation", "past", "whisper-base"},
	))
	projected := projectTextCutoverPredecessorDefaults(registry, TenantDefaults{TranscriptionProvider: "dictator", TranscriptionModel: "past", SpeechProvider: "elevenlabs", SpeechModel: "old-voice"})
	if projected.TranscriptionModel != "whisper-base" || projected.SpeechModel != "eleven_flash_v2_5" {
		t.Fatalf("predecessor projection = %+v", projected)
	}
}
