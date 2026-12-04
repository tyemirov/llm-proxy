package proxy

import (
	"fmt"
	"slices"
)

const (
	textControlTemperature   = "temperature"
	textControlTopP          = "top_p"
	textControlTopK          = "top_k"
	textControlStopSequences = "stop_sequences"
	textControlToolChoice    = "tool_choice"
)

type textGenerationControls struct {
	Temperature   *float64 `json:"temperature,omitempty"`
	TopP          *float64 `json:"top_p,omitempty"`
	TopK          *int     `json:"top_k,omitempty"`
	StopSequences []string `json:"stop_sequences,omitempty"`
}

func configuredTextControls(controls []CatalogControl) map[string]CatalogControl {
	result := make(map[string]CatalogControl, len(controls))
	for _, control := range controls {
		result[control.ID] = control
	}
	return result
}

func validateTextControlDeclarations(offering ProviderOffering, codec textWireContract, field string) error {
	for _, control := range offering.Controls {
		var supported bool
		switch control.ID {
		case textControlTemperature, textControlTopP:
			supported = codec == textWireContractAnthropicMessages && control.Kind == CatalogControlNumber && *control.Minimum >= 0 && *control.Maximum <= 1
		case textControlTopK:
			supported = codec == textWireContractAnthropicMessages && control.Kind == CatalogControlInteger
		case textControlStopSequences:
			supported = codec == textWireContractAnthropicMessages && control.Kind == CatalogControlStringList
		case textControlToolChoice:
			supported = offering.CallerTools && control.Kind == CatalogControlEnum && validTextToolChoiceOptions(control.Values)
		default:
			continue
		}
		if !supported || control.AccountDependent {
			return fmt.Errorf("%w: field=%s.controls id=%s reason=unsupported_text_control", ErrInvalidModelCatalog, field, control.ID)
		}
	}
	return nil
}

func validTextToolChoiceOptions(values []string) bool {
	for _, value := range values {
		switch value {
		case "auto", "none", "required", "function":
		default:
			return false
		}
	}
	return true
}

func validateTextToolChoice(model textModelDefinition, selection toolSelection) error {
	if control, declared := model.generationControls[textControlToolChoice]; declared && !slices.Contains(control.Values, selection.Mode) {
		return fmt.Errorf("%w: tool choice unsupported for the selected route", ErrInvalidChatMessages)
	}
	return nil
}

func validateTextGenerationControls(model textModelDefinition, controls *textGenerationControls) error {
	if controls == nil {
		return nil
	}
	if controls.Temperature != nil && controls.TopP != nil {
		return fmt.Errorf("%w: select either temperature or top_p", ErrInvalidChatMessages)
	}
	if err := validateTextNumericControl(model, textControlTemperature, controls.Temperature); err != nil {
		return err
	}
	if err := validateTextNumericControl(model, textControlTopP, controls.TopP); err != nil {
		return err
	}
	if err := validateTextNumericControl(model, textControlTopK, controls.TopK); err != nil {
		return err
	}
	if controls.StopSequences != nil {
		_, supported := model.generationControls[textControlStopSequences]
		if !supported || len(controls.StopSequences) == 0 || slices.Contains(controls.StopSequences, "") {
			return fmt.Errorf("%w: unsupported or invalid stop_sequences", ErrInvalidChatMessages)
		}
	}
	return nil
}

func validateTextNumericControl[T float64 | int](model textModelDefinition, identifier string, value *T) error {
	if value == nil {
		return nil
	}
	control, supported := model.generationControls[identifier]
	if !supported || float64(*value) < *control.Minimum || float64(*value) > *control.Maximum {
		return fmt.Errorf("%w: unsupported or out-of-range %s", ErrInvalidChatMessages, identifier)
	}
	return nil
}
