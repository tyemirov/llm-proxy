package integration_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/internal/testfixtures/catalogdata"
	"github.com/tyemirov/llm-proxy/internal/testhttp"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

const (
	fullCleanupOrigin         = "https://generativelanguage.googleapis.com"
	fullCleanupRunning        = "running interaction"
	fullCleanupPending        = `{"id":"full-cleanup-interaction","status":"in_progress"}`
	fullCleanupTimeoutSeconds = 2
	fullCleanupLimit          = 5 * time.Second
)

type fullCleanupTransport struct {
	release chan struct{}
}

func (transport fullCleanupTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method == http.MethodPost {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		if !strings.Contains(string(body), fullCleanupRunning) {
			select {
			case <-transport.release:
			case <-request.Context().Done():
				return nil, request.Context().Err()
			}
		}
	}
	return completedTimeoutContractResponse(fullCleanupPending), nil
}

// The queue of the origin stays full past the request deadline. Cancellation
// and deletion of the interaction then share one cleanup limit, so the client
// receives its timeout after one limit.
func TestIntegrationFullQueueDelaysGeminiTimeoutByOneCleanupLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		catalog := testfixtures.ShippedProviderCatalog(t)
		offerings := catalog.ModelCatalog().Offerings
		index := slices.IndexFunc(offerings, func(offering proxy.ProviderOffering) bool {
			return offering.Provider == proxy.ProviderNameGemini && offering.ExecutionLifecycle == "pollable_resource" && slices.Contains(offering.Operations, proxy.ModelOperationText)
		})
		if index < 0 {
			t.Fatal("no Gemini offering supports background text requests")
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
		originIndex := slices.IndexFunc(capacity.Origins, func(rule proxy.UpstreamOriginCapacity) bool { return rule.Origin == fullCleanupOrigin })
		if originIndex < 0 {
			t.Fatalf("the shipped configuration has no %s allocation", fullCleanupOrigin)
		}
		capacity.Origins[originIndex].Active, capacity.Origins[originIndex].Queued = 1, 1

		transport := fullCleanupTransport{release: make(chan struct{})}
		original := proxy.HTTPClient
		proxy.HTTPClient = &http.Client{Transport: transport}
		t.Cleanup(func() { proxy.HTTPClient = original })
		tenant := testfixtures.ManagedTenant{
			Secret:       serviceSecretValue,
			Defaults:     proxy.TenantDefaults{Provider: proxy.ProviderNameGemini, Model: model},
			ProviderKeys: map[string]string{proxy.ProviderNameGemini: "gemini-key"},
		}
		configuration := proxy.Configuration{ProviderCatalog: catalog, UpstreamCapacity: capacity, AssetStorePath: t.TempDir(), AssetRetentionSeconds: 3600, RequestTimeoutSeconds: 60}
		router, err := testfixtures.BuildManagedRouter(t, configuration, zap.NewNop().Sugar(), tenant)
		if err != nil {
			t.Fatal(err)
		}
		submit := func(content string, timeoutSeconds int) <-chan int {
			status := make(chan int, 1)
			request := testhttp.BearerRequest(http.MethodPost, "/v2?provider=gemini", strings.NewReader(`{"model":"`+model+`","messages":[{"role":"user","content":"`+content+`"}]}`), serviceSecretValue)
			request.Header.Set("Content-Type", contentTypeJSON)
			request.Header.Set(llmproxycontract.HeaderRequestTimeoutSeconds, strconv.Itoa(timeoutSeconds))
			go func() {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				status <- response.Code
			}()
			synctest.Wait()
			return status
		}

		started := time.Now()
		running := submit(fullCleanupRunning, fullCleanupTimeoutSeconds)
		active := submit("active slot", 30)
		queued := submit("queued slot", 30)
		if status := <-running; status != http.StatusGatewayTimeout {
			t.Errorf("status=%d want=%d", status, http.StatusGatewayTimeout)
		}
		if elapsed, want := time.Since(started), fullCleanupTimeoutSeconds*time.Second+fullCleanupLimit; elapsed != want {
			t.Errorf("elapsed=%s want=%s", elapsed, want)
		}
		close(transport.release)
		<-active
		<-queued
	})
}
