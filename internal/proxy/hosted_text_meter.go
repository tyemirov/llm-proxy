package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"
)

type journalMeterField struct {
	dimension  string
	path       string
	includedIn string
}

type journalTokenMeter struct {
	codec      string
	revision   string
	fields     []journalMeterField
	pollable   bool
	modalities []journalModalityField
	// A repeated count is a second path for a dimension. Both reports must agree.
	repeated map[string]string
	omitted  journalOmittedCounts
}

const (
	journalMeterRevision             = "1"
	journalOmittedCountMeterRevision = "2"
)

// journalOmittedCounts states which counts a protocol omits when they are zero.
// Every other protocol leaves an absent count unknown.
type journalOmittedCounts struct {
	// Each dimension maps to its subdivisions. Their presence contradicts a zero
	// count. An empty path means that the protocol has no subdivisions.
	details map[string]string
	// The provider total must equal the sum of these dimensions.
	total   string
	addends []string
}

// Profiles follow response protocols, not provider names. A missing measurement
// remains unknown unless the protocol defines its absence as zero.
// Catalog validation admits exactly these seven text protocols. Transport
// composition requires the same request and response codec.
func newTextJournalMeter(codec string) journalTokenMeter {
	profile := journalTokenMeter{codec: codec, revision: journalMeterRevision}
	switch codec {
	case CatalogProtocolOpenAIResponses, CatalogProtocolDashScopeResponses, CatalogProtocolXAIResponses:
		profile.pollable = true
		profile.fields = []journalMeterField{{"input_tokens", "usage.input_tokens", ""}, {"output_tokens", "usage.output_tokens", ""}, {"cache_read_tokens", "usage.input_tokens_details.cached_tokens", "input_tokens"}, {"reasoning_tokens", "usage.output_tokens_details.reasoning_tokens", "output_tokens"}}
	case CatalogProtocolOpenAIChatCompletions:
		profile.fields = []journalMeterField{{"input_tokens", "usage.prompt_tokens", ""}, {"output_tokens", "usage.completion_tokens", ""}, {"cache_read_tokens", "usage.prompt_tokens_details.cached_tokens", "input_tokens"}, {"reasoning_tokens", "usage.completion_tokens_details.reasoning_tokens", "output_tokens"}}
		profile.revision = journalOmittedCountMeterRevision
		// Kimi documents the same count at the top level of usage, and a completed
		// response without either count. OpenAI documents a zero default.
		profile.repeated = map[string]string{"cache_read_tokens": "usage.cached_tokens"}
		profile.omitted.details = map[string]string{"cache_read_tokens": ""}
	case CatalogProtocolAnthropicMessages:
		profile.fields = []journalMeterField{
			{"input_tokens", "usage.input_tokens", ""},
			{"output_tokens", "usage.output_tokens", ""},
			{"cache_read_tokens", "usage.cache_read_input_tokens", ""},
			{"cache_write_tokens", "usage.cache_creation_input_tokens", ""},
			{"cache_write_5m_tokens", "usage.cache_creation.ephemeral_5m_input_tokens", "cache_write_tokens"},
			{"cache_write_1h_tokens", "usage.cache_creation.ephemeral_1h_input_tokens", "cache_write_tokens"},
		}
	case CatalogProtocolGeminiInteractions:
		profile.pollable = true
		profile.fields = []journalMeterField{{"input_tokens", "usage.total_input_tokens", ""}, {"output_tokens", "usage.total_output_tokens", ""}, {"cache_read_tokens", "usage.total_cached_tokens", "input_tokens"}, {"reasoning_tokens", "usage.total_thought_tokens", ""}}
		profile.fields = append(profile.fields, journalMeterField{"tool_input_tokens", "usage.total_tool_use_tokens", ""})
		profile.modalities = []journalModalityField{
			{"input_", "input_tokens", "usage.input_tokens_by_modality", "tokens", interactionModalityNames},
			{"output_", "output_tokens", "usage.output_tokens_by_modality", "tokens", interactionModalityNames},
			{"cache_read_", "cache_read_tokens", "usage.cached_tokens_by_modality", "tokens", interactionModalityNames},
			{"tool_input_", "tool_input_tokens", "usage.tool_use_tokens_by_modality", "tokens", interactionModalityNames},
		}
	case CatalogProtocolVertexGenerateContent:
		profile.fields = []journalMeterField{{"input_tokens", "usageMetadata.promptTokenCount", ""}, {"output_tokens", "usageMetadata.candidatesTokenCount", ""}, {"cache_read_tokens", "usageMetadata.cachedContentTokenCount", "input_tokens"}, {"reasoning_tokens", "usageMetadata.thoughtsTokenCount", ""}}
		profile.fields = append(profile.fields, journalMeterField{"tool_input_tokens", "usageMetadata.toolUsePromptTokenCount", ""})
		profile.modalities = []journalModalityField{
			{"input_", "input_tokens", "usageMetadata.promptTokensDetails", "tokenCount", vertexModalityNames},
			{"output_", "output_tokens", "usageMetadata.candidatesTokensDetails", "tokenCount", vertexModalityNames},
			{"cache_read_", "cache_read_tokens", "usageMetadata.cacheTokensDetails", "tokenCount", vertexModalityNames},
			{"tool_input_", "tool_input_tokens", "usageMetadata.toolUsePromptTokensDetails", "tokenCount", vertexModalityNames},
		}
		profile.revision = journalOmittedCountMeterRevision
		// Protocol Buffers JSON omits zero integers. Google defines the total as
		// the sum of these four counts, so an equal total proves the omission.
		profile.omitted = journalOmittedCounts{
			details: map[string]string{
				"output_tokens":     "usageMetadata.candidatesTokensDetails",
				"cache_read_tokens": "usageMetadata.cacheTokensDetails",
				"reasoning_tokens":  "",
				"tool_input_tokens": "usageMetadata.toolUsePromptTokensDetails",
			},
			total:   "usageMetadata.totalTokenCount",
			addends: []string{"input_tokens", "output_tokens", "reasoning_tokens", "tool_input_tokens"},
		}
	}
	return profile
}

func (profile journalTokenMeter) observe(body []byte, status int, attemptID string, now time.Time) (journalUsageEvidenceInput, bool) {
	var payload map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	validPayload := decoder.Decode(&payload) == nil && decoder.Decode(new(any)) == io.EOF
	if !validPayload {
		payload = nil
	}
	providerID, _ := payload["id"].(string)
	input := journalUsageEvidenceInput{AttemptID: attemptID, AdapterRevision: profile.codec + ":" + profile.revision, ProviderRequestID: providerID, Outcome: journalOutcomeContinue, ObservedAt: now}
	if validPayload && profile.pollable && status >= http.StatusOK && status < http.StatusMultipleChoices {
		state, _ := payload["status"].(string)
		switch state {
		case "queued", "in_progress", "pending":
			return input, false
		}
	}
	for _, field := range profile.fields {
		field.observeInteger(payload, validPayload, "token", &input)
	}
	profile.observeRepeated(payload, &input)
	validateJournalTokenPartitions(input.Quantities)
	profile.omitted.resolve(payload, &input)
	for _, field := range profile.modalities {
		field.observe(payload, &input)
	}
	validateJournalModalityCache(input.Quantities)
	if profile.codec == CatalogProtocolXAIResponses {
		field := journalMeterField{dimension: "provider_cost", path: "usage.cost_in_usd_ticks"}
		field.observeInteger(payload, validPayload, "usd_tick", &input)
	}
	return input, true
}

// observeRepeated reads a count from its second path and rejects two values.
func (profile journalTokenMeter) observeRepeated(payload map[string]any, input *journalUsageEvidenceInput) {
	for index := range input.Quantities {
		quantity := &input.Quantities[index]
		path := profile.repeated[quantity.Dimension]
		if _, present := journalMeterPath(payload, path); !present {
			continue
		}
		second := journalUsageEvidenceInput{}
		journalMeterField{quantity.Dimension, path, quantity.IncludedIn}.observeInteger(payload, true, quantity.Unit, &second)
		input.SourceFields = append(input.SourceFields, second.SourceFields...)
		if quantity.UnknownReason == journalQuantityNotReported {
			*quantity = second.Quantities[0]
		} else if quantity.Value != second.Quantities[0].Value {
			quantity.Value, quantity.UnknownReason = "", journalQuantityInvalid
		}
	}
}

// resolve records zero for an omitted count that the other counts support.
func (omitted journalOmittedCounts) resolve(payload map[string]any, input *journalUsageEvidenceInput) {
	sum := new(big.Int)
	for _, quantity := range input.Quantities {
		if quantity.Dimension == "input_tokens" && quantity.Value == "" {
			return
		}
		if quantity.Value != "" && slices.Contains(omitted.addends, quantity.Dimension) {
			value, _ := new(big.Int).SetString(quantity.Value, 10)
			sum.Add(sum, value)
		}
	}
	if omitted.total != "" {
		reported, _ := journalMeterPath(payload, omitted.total)
		if number, valid := reported.(json.Number); !valid || number.String() != sum.String() {
			return
		}
		input.SourceFields = append(input.SourceFields, journalSourceField{Path: omitted.total, Value: sum.String()})
	}
	for index := range input.Quantities {
		quantity := &input.Quantities[index]
		details, defined := omitted.details[quantity.Dimension]
		if !defined || quantity.UnknownReason != journalQuantityNotReported {
			continue
		}
		if _, contradicted := journalMeterPath(payload, details); !contradicted {
			quantity.Value, quantity.UnknownReason = "0", ""
		}
	}
}

func (field journalMeterField) observeInteger(payload map[string]any, validPayload bool, unit string, input *journalUsageEvidenceInput) {
	quantity := journalQuantity{Dimension: field.dimension, Unit: unit, IncludedIn: field.includedIn, UnknownReason: journalQuantityNotReported}
	value, present := journalMeterPath(payload, field.path)
	if !validPayload {
		quantity.UnknownReason = journalQuantityInvalid
	} else if present {
		number, valid := value.(json.Number)
		if valid && journalDecimalPattern.MatchString(number.String()) && !strings.Contains(number.String(), ".") {
			quantity.Value, quantity.UnknownReason = number.String(), ""
			input.SourceFields = append(input.SourceFields, journalSourceField{Path: field.path, Value: number.String()})
		} else {
			quantity.UnknownReason = journalQuantityInvalid
		}
	}
	input.Quantities = append(input.Quantities, quantity)
}

// Token subdivisions are disjoint and exhaust their reported parent.
// Contradictory numbers remain in source evidence, but cannot become charges.
func validateJournalTokenPartitions(quantities []journalQuantity) {
	values := make(map[string]*big.Int, len(quantities))
	parents := make(map[string]string, len(quantities))
	for _, quantity := range quantities {
		parents[quantity.Dimension] = quantity.IncludedIn
		if quantity.Value != "" {
			values[quantity.Dimension], _ = new(big.Int).SetString(quantity.Value, 10)
		}
	}
	consistent := true
	for dimension, value := range values {
		for parent := parents[dimension]; parent != ""; parent = parents[parent] {
			if inclusive := values[parent]; inclusive != nil && value.Cmp(inclusive) > 0 {
				consistent = false
			}
		}
	}
	for _, partition := range [][3]string{
		{"total_tokens", "input_tokens", "output_tokens"},
		{"input_tokens", "input_text_tokens", "input_image_tokens"},
		{"input_tokens", "input_text_tokens", "input_audio_tokens"},
		{"output_tokens", "output_text_tokens", "output_image_tokens"},
		{"cache_write_tokens", "cache_write_5m_tokens", "cache_write_1h_tokens"},
	} {
		parent, left, right := values[partition[0]], values[partition[1]], values[partition[2]]
		if parent != nil && left != nil && right != nil && new(big.Int).Add(left, right).Cmp(parent) != 0 {
			consistent = false
		}
	}
	if !consistent {
		for index := range quantities {
			if quantities[index].Value != "" {
				quantities[index].Value, quantities[index].UnknownReason = "", journalQuantityInvalid
			}
		}
	}
}

func journalMeterPath(payload map[string]any, path string) (any, bool) {
	var value any = payload
	for _, part := range strings.Split(path, ".") {
		object, valid := value.(map[string]any)
		if !valid {
			return nil, false
		}
		var present bool
		value, present = object[part]
		if !present {
			return nil, false
		}
	}
	return value, true
}
