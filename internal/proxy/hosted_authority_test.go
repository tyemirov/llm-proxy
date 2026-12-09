package proxy_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

// TestHostedAuthorityOutsideOfferingsDeniedAcrossPublicInterfaces selects
// prepaid access for a provider whose enabled offerings exclude every requested
// model and checks that no public interface dispatches hosted work while the
// access is active, its billing account is suspended, or it is detached.
func TestHostedAuthorityOutsideOfferingsDeniedAcrossPublicInterfaces(t *testing.T) {
	var dispatches atomic.Int64
	catalog := testfixtures.ProviderCatalog(t)
	configuration := withHostedTextOfferings(proxy.Configuration{ProviderCatalog: catalog, AssetStorePath: t.TempDir()}, proxy.ProviderNameOpenAI, "gpt-6.2-sol")
	fixture := newMCPFixtureWithConfig(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		dispatches.Add(1)
		writer.WriteHeader(http.StatusBadGateway)
	}), configuration)
	server := fixture.server
	operator := managementSessionCookieWithEmail(t, "authority-operator", testManagementAdminEmail)
	owner := managementSessionCookie(t, "authority-owner")
	tenant := requestManagementAccount(t, fixture.router, owner).Tenants[0].ID
	account := hostedResourceID(t, requireHostedHTTP(t, server, owner, http.MethodPost, "/billing-accounts", `{"currency":"USD"}`, "billing", http.StatusCreated))
	requireHostedHTTP(t, server, operator, http.MethodPost, "/platform-connections", `{"name":"Hosted","provider":"openai","fields":{"api_key":"sk-user-openai"}}`, "platform", http.StatusCreated)
	selectPrepaidAccess(t, server, owner, tenant, proxy.ProviderNameOpenAI)
	secret := generateManagementTenantSecret(t, fixture.router, owner, tenant)
	client := fixture.client(t, "authority-owner")
	for _, state := range []string{"active", "suspended", "detached"} {
		switch state {
		case "suspended":
			requireHostedHTTP(t, server, operator, http.MethodPatch, "/billing-accounts/"+account+"/prepaid-access", `{"revision":1,"state":"suspended","reason":"Authority transition"}`, "", http.StatusOK)
		case "detached":
			requireHostedHTTP(t, server, owner, http.MethodDelete, "/tenants/"+tenant+"/connections/openai?clear_defaults=true", "", "", http.StatusNoContent)
		}
		t.Run(state, func(t *testing.T) {
			// A detached provider has no credentials, so its requests fail as unconfigured.
			for _, scenario := range []struct {
				path, body       string
				status, detached int
			}{
				{"/?provider=openai&model=gpt-6-astra", `{"prompt":"Hosted request"}`, http.StatusForbidden, http.StatusConflict},
				{"/v2?provider=openai&model=gpt-6-astra", `{"messages":[{"role":"user","content":"Hosted request"}]}`, http.StatusForbidden, http.StatusConflict},
				{"/v1/chat/completions", `{"model":"openai/gpt-6-astra","messages":[{"role":"user","content":"Hosted request"}]}`, http.StatusForbidden, http.StatusBadRequest},
				{"/v1/responses", `{"model":"openai/gpt-6-astra","input":"Hosted request"}`, http.StatusForbidden, http.StatusBadRequest},
				{llmproxycontract.MediaOperationsPath, `{"capability":"image.generate","provider":"openai","model":"gpt-image-2","input":{"prompt":"Hosted image"},"controls":{}}`, http.StatusUnprocessableEntity, http.StatusUnprocessableEntity},
			} {
				request, err := http.NewRequest(http.MethodPost, server.URL+scenario.path, strings.NewReader(scenario.body))
				if err != nil {
					t.Fatal(err)
				}
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set("Authorization", "Bearer "+secret)
				request.Header.Set("Idempotency-Key", "authority-"+state)
				response, err := server.Client().Do(request)
				if err != nil {
					t.Fatal(err)
				}
				payload, err := io.ReadAll(response.Body)
				response.Body.Close()
				if err != nil {
					t.Fatal(err)
				}
				want := scenario.status
				if state == "detached" {
					want = scenario.detached
				}
				if response.StatusCode != want {
					t.Fatalf("%s: status=%d want=%d body=%s", scenario.path, response.StatusCode, want, payload)
				}
			}
			for _, protocol := range []string{"native", "client"} {
				var body bytes.Buffer
				writer := multipart.NewWriter(&body)
				field, path := "audio", "/dictate?provider=openai&model=gpt-transcribe"
				status := http.StatusForbidden
				if state == "detached" {
					status = http.StatusConflict
				}
				if protocol == "client" {
					if state == "detached" {
						status = http.StatusBadRequest
					}
					field, path = "file", "/v1/audio/transcriptions"
					if err := writer.WriteField("model", "openai/gpt-transcribe"); err != nil {
						t.Fatal(err)
					}
				}
				file, err := writer.CreateFormFile(field, "recording.wav")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := file.Write([]byte("controlled audio")); err != nil {
					t.Fatal(err)
				}
				if err := writer.Close(); err != nil {
					t.Fatal(err)
				}
				request, err := http.NewRequest(http.MethodPost, server.URL+path, &body)
				if err != nil {
					t.Fatal(err)
				}
				request.Header.Set("Content-Type", writer.FormDataContentType())
				request.Header.Set(llmproxycontract.HeaderIdempotencyKey, "dictation-authority-"+state)
				request.Header.Set("Authorization", "Bearer "+secret)
				response, err := server.Client().Do(request)
				if err != nil {
					t.Fatal(err)
				}
				payload, err := io.ReadAll(response.Body)
				response.Body.Close()
				if err != nil {
					t.Fatal(err)
				}
				if response.StatusCode != status {
					t.Fatalf("%s transcription status=%d body=%s", protocol, response.StatusCode, payload)
				}
			}
			for _, tool := range []struct {
				name      string
				arguments map[string]any
			}{
				{"llm_proxy.generate_text", map[string]any{"tenant_id": tenant, "provider": "openai", "model": "gpt-6-astra", "messages": []map[string]string{{"role": "user", "content": "Hosted request"}}}},
				{"llm_proxy.create_media_operation", map[string]any{"tenant_id": tenant, "idempotency_key": "mcp-authority-" + state, "capability": "image.generate", "provider": "openai", "model": "gpt-image-2", "input": map[string]any{"prompt": "Hosted image"}, "controls": map[string]any{}}},
			} {
				result := mcpCall(t, client, tool.name, tool.arguments)
				if !result.IsError {
					t.Fatalf("%s authorized unavailable hosted access", tool.name)
				}
			}
			if dispatches.Load() != 0 {
				t.Fatalf("hosted admission dispatched %d upstream requests", dispatches.Load())
			}
		})
	}
}
