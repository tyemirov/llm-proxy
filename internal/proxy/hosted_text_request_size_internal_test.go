package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"go.uber.org/zap"
)

// hostedTextSizeLargePayloadBytes is the caller payload inserted into one
// request slot. Letters only, so JSON escaping cannot change its length.
const hostedTextSizeLargePayloadBytes = 64 << 10

// hostedTextSizeSlack is the per-slot allowance for structural bytes that a
// codec may add around a payload, such as field names and wrappers.
const hostedTextSizeSlack = 1024

const (
	hostedTextSizeIngressV2        = "v2"
	hostedTextSizeIngressAnthropic = "anthropic_messages"
	hostedTextSizeIdempotencyKey   = "hosted-text-size-fixture-0001"
	hostedTextSizeToolName         = "lookup"
	hostedTextSizeToolCallID       = "call_fixture_1"
)

// hostedTextSizeInput is one caller request through one real ingress path.
type hostedTextSizeInput struct {
	ingress            string
	v2                 chatV2RequestPayload
	idempotencyValues  []string
	anthropic          map[string]any
	tenantSystemPrompt string
}

type hostedTextSizeSlot struct {
	name  string
	build func(payload string) hostedTextSizeInput
}

type hostedTextSizeMeasurement struct {
	codec       string
	offering    string
	slot        string
	deltaBody   int
	deltaIntent int
	baseBody    int
	baseIntent  int
	outcome     string
}

func hostedTextSizeObjectSchema(propertyDescription string) json.RawMessage {
	property := map[string]any{"type": "string"}
	if propertyDescription != "" {
		property["description"] = propertyDescription
	}
	encoded, _ := json.Marshal(map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"query": property},
		"required":             []string{"query"},
		"additionalProperties": false,
	})
	return encoded
}

func hostedTextSizeV2(messages []chatV2MessagePayload) hostedTextSizeInput {
	return hostedTextSizeInput{ingress: hostedTextSizeIngressV2, v2: chatV2RequestPayload{Messages: &messages}}
}

func hostedTextSizeToolDeclaration(description string, propertyDescription string) []functionDeclaration {
	return []functionDeclaration{{Name: hostedTextSizeToolName, Description: description, Parameters: hostedTextSizeObjectSchema(propertyDescription)}}
}

func hostedTextSizeToolHistory(arguments string, result string) []chatV2MessagePayload {
	return []chatV2MessagePayload{
		{Role: string(chatRoleUser), Content: "Look up the fixture."},
		{Role: string(chatRoleAssistant), ToolCalls: []functionCall{{ID: hostedTextSizeToolCallID, Name: hostedTextSizeToolName, Arguments: arguments}}},
		{Role: string(chatRoleTool), ToolCallID: hostedTextSizeToolCallID, Content: result},
	}
}

func hostedTextSizeSlots() []hostedTextSizeSlot {
	return []hostedTextSizeSlot{
		{name: "user_message", build: func(payload string) hostedTextSizeInput {
			return hostedTextSizeV2([]chatV2MessagePayload{{Role: string(chatRoleUser), Content: payload}})
		}},
		{name: "system_message", build: func(payload string) hostedTextSizeInput {
			return hostedTextSizeV2([]chatV2MessagePayload{{Role: string(chatRoleSystem), Content: payload}, {Role: string(chatRoleUser), Content: "Hello."}})
		}},
		{name: "tenant_system_prompt", build: func(payload string) hostedTextSizeInput {
			input := hostedTextSizeV2([]chatV2MessagePayload{{Role: string(chatRoleUser), Content: "Hello."}})
			input.tenantSystemPrompt = payload
			return input
		}},
		{name: "assistant_message", build: func(payload string) hostedTextSizeInput {
			return hostedTextSizeV2([]chatV2MessagePayload{
				{Role: string(chatRoleUser), Content: "Hello."},
				{Role: string(chatRoleAssistant), Content: payload},
				{Role: string(chatRoleUser), Content: "Continue."},
			})
		}},
		{name: "ordered_user_blocks", build: func(payload string) hostedTextSizeInput {
			return hostedTextSizeInput{ingress: hostedTextSizeIngressAnthropic, anthropic: map[string]any{
				"messages": []any{map[string]any{"role": "user", "content": []any{
					map[string]any{"type": "text", "text": "Read this."},
					map[string]any{"type": "text", "text": payload},
				}}},
			}}
		}},
		{name: "ordered_assistant_blocks", build: func(payload string) hostedTextSizeInput {
			return hostedTextSizeInput{ingress: hostedTextSizeIngressAnthropic, anthropic: map[string]any{
				"messages": []any{
					map[string]any{"role": "user", "content": "Hello."},
					map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": payload}}},
					map[string]any{"role": "user", "content": "Continue."},
				},
			}}
		}},
		{name: "tool_description", build: func(payload string) hostedTextSizeInput {
			input := hostedTextSizeV2([]chatV2MessagePayload{{Role: string(chatRoleUser), Content: "Hello."}})
			input.v2.Tools = hostedTextSizeToolDeclaration(payload, "")
			return input
		}},
		{name: "tool_parameter_schema", build: func(payload string) hostedTextSizeInput {
			input := hostedTextSizeV2([]chatV2MessagePayload{{Role: string(chatRoleUser), Content: "Hello."}})
			input.v2.Tools = hostedTextSizeToolDeclaration("Look up a value.", payload)
			return input
		}},
		{name: "tool_call_arguments", build: func(payload string) hostedTextSizeInput {
			input := hostedTextSizeV2(hostedTextSizeToolHistory(`{"query":"`+payload+`"}`, "found"))
			input.v2.Tools = hostedTextSizeToolDeclaration("Look up a value.", "")
			return input
		}},
		{name: "tool_result", build: func(payload string) hostedTextSizeInput {
			input := hostedTextSizeV2(hostedTextSizeToolHistory(`{"query":"fixture"}`, payload))
			input.v2.Tools = hostedTextSizeToolDeclaration("Look up a value.", "")
			return input
		}},
		{name: "structured_output_schema", build: func(payload string) hostedTextSizeInput {
			input := hostedTextSizeV2([]chatV2MessagePayload{{Role: string(chatRoleUser), Content: "Hello."}})
			encoded, _ := json.Marshal(map[string]json.RawMessage{"schema": hostedTextSizeObjectSchema(payload)})
			input.v2.StructuredOutput = encoded
			input.idempotencyValues = []string{hostedTextSizeIdempotencyKey}
			return input
		}},
	}
}

// hostedTextSizeUpstream records every provider POST body and rejects it,
// so generation stops after the first provider request.
type hostedTextSizeUpstream struct {
	mutex  sync.Mutex
	bodies [][]byte
	server *httptest.Server
}

func newHostedTextSizeUpstream(t *testing.T) *hostedTextSizeUpstream {
	t.Helper()
	upstream := &hostedTextSizeUpstream{}
	upstream.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		if request.Method == http.MethodPost {
			upstream.mutex.Lock()
			upstream.bodies = append(upstream.bodies, body)
			upstream.mutex.Unlock()
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(writer, `{"error":{"type":"invalid_request_error","message":"size fixture"}}`)
	}))
	t.Cleanup(upstream.server.Close)
	return upstream
}

func (upstream *hostedTextSizeUpstream) take() [][]byte {
	upstream.mutex.Lock()
	defer upstream.mutex.Unlock()
	bodies := upstream.bodies
	upstream.bodies = nil
	return bodies
}

func hostedTextSizeLetters(length int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	builder := strings.Builder{}
	builder.Grow(length)
	for index := 0; index < length; index++ {
		builder.WriteByte(alphabet[index%len(alphabet)])
	}
	return builder.String()
}

// I356: the prepaid text reservation sizes input from the canonical intent.
// Each packaged codec must not send a caller payload to the provider more
// times than the canonical intent contains it.
func TestHostedTextProviderBodiesDoNotRepeatCanonicalPayload(t *testing.T) {
	packaged := readPackagedHostedConfiguration(t)
	if len(packaged.Hosted.Offerings) == 0 {
		t.Fatal("the packaged configuration has no hosted offerings")
	}
	upstream := newHostedTextSizeUpstream(t)
	registry := newProviderRegistry(Configuration{ProviderCatalog: internalCanonicalProviderCatalog()})
	for identifier, definition := range registry.definitions {
		values := map[string]string{}
		for field := range definition.fields {
			values[field] = "fixture-" + field
		}
		for transportIdentifier, transport := range definition.transports {
			values[transport.authentication.Field] = "fixture-credential"
			transport.endpointURLOverride = upstream.server.URL + transport.endpoint.Path
			definition.transports[transportIdentifier] = transport
		}
		definition.connectionValues = values
		registry.definitions[identifier] = definition
	}
	client := upstream.server.Client()
	router := newProviderRouter(NewOpenAIClient(client, NewEndpoints()), newOpenAICompatibleChatClient(client), newGeminiInteractionsClient(client), newAnthropicMessagesClient(client))
	anthropicSchema, err := anthropicRequestSchema()
	if err != nil {
		t.Fatalf("compile Anthropic Messages schema: %v", err)
	}
	small := "fixture"
	large := hostedTextSizeLetters(hostedTextSizeLargePayloadBytes)

	prepare := func(offeringProvider string, offeringModel string, input hostedTextSizeInput) (chatRequestParameters, error) {
		requestTenant := tenant{identifier: tenantID("hosted-text-size"), userID: "owner", defaults: tenantDefaults{systemPrompt: input.tenantSystemPrompt}}
		tenantProviders := registry.forTenant(requestTenant)
		if input.ingress == hostedTextSizeIngressAnthropic {
			wire := map[string]any{"model": offeringProvider + "/" + offeringModel, "max_tokens": 256}
			for key, value := range input.anthropic {
				wire[key] = value
			}
			body, _ := json.Marshal(wire)
			decoded, err := decodeAnthropicClientRequest(body, anthropicSchema)
			if err != nil {
				return chatRequestParameters{}, fmt.Errorf("decode Anthropic Messages request: %w", err)
			}
			return resolveAnthropicClientRequest(t.Context(), decoded, requestTenant, registry)
		}
		defaults := textRequestDefaultsForProvider(offeringProvider, requestTenant, tenantProviders)
		return prepareV2TextRequest(context.Background(), input.v2, offeringProvider, offeringModel, input.idempotencyValues, newRequestTimeoutBudget(30), defaults, newModelValidator(tenantProviders), requestTenant, nil)
	}
	send := func(request chatRequestParameters) ([]byte, int, error) {
		upstream.take()
		ctx := requestContextWithTelemetry(context.Background(), newRequestTelemetry("hosted-text-size", usageEndpointText))
		_, generationError := router.generateText(ctx, request, zap.NewNop().Sugar())
		bodies := upstream.take()
		if len(bodies) == 0 {
			return nil, 0, fmt.Errorf("no provider POST; generation error: %v", generationError)
		}
		return bodies[0], len(bodies), nil
	}

	var measurements []hostedTextSizeMeasurement
	for _, offering := range packaged.Hosted.Offerings {
		if offering.Operation != ModelOperationText {
			continue
		}
		resolved, _, err := registry.resolveTextModel(offering.Provider, offering.Model, "", "", false)
		if err != nil {
			t.Fatalf("resolve packaged offering %s/%s: %v", offering.Provider, offering.Model, err)
		}
		codec := fmt.Sprintf("%s/%s", resolved.activeTransport.requestCodec, resolved.activeTransport.responseCodec)
		for _, slot := range hostedTextSizeSlots() {
			name := offering.Provider + "/" + offering.Model + "/" + slot.name
			t.Run(name, func(t *testing.T) {
				measurement := hostedTextSizeMeasurement{codec: codec, offering: offering.Provider + "/" + offering.Model, slot: slot.name}
				baseRequest, baseError := prepare(offering.Provider, offering.Model, slot.build(small))
				largeRequest, largeError := prepare(offering.Provider, offering.Model, slot.build(large))
				if baseError != nil || largeError != nil {
					measurement.outcome = fmt.Sprintf("skip: validation rejects slot (%v)", errors.Join(baseError, largeError))
					measurements = append(measurements, measurement)
					t.Skip(measurement.outcome)
				}
				baseBody, baseCount, err := send(baseRequest)
				if err != nil {
					measurement.outcome = "fail: baseline " + err.Error()
					measurements = append(measurements, measurement)
					t.Fatal(measurement.outcome)
				}
				largeBody, largeCount, err := send(largeRequest)
				if err != nil {
					measurement.outcome = "fail: payload " + err.Error()
					measurements = append(measurements, measurement)
					t.Fatal(measurement.outcome)
				}
				if baseCount != 1 || largeCount != 1 {
					t.Logf("provider POST count baseline=%d payload=%d; measured the first POST", baseCount, largeCount)
				}
				if !strings.Contains(string(largeBody), large) {
					t.Logf("provider body does not contain the payload verbatim")
				}
				baseIntent := len(hostedTextIntent(baseRequest))
				largeIntent := len(hostedTextIntent(largeRequest))
				measurement.baseBody = len(baseBody)
				measurement.baseIntent = baseIntent
				measurement.deltaBody = len(largeBody) - len(baseBody)
				measurement.deltaIntent = largeIntent - baseIntent
				measurement.outcome = "pass"
				if measurement.deltaBody > measurement.deltaIntent+hostedTextSizeSlack {
					measurement.outcome = "fail"
					t.Errorf("%s: provider body grew %d bytes for a %d-byte canonical growth (payload occurrences body=%d intent=%d)", name, measurement.deltaBody, measurement.deltaIntent, strings.Count(string(largeBody), large), strings.Count(string(hostedTextIntent(largeRequest)), large))
				}
				measurements = append(measurements, measurement)
			})
		}
	}

	measured := map[string]bool{}
	for _, measurement := range measurements {
		measured[measurement.codec] = measured[measurement.codec] || measurement.outcome == "pass"
	}
	for codec, passed := range measured {
		if !passed {
			t.Errorf("codec %s has no measured request slot", codec)
		}
	}
	sort.SliceStable(measurements, func(first, second int) bool {
		if measurements[first].codec != measurements[second].codec {
			return measurements[first].codec < measurements[second].codec
		}
		return measurements[first].offering < measurements[second].offering
	})
	report := strings.Builder{}
	fmt.Fprintf(&report, "\n%-60s | %-32s | %-26s | %8s | %8s | %6s | %7s | %7s | %s\n", "codec", "offering", "slot", "Δbody", "Δintent", "ratio", "B0", "C0", "outcome")
	for _, measurement := range measurements {
		ratio := 0.0
		if measurement.deltaIntent != 0 {
			ratio = float64(measurement.deltaBody) / float64(measurement.deltaIntent)
		}
		fmt.Fprintf(&report, "%-60s | %-32s | %-26s | %8d | %8d | %6.3f | %7d | %7d | %s\n", measurement.codec, measurement.offering, measurement.slot, measurement.deltaBody, measurement.deltaIntent, ratio, measurement.baseBody, measurement.baseIntent, measurement.outcome)
	}
	t.Log(report.String())
}
