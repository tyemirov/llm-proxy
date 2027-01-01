package proxy_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
)

func TestImageModerationReportsBlockedContentOnEveryRoute(t *testing.T) {
	const streamedResponse = "data: " + `{"type":"response.created","sequence_number":0,"response":{"id":"resp_moderated","status":"in_progress"}}` + "\n\n"
	for _, route := range []struct {
		name, surface string
		stream        bool
		status        int
		contentType   string
		body          string
	}{
		{"Images request", "images", false, http.StatusBadRequest, "application/json", `{"error":%s}`},
		{"Images stream", "images", true, http.StatusOK, "text/event-stream", "data: " + `{"type":"error","error":%s}` + "\n\n"},
		{"Responses request", "responses", false, http.StatusBadRequest, "application/json", `{"error":%s}`},
		{"Responses result", "responses", false, http.StatusOK, "application/json", `{"id":"resp_moderated","status":"failed","error":%s}`},
		{"Responses stream error", "responses", true, http.StatusOK, "text/event-stream", streamedResponse + "data: " + `{"type":"error","error":%s}` + "\n\n"},
		{"Responses stream result", "responses", true, http.StatusOK, "text/event-stream", streamedResponse + "data: " + `{"type":"response.failed","sequence_number":1,"response":{"id":"resp_moderated","status":"failed","error":%s}}` + "\n\n"},
	} {
		for _, block := range []struct {
			name, details, code string
			categories          []string
		}{
			{"input with several categories", `{"moderation_stage":"input","categories":["violence","sexual"]}`, "image_moderation_input", []string{"violence", "sexual"}},
			{"output", `{"moderation_stage":"output","categories":["self-harm"]}`, "image_moderation_output", []string{"self-harm"}},
			{"no stage", `{"categories":["hate"]}`, "image_moderation_blocked", []string{"hate"}},
			{"unrecognized category only", `{"moderation_stage":"input","categories":["PRIVATE_LABEL"]}`, "image_moderation_input", nil},
		} {
			t.Run(route.name+"/"+block.name, func(t *testing.T) {
				upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
					writer.Header().Set("Content-Type", route.contentType)
					writer.WriteHeader(route.status)
					_, _ = fmt.Fprintf(writer, route.body, `{"code":"moderation_blocked","moderation_details":`+block.details+`}`)
				}))
				defer upstream.Close()
				client := imageGenerationTestClient(t, upstream, testfixtures.ProviderCatalog(t), proxy.ProviderNameOpenAI)
				input := imageGenerationTestIntent()
				input.Surface, input.Stream = route.surface, route.stream
				if route.surface == "responses" {
					input.ResponsesModel = "gpt-6.2-sol"
				}
				accepted, err := client.CreateImageGeneration(t.Context(), "moderated-image", input)
				if err != nil {
					t.Fatal(err)
				}
				completed := waitForImageGeneration(t, client, accepted)
				if completed.State != proxy.MediaOperationStateFailed || completed.Error == nil || completed.Error.Code != block.code || !slices.Equal(completed.Error.ModerationCategories, block.categories) {
					t.Fatalf("operation=%+v error=%+v", completed, completed.Error)
				}
			})
		}
	}
}

func TestMCPMediaToolsReportModerationCategories(t *testing.T) {
	// The fixture's default capacity reserves its only slot for interactive requests.
	fixture := newMCPFixtureWithConfig(t, http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprint(writer, `{"error":{"code":"moderation_blocked","moderation_details":{"moderation_stage":"input","categories":["violence","sexual"]}}}`)
	}), proxy.Configuration{AssetStorePath: t.TempDir(), UpstreamCapacity: testfixtures.UpstreamCapacity(4, 4)})
	owner := managementSessionCookie(t, "image-owner")
	tenantID := requestManagementAccount(t, fixture.router, owner).Tenants[0].ID
	connection := accountConnectionExchange(t, fixture.router, owner, http.MethodPost, "/connections", map[string]any{"name": "Images", "provider": proxy.ProviderNameOpenAI, "fields": map[string]string{"api_key": "image-provider-secret"}}, http.StatusCreated)
	accountConnectionExchange(t, fixture.router, owner, http.MethodPut, "/tenants/"+tenantID+"/connections/"+proxy.ProviderNameOpenAI, map[string]any{"kind": "account_connection", "resource_id": connection["id"]}, http.StatusOK)
	configuration, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{BaseURL: fixture.server.URL, Secret: generateManagementTenantSecret(t, fixture.router, owner, tenantID)})
	if err != nil {
		t.Fatal(err)
	}
	httpClient, err := llmproxyclient.NewClient(configuration, fixture.server.Client())
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := httpClient.CreateImageGeneration(t.Context(), "mcp-moderated-image", imageGenerationTestIntent())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := httpClient.WaitMediaOperation(t.Context(), accepted.OperationID, 5*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	client := fixture.client(t, "image-owner")
	want := map[string]any{"code": "image_moderation_input", "moderation_categories": []any{"violence", "sexual"}}
	for _, tool := range []string{"llm_proxy.get_media_operation", "llm_proxy.cancel_media_operation"} {
		result := mcpCall(t, client, tool, map[string]any{"tenant_id": tenantID, "operation_id": accepted.OperationID})
		content, ok := result.StructuredContent.(map[string]any)
		if result.IsError || !ok || !reflect.DeepEqual(content["error"], want) {
			t.Fatalf("%s: %+v", tool, result)
		}
	}
}
