package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/internal/testfixtures/catalogdata"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gopkg.in/yaml.v3"
)

const (
	fullQueueOrigin     = "https://api.openai.com"
	fullQueueRunningKey = "full-queue-running"
	fullQueuePollWait   = time.Second
	fullQueuePending    = `{"id":"full-queue-response","status":"in_progress","background":true}`
	fullQueueCompleted  = `{"id":"full-queue-response","status":"completed","output_text":"{\"decision\":\"pass\"}"}`
)

// fullQueueTransport runs one background response and holds each foreground
// request until the test releases it.
type fullQueueTransport struct {
	backgroundCreates atomic.Int64
	completed         atomic.Bool
	release           chan struct{}
}

func (transport *fullQueueTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method == http.MethodPost {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		if !strings.Contains(string(body), `"background":true`) {
			select {
			case <-transport.release:
				return completedTimeoutContractResponse(fullQueueCompleted), nil
			case <-request.Context().Done():
				return nil, request.Context().Err()
			}
		}
		transport.backgroundCreates.Add(1)
	}
	if transport.completed.Load() {
		return completedTimeoutContractResponse(fullQueueCompleted), nil
	}
	return completedTimeoutContractResponse(fullQueuePending), nil
}

// One foreground request holds the active slot of the origin and another fills
// its queue. A status poll that this queue refuses must leave the running OpenAI
// response unchanged, so the client receives its answer without a new request.
func TestIntegrationFullQueueKeepsRunningOpenAIAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		catalog := testfixtures.ShippedProviderCatalog(t)
		offerings := catalog.ModelCatalog().Offerings
		index := slices.IndexFunc(offerings, func(offering proxy.ProviderOffering) bool {
			return offering.Provider == proxy.ProviderNameOpenAI && offering.WireContract == proxy.CatalogProtocolOpenAIResponses &&
				offering.ExecutionLifecycle == "pollable_resource" && offering.StructuredOutput != nil && slices.Contains(offering.Operations, proxy.ModelOperationText)
		})
		if index < 0 {
			t.Fatal("no OpenAI Responses offering supports background structured requests")
		}
		model := offerings[index].Model
		var shipped struct {
			Server struct {
				Capacity proxy.UpstreamCapacityConfiguration `yaml:"upstream_capacity"`
			} `yaml:"server"`
		}
		if err := yaml.Unmarshal(catalogdata.YAML(t, catalogdata.ShippedConfig), &shipped); err != nil {
			t.Fatal(err)
		}
		capacity := shipped.Server.Capacity
		originIndex := slices.IndexFunc(capacity.Origins, func(rule proxy.UpstreamOriginCapacity) bool { return rule.Origin == fullQueueOrigin })
		if originIndex < 0 {
			t.Fatalf("the shipped configuration has no %s allocation", fullQueueOrigin)
		}
		capacity.Origins[originIndex].Active, capacity.Origins[originIndex].Queued = 1, 1

		transport := &fullQueueTransport{release: make(chan struct{})}
		original := proxy.HTTPClient
		proxy.HTTPClient = &http.Client{Transport: transport}
		t.Cleanup(func() { proxy.HTTPClient = original })
		core, logs := observer.New(zap.InfoLevel)
		tenant := testfixtures.ManagedTenant{
			Secret:       serviceSecretValue,
			Defaults:     proxy.TenantDefaults{Provider: proxy.ProviderNameOpenAI, Model: model},
			ProviderKeys: map[string]string{proxy.ProviderNameOpenAI: openAIKeyValue},
		}
		configuration := proxy.Configuration{ProviderCatalog: catalog, UpstreamCapacity: capacity, AssetStorePath: t.TempDir(), AssetRetentionSeconds: 3600, RequestTimeoutSeconds: 15}
		router, err := testfixtures.BuildManagedRouter(t, configuration, zap.New(core).Sugar(), tenant)
		if err != nil {
			t.Fatal(err)
		}

		submit := func(key string, mode llmproxycontract.ExecutionMode) {
			t.Helper()
			payload := `{"model":"` + model + `","messages":[{"role":"user","content":"capacity"}],"structured_output":{"schema":{"type":"object","additionalProperties":false,"required":["decision"],"properties":{"decision":{"type":"string","enum":["pass"]}}}}}`
			request := testhttp.BearerRequest(http.MethodPost, "/v2?provider=openai", strings.NewReader(payload), serviceSecretValue)
			request.Header.Set("Content-Type", contentTypeJSON)
			request.Header.Set(llmproxycontract.HeaderPrefer, llmproxycontract.PreferenceRespondAsync)
			request.Header.Set(llmproxycontract.HeaderExecutionMode, string(mode))
			request.Header.Set(llmproxycontract.HeaderIdempotencyKey, key)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusAccepted {
				t.Fatalf("submit %s: status=%d body=%s", key, response.Code, response.Body.String())
			}
			synctest.Wait()
		}
		read := func() (int, string) {
			request := testhttp.BearerRequest(http.MethodGet, llmproxycontract.StructuredRequestPath, nil, serviceSecretValue)
			request.Header.Set(llmproxycontract.HeaderIdempotencyKey, fullQueueRunningKey)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			return response.Code, response.Body.String()
		}

		submit(fullQueueRunningKey, llmproxycontract.ExecutionModeBackground)
		submit("full-queue-active", llmproxycontract.ExecutionModeForeground)
		submit("full-queue-queued", llmproxycontract.ExecutionModeForeground)
		time.Sleep(fullQueuePollWait)
		synctest.Wait()
		refusals := logs.FilterMessage("upstream HTTP admission").FilterField(zap.String("decision", "rejected")).Len()
		if refusals == 0 {
			t.Fatal("the full queue refused no status poll")
		}
		if status, body := read(); status != http.StatusAccepted {
			t.Fatalf("a full queue ended the running request: refusals=%d status=%d body=%s", refusals, status, body)
		}

		transport.completed.Store(true)
		close(transport.release)
		time.Sleep(fullQueuePollWait)
		synctest.Wait()
		status, body := read()
		var answer struct {
			Decision string `json:"decision"`
		}
		if err := json.Unmarshal([]byte(body), &answer); err != nil || status != http.StatusOK || answer.Decision != "pass" {
			t.Fatalf("running answer: status=%d body=%s error=%v", status, body, err)
		}
		if creates := transport.backgroundCreates.Load(); creates != 1 {
			t.Fatalf("background creates=%d want=1", creates)
		}
	})
}
