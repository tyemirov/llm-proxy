package proxy

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestAnthropicTextControlsUseCatalogDeclarations(t *testing.T) {
	document, err := os.ReadFile("../../configs/providers.yml")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := ParseProviderCatalog(document)
	if err != nil {
		t.Fatal(err)
	}
	registry := newProviderRegistry(Configuration{ProviderCatalog: catalog})
	_, sampled, err := registry.resolveTextModel("anthropic", "claude-sonnet-4-6", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	_, restricted, err := registry.resolveTextModel("anthropic", "claude-sonnet-5-5", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name     string
		model    textModelDefinition
		controls *textGenerationControls
		wantErr  bool
	}{
		{name: "default", model: restricted},
		{name: "explicit zero", model: sampled, controls: &textGenerationControls{Temperature: new(0.0), TopK: new(0)}},
		{name: "nucleus sampling", model: sampled, controls: &textGenerationControls{TopP: new(0.8)}},
		{name: "exact nonempty sequence", model: restricted, controls: &textGenerationControls{StopSequences: []string{" END", "\n\n"}}},
		{name: "conflicting samplers", model: sampled, controls: &textGenerationControls{Temperature: new(0.2), TopP: new(0.8)}, wantErr: true},
		{name: "temperature out of range", model: sampled, controls: &textGenerationControls{Temperature: new(1.1)}, wantErr: true},
		{name: "top_p out of range", model: sampled, controls: &textGenerationControls{TopP: new(-0.1)}, wantErr: true},
		{name: "top_k out of range", model: sampled, controls: &textGenerationControls{TopK: new(-1)}, wantErr: true},
		{name: "unsupported sampler", model: restricted, controls: &textGenerationControls{Temperature: new(0.0)}, wantErr: true},
		{name: "stop sequences unsupported", controls: &textGenerationControls{StopSequences: []string{"END"}}, wantErr: true},
		{name: "empty sequences", model: sampled, controls: &textGenerationControls{StopSequences: []string{}}, wantErr: true},
		{name: "empty sequence", model: sampled, controls: &textGenerationControls{StopSequences: []string{""}}, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := validateTextGenerationControls(test.model, test.controls)
			if test.wantErr && !errors.Is(err, ErrInvalidChatMessages) || !test.wantErr && err != nil {
				t.Fatalf("want validation error=%v, got %v", test.wantErr, err)
			}
		})
	}
	for _, test := range []struct {
		model textModelDefinition
		mode  string
		want  bool
	}{
		{model: sampled, mode: "required"},
		{model: sampled, mode: "function"},
		{model: restricted, mode: "auto"},
		{model: restricted, mode: "none"},
		{model: restricted, mode: "required", want: true},
		{model: restricted, mode: "function", want: true},
	} {
		if err := validateTextToolChoice(test.model, toolSelection{Mode: test.mode}); test.want != (err != nil) {
			t.Fatalf("tool choice %s for %s: %v", test.mode, test.model.string(), err)
		}
	}
	snapshot := catalog.ModelCatalog()
	for _, offering := range snapshot.Offerings {
		if offering.Provider == "anthropic" && offering.Model == "claude-sonnet-4-6" {
			public := publicProviderOffering(offering)
			if !slices.Contains(public.Capabilities, "caller_tools") || len(public.Controls) != 5 {
				t.Fatalf("discovery omitted catalog capabilities: %#v", public)
			}
			return
		}
	}
	t.Fatal("Anthropic Sonnet route is missing from the catalog")
}

func TestAnthropicTextControlRejectsUnserializableOfferingAtStartup(t *testing.T) {
	schema := internalCanonicalProviderCatalog().Schema()
	for providerIndex := range schema.Providers {
		provider := &schema.Providers[providerIndex]
		if provider.ID != ProviderNameOpenAI {
			continue
		}
		for offeringIndex := range provider.Offerings {
			offering := &provider.Offerings[offeringIndex]
			if offering.Model != "gpt-6.2-sol" {
				continue
			}
			offering.Controls = append(offering.Controls, CatalogControl{ID: textControlStopSequences, Kind: CatalogControlStringList})
			_, err := NewProviderCatalog(schema)
			if !errors.Is(err, ErrInvalidModelCatalog) || !strings.Contains(err.Error(), "id=stop_sequences reason=unsupported_text_control") {
				t.Fatalf("startup must reject a stop control the codec cannot apply: %v", err)
			}
			return
		}
	}
	t.Fatal("the OpenAI Responses fixture offering is absent")
}

func TestAnthropicTextControlCatalogRejectsUnsupportedDeclarations(t *testing.T) {
	for _, test := range []struct {
		name    string
		codec   textWireContract
		control CatalogControl
		tools   bool
	}{
		{name: "sampling codec", codec: textWireContractOpenAIChatCompletions, control: CatalogControl{ID: textControlTemperature, Kind: CatalogControlNumber, Minimum: new(0.0), Maximum: new(1.0)}},
		{name: "numeric bounds", codec: textWireContractAnthropicMessages, control: CatalogControl{ID: textControlTopP, Kind: CatalogControlNumber, Minimum: new(0.0), Maximum: new(1.1)}},
		{name: "top_k type", codec: textWireContractAnthropicMessages, control: CatalogControl{ID: textControlTopK, Kind: CatalogControlNumber, Minimum: new(0.0), Maximum: new(32.0)}},
		{name: "sequence codec", codec: textWireContractOpenAIChatCompletions, control: CatalogControl{ID: textControlStopSequences, Kind: CatalogControlStringList}},
		{name: "sequence kind", codec: textWireContractAnthropicMessages, control: CatalogControl{ID: textControlStopSequences, Kind: CatalogControlBoolean}},
		{name: "tools missing", codec: textWireContractAnthropicMessages, control: CatalogControl{ID: textControlToolChoice, Kind: CatalogControlEnum, Values: []string{"auto"}}},
		{name: "invalid tool mode", codec: textWireContractAnthropicMessages, control: CatalogControl{ID: textControlToolChoice, Kind: CatalogControlEnum, Values: []string{"any"}}, tools: true},
		{name: "uncertain limit", codec: textWireContractAnthropicMessages, control: CatalogControl{ID: textControlStopSequences, Kind: CatalogControlStringList, AccountDependent: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			offering := ProviderOffering{Controls: []CatalogControl{test.control}, CallerTools: test.tools}
			if err := validateTextControlDeclarations(offering, test.codec, "fixture"); !errors.Is(err, ErrInvalidModelCatalog) {
				t.Fatalf("invalid catalog declaration should be rejected: %v", err)
			}
		})
	}
	if err := validateCatalogControls([]CatalogControl{{ID: textControlStopSequences, Kind: CatalogControlStringList, Values: []string{"fixed"}}}, "fixture"); !errors.Is(err, ErrInvalidModelCatalog) {
		t.Fatalf("a declared string list must accept arbitrary request values: %v", err)
	}
}
