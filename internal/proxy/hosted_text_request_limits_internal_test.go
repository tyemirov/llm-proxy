package proxy

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
)

func hostedTextBoundMaxima(bounds []CatalogUsageBound) map[string]string {
	maxima := make(map[string]string, len(bounds))
	for _, bound := range bounds {
		maxima[bound.Dimension] = bound.Maximum
	}
	return maxima
}

func hostedTextLimitValue(value int) *int { return &value }

// I356: a single-attempt text reservation follows the request input and the
// requested output limit within the catalog ceilings.
func TestHostedTextReservationFollowsRequestLimits(t *testing.T) {
	catalog, conditions := hostedRatingTextCatalog()
	inputCeiling := 1_000_000
	catalog.Offerings[0].Limits = []CatalogLimit{{ID: "input_tokens", Value: &inputCeiling, Unit: "tokens"}}
	catalog.Offerings[0].OutputTokenLimit = 100_000
	requested := hostedTextRequestLimits{inputTokens: hostedTextLimitValue(5000), outputTokens: hostedTextLimitValue(2000)}
	for _, test := range []struct {
		name     string
		attempts uint32
		limits   hostedTextRequestLimits
		input    string
		output   string
	}{
		{"request limits", 1, requested, "5000", "2000"},
		{"catalog ceilings without request limits", 1, hostedTextRequestLimits{}, "1000000", "100000"},
		{"catalog ceilings below request limits", 1, hostedTextRequestLimits{inputTokens: hostedTextLimitValue(2_000_000), outputTokens: hostedTextLimitValue(200_000)}, "1000000", "100000"},
		{"catalog ceilings for several attempts", 2, requested, "1000000", "100000"},
	} {
		for _, codec := range []string{CatalogProtocolOpenAIResponses, CatalogProtocolAnthropicMessages, CatalogProtocolDashScopeResponses, CatalogProtocolXAIResponses, CatalogProtocolOpenAIChatCompletions, CatalogProtocolGeminiInteractions, CatalogProtocolVertexGenerateContent} {
			t.Run(test.name+"/"+codec, func(t *testing.T) {
				scope := hostedTextPriceScopeForTest(t, catalog, categoricalPriceConditions(conditions), test.attempts)
				_, bounds, err := scope.pricing(codec, ratingTestAcceptanceTime(), false, test.limits)
				if err != nil {
					t.Fatal(err)
				}
				// Only these protocols cap every billed output token with the
				// request output limit, including reasoning and thinking.
				output := test.output
				if codec != CatalogProtocolOpenAIResponses && codec != CatalogProtocolAnthropicMessages {
					output = "100000"
				}
				maxima := hostedTextBoundMaxima(bounds)
				if maxima["input_tokens"] != test.input || maxima["cache_read_tokens"] != test.input || maxima["output_tokens"] != output {
					t.Fatalf("bounds=%v want input=%s output=%s", maxima, test.input, output)
				}
				if reasoning, separate := maxima["reasoning_tokens"]; separate && reasoning != "100000" {
					t.Fatalf("separate reasoning bound=%s want the model output limit", reasoning)
				}
			})
		}
	}
}

// I356: Anthropic cache writes are separate prompt input quantities, so each
// uses the request input bound.
func TestHostedTextReservationBoundsAnthropicCacheWrites(t *testing.T) {
	catalog, conditions := hostedRatingTextCatalog()
	inputCeiling := 1_000_000
	catalog.Offerings[0].Limits = []CatalogLimit{{ID: "input_tokens", Value: &inputCeiling, Unit: "tokens"}}
	catalog.Offerings[0].OutputTokenLimit = 100_000
	fiveMinutes, hour := conditions, conditions
	fiveMinutes.CacheClass, hour.CacheClass = "write_5m", "write_1h"
	catalog.Prices[0].Rates = append(catalog.Prices[0].Rates,
		CatalogPriceRate{Component: "prompt_cache_write_tokens", Currency: "USD", Rate: "2.5", Unit: "USD/1M_tokens", Conditions: fiveMinutes},
		CatalogPriceRate{Component: "prompt_cache_write_tokens", Currency: "USD", Rate: "4", Unit: "USD/1M_tokens", Conditions: hour})
	scope := hostedTextPriceScopeForTest(t, catalog, categoricalPriceConditions(conditions), 1)
	_, bounds, err := scope.pricing(CatalogProtocolAnthropicMessages, ratingTestAcceptanceTime(), false, hostedTextRequestLimits{inputTokens: hostedTextLimitValue(5000), outputTokens: hostedTextLimitValue(2000)})
	if err != nil {
		t.Fatal(err)
	}
	maxima := hostedTextBoundMaxima(bounds)
	for _, dimension := range []string{"input_tokens", "cache_read_tokens", "cache_write_5m_tokens", "cache_write_1h_tokens"} {
		if maxima[dimension] != "5000" {
			t.Fatalf("%s bound=%q in %v want the request input bound", dimension, maxima[dimension], maxima)
		}
	}
	if maxima["output_tokens"] != "2000" {
		t.Fatalf("output bound=%q want the requested output limit", maxima["output_tokens"])
	}
}

// I356 uses a fixed two-tier price fixture to verify exact reservation amounts.
func TestHostedTextReservationSelectsTierFromRequestInput(t *testing.T) {
	catalog := internalCanonicalProviderCatalog().modelCatalog
	verified := hostedInventoryVerificationTime(t, catalog)
	settings, err := newHostedRuntimeSettings(&HostedConfiguration{Offerings: []HostedOfferingConfiguration{{Provider: "openai", Model: "gpt-6.2-sol", Operation: ModelOperationText, MaximumAttempts: 1,
		Conditions: CatalogPriceConditions{BillingMode: "standard", ServiceTier: "standard"}}}}, catalog)
	if err != nil {
		t.Fatal(err)
	}
	scope := settings.offerings[hostedOfferingKey{"openai", "gpt-6.2-sol", ModelOperationText}].text
	for _, test := range []struct {
		name     string
		limits   hostedTextRequestLimits
		reserved int64
	}{
		// 922000 input tokens select the long-context tier: (922000*4 + 922000*0.2 + 128000*15) / 1M * 1.3.
		{"catalog ceilings", hostedTextRequestLimits{}, 754},
		// (6096*2 + 6096*0.1 + 128000*10) / 1M * 1.3 = 1.6806...
		{"request input", hostedTextRequestLimits{inputTokens: hostedTextLimitValue(6096)}, 169},
		// (6096*2 + 6096*0.1 + 4096*10) / 1M * 1.3 = 0.0698...
		{"request input and output", hostedTextRequestLimits{inputTokens: hostedTextLimitValue(6096), outputTokens: hostedTextLimitValue(4096)}, 7},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot, bounds, err := scope.pricing(CatalogProtocolOpenAIResponses, verified, false, test.limits)
			if err != nil {
				t.Fatal(err)
			}
			maximum, err := snapshot.MaximumCharge(bounds, 1)
			if err != nil || maximum.ReservedCents != test.reserved {
				t.Fatalf("maximum=%+v error=%v want reserved cents=%d", maximum, err, test.reserved)
			}
		})
	}
}

// I356: the request limits come from the validated request. Media inputs and
// provider web search keep the catalog input ceiling.
func TestHostedTextRequestLimitsFollowValidatedRequest(t *testing.T) {
	text := chatRequestParameters{messages: chatMessages{{role: chatRoleSystem, content: "tenant system prompt"}, {role: chatRoleUser, content: "ordinary prompt"}}}
	limits := newHostedTextRequestLimits(text, hostedTextIntent(text))
	if limits.inputTokens == nil || *limits.inputTokens != len(hostedTextIntent(text))+hostedTextInputOverheadTokens || limits.outputTokens != nil {
		t.Fatalf("text request limits=%+v", limits)
	}

	requested := text
	requested.maxTokens = hostedTextLimitValue(300)
	limits = newHostedTextRequestLimits(requested, hostedTextIntent(requested))
	if limits.outputTokens == nil || *limits.outputTokens != 300 || *limits.inputTokens != len(hostedTextIntent(requested))+hostedTextInputOverheadTokens {
		t.Fatalf("requested output limits=%+v", limits)
	}
	*requested.maxTokens = 600
	if *limits.outputTokens != 300 {
		t.Fatal("request limits alias the mutable request output limit")
	}

	searched := text
	searched.webSearchEnabled = true
	if limits := newHostedTextRequestLimits(searched, hostedTextIntent(searched)); limits.inputTokens != nil {
		t.Fatalf("web search request input limit=%d", *limits.inputTokens)
	}

	attached := text
	attached.messages = chatMessages{{role: chatRoleUser, content: "describe", attachments: []messageMedia{{mediaType: messageMediaTypeImage, mimeType: "image/png", contentSHA256: strings.Repeat("a", 64), sizeBytes: 10}}}}
	if limits := newHostedTextRequestLimits(attached, hostedTextIntent(attached)); limits.inputTokens != nil {
		t.Fatalf("media request input limit=%d", *limits.inputTokens)
	}
}

// I356 acceptance: one USD 5 purchase pays for an ordinary gpt-6.2-sol request
// at catalog prices. A requested output limit narrows the reservation, and
// reported usage above a request bound needs review.
func TestHostedRuntimeFundsOrdinaryRequestFromMinimumPurchase(t *testing.T) {
	calls := &atomic.Int64{}
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodDelete {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		calls.Add(1)
		body, _ := io.ReadAll(request.Body)
		inputTokens, outputTokens := 1000, 100
		if strings.Contains(string(body), "oversized input") {
			inputTokens = 50_000
		}
		if strings.Contains(string(body), "oversized output") {
			outputTokens = 5000
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"id":"funded-provider-result","status":"completed","output_text":"funded result","usage":{"input_tokens":`+strconv.Itoa(inputTokens)+`,"output_tokens":`+strconv.Itoa(outputTokens)+`,"input_tokens_details":{"cached_tokens":0},"output_tokens_details":{"reasoning_tokens":0}}}`)
	}))
	t.Cleanup(upstream.Close)
	fixture := newHostedRuntimeTextFixtureForUpstream(t, upstream, calls, true)
	database := fixture.database
	application, err := buildProxyApplicationForTest(t, fixture.configuration, zap.NewNop().Sugar(), func(ManagementConfiguration, *providerRegistry) (*managedTenantStore, error) {
		return fixture.store, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- application.serve(ctx, listener) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("normal runtime shutdown: %v", err)
		}
	})
	baseURL := "http://" + listener.Addr().String()

	settlements := func(want int64) func() bool {
		return func() bool {
			var count int64
			if err := database.database.Model(&managedFundsSettlementRecord{}).Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			return count == want
		}
	}
	seedHostedFunds(t, database, 500)
	hostedRuntimeHTTPPayload(t, baseURL, "minimum-purchase", map[string]any{"prompt": "ordinary prompt"}, http.StatusOK)
	awaitHostedRuntimeState(t, "ordinary request settlement", settlements(1))
	ordinary := hostedRuntimeRetainedPrice(t, database, "minimum-purchase")
	maxima := hostedTextBoundMaxima(ordinary.Bounds)
	input, err := strconv.Atoi(maxima["input_tokens"])
	if err != nil || input <= hostedTextInputOverheadTokens || input > hostedTextInputOverheadTokens+2048 || maxima["output_tokens"] != "128000" || ordinary.Maximum.ReservedCents >= 500 {
		t.Fatalf("ordinary request reservation bounds=%v maximum=%+v", maxima, ordinary.Maximum)
	}
	// (1000*2 + 100*10) / 1M * 1.3 = 39/10000 USD, below one cent.
	assertHostedFundsBalance(t, database, 500, 500)
	assertFundsCreditRemainder(t, database, "39", "10000")

	hostedRuntimeHTTPPayload(t, baseURL, "requested-output", map[string]any{"prompt": "ordinary prompt", "max_tokens": 4096}, http.StatusOK)
	awaitHostedRuntimeState(t, "requested output settlement", settlements(2))
	requested := hostedRuntimeRetainedPrice(t, database, "requested-output")
	if maxima := hostedTextBoundMaxima(requested.Bounds); maxima["output_tokens"] != "4096" || requested.Maximum.ReservedCents >= ordinary.Maximum.ReservedCents {
		t.Fatalf("requested output reservation bounds=%v maximum=%+v", maxima, requested.Maximum)
	}

	unresolved := func(want int64) func() bool {
		return func() bool {
			var requests []string
			if err := database.database.Model(&managedChargeRecord{}).Where(&managedChargeRecord{State: chargeLimitUnresolved}).Pluck("request_id", &requests).Error; err != nil {
				t.Fatal(err)
			}
			var count int64
			if err := database.database.Model(&managedFundsReservationRecord{}).Where(map[string]any{"state": fundsReservationReconciliation, "request_id": requests}).Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			return count == want
		}
	}
	hostedRuntimeHTTPPayload(t, baseURL, "oversized-input", map[string]any{"prompt": "oversized input"}, http.StatusOK)
	awaitHostedRuntimeState(t, "oversized input review", unresolved(1))
	hostedRuntimeHTTPPayload(t, baseURL, "oversized-output", map[string]any{"prompt": "oversized output", "max_tokens": 4096}, http.StatusOK)
	awaitHostedRuntimeState(t, "oversized output review", unresolved(2))
	if calls.Load() != 4 {
		t.Fatalf("provider calls=%d want 4", calls.Load())
	}
}

func hostedRuntimeRetainedPrice(t *testing.T, database *gormManagedTenantDatabase, key string) restoredHostedPriceDocument {
	t.Helper()
	var request managedJournalRequestRecord
	if err := database.database.Where(&managedJournalRequestRecord{KeyDigest: sha256Hex(key)}).First(&request).Error; err != nil {
		t.Fatalf("read journal request %s: %v", key, err)
	}
	var retained managedPriceSnapshotRecord
	if err := database.database.Where(&managedPriceSnapshotRecord{RequestID: request.ID}).First(&retained).Error; err != nil {
		t.Fatal(err)
	}
	_, document, err := restoreHostedPriceSnapshot(retained)
	if err != nil {
		t.Fatal(err)
	}
	return document
}

func awaitHostedRuntimeState(t *testing.T, description string, reached func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for !reached() {
		select {
		case <-deadline:
			t.Fatalf("normal runtime did not reach %s", description)
		case <-tick.C:
		}
	}
}
