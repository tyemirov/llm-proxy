package proxy

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"go.uber.org/zap"
)

// Hold each file POST at the last boundary before the network. The accepted
// worker and connection can change while it waits for an admission permit.
func TestGeminiImageStagingAuthority(t *testing.T) {
	for _, name := range []string{"rotation", "cancellation", "lost claim", "changed binding", "cancelled context", "removed assignment", "missing operation"} {
		t.Run(name, func(t *testing.T) {
			f := newMediaOperationInternalFixture(t)
			record := f.record(MediaOperationStateQueued, MediaProviderExecutionNotDispatched)
			claimed, generation, _, err := f.service.claim("worker", record.OperationID)
			if err != nil {
				t.Fatal(err)
			}
			var methods []string
			last := dispatchGateHTTPDoer{next: geminiEdgeDoer(func(r *http.Request) (*http.Response, error) {
				methods = append(methods, r.Method)
				return geminiEdgeResponse(http.StatusOK, strings.NewReader(""), nil), nil
			})}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			count := 0
			f.service.httpClient = geminiEdgeDoer(func(r *http.Request) (*http.Response, error) {
				scope := r.Context().Value(upstreamScopeContextKey{}).(upstreamRequestScope)
				if scope.account != "connection-internal" || scope.tenant != claimed.TenantID || scope.operationID != record.OperationID || scope.class != upstreamTransfer {
					t.Fatalf("wrong scope: %+v", scope)
				}
				count++
				if count == 2 {
					var err error
					switch name {
					case "rotation":
						err = f.database.Model(&managedAccountConnectionRecord{ID: "connection-internal"}).Update("version", 4).Error
					case "cancellation":
						err = f.database.Model(&record).Update("cancellation_state", MediaCancellationRequested).Error
					case "lost claim":
						err = f.database.Delete(&mediaOperationClaimRecord{OperationID: record.OperationID}).Error
					case "changed binding":
						err = f.database.Model(&record).Update("execution_binding", "replaced").Error
					case "removed assignment":
						err = f.database.Where(&managedTenantConnectionRecord{TenantID: claimed.TenantID, ProviderID: claimed.Provider}).Delete(&managedTenantConnectionRecord{}).Error
					case "missing operation":
						err = f.database.Delete(&mediaOperationRecord{OperationID: record.OperationID}).Error
					case "cancelled context":
						cancel()
					}
					if err != nil {
						t.Fatal(err)
					}
				}
				return last.Do(r)
			})
			preparation := mediaImageFileTransport{service: f.service, record: claimed, generation: generation}
			send := func(ctx context.Context, method string) error {
				response, err := preparation.Do(httptest.NewRequestWithContext(ctx, method, "https://gemini.test/upload", nil))
				if response != nil {
					response.Body.Close()
				}
				return err
			}
			if err := send(ctx, http.MethodPost); err != nil {
				t.Fatal(err)
			}
			if err := send(ctx, http.MethodPost); !errors.Is(err, errUpstreamNotDispatched) {
				t.Fatalf("upload crossed revoked authority: %v", err)
			}
			if err := send(context.WithoutCancel(ctx), http.MethodDelete); err != nil || !slices.Equal(methods, []string{"POST", "DELETE"}) {
				t.Fatalf("cleanup %v methods %v", err, methods)
			}
		})
	}
}

// File transfers need hosted authority but never reserve a generation attempt.
func TestGeminiImageFileHostedAuthority(t *testing.T) {
	f := newMediaOperationInternalFixture(t)
	record := f.record(MediaOperationStateQueued, MediaProviderExecutionNotDispatched)
	claimed, generation, _, err := f.service.claim("worker", record.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	var methods []string
	var roles []hostedProviderRole
	f.service.httpClient = dispatchGateHTTPDoer{next: geminiEdgeDoer(func(r *http.Request) (*http.Response, error) {
		methods = append(methods, r.Method)
		return geminiEdgeResponse(http.StatusOK, strings.NewReader(""), nil), nil
	})}
	preparation := mediaImageFileTransport{service: f.service, record: claimed, generation: generation,
		hosted: func(ctx context.Context, role hostedProviderRole) error {
			roles = append(roles, role)
			if len(roles) > 2 && role == hostedProviderStaging {
				return errHostedAuthorityDenied
			}
			return nil
		},
	}
	for n, method := range []string{http.MethodPost, http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
		response, err := preparation.Do(httptest.NewRequestWithContext(t.Context(), method, "https://gemini.test/files", nil))
		if response != nil {
			response.Body.Close()
		}
		if n == 2 || n == 3 {
			if !errors.Is(err, errHostedAuthorityDenied) {
				t.Fatalf("transfer %d %s lost denial: %v", n, method, err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(roles, []hostedProviderRole{hostedProviderStaging, hostedProviderAuxiliary, hostedProviderStaging, hostedProviderAuxiliary}) ||
		!slices.Equal(methods, []string{"POST", "GET", "DELETE"}) {
		t.Fatalf("roles %v methods %v", roles, methods)
	}
	var current mediaOperationRecord
	if err := f.database.First(&current, &mediaOperationRecord{OperationID: record.OperationID}).Error; err != nil || current.ProviderExecutionState != MediaProviderExecutionNotDispatched {
		t.Fatalf("generation state %s: %v", current.ProviderExecutionState, err)
	}
}

// A slow DELETE must not consume a successful generation's remaining time.
// Cancellation while polling a receipt must still delete that verified file.
func TestGeminiImageFileCleanupLifecycle(t *testing.T) {
	for _, test := range []struct {
		name, state string
		paid        bool
	}{
		{"deadline during delete", MediaOperationStateSucceeded, true},
		{"cancellation during staging", MediaOperationStateCancelled, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newMediaOperationInternalFixture(t)
			f.service.claimRenewal = 100 * time.Millisecond
			record := f.queuedRecord(t, time.Now().Add(time.Second))
			record.Capability = llmproxycontract.MediaCapabilityImageEdit
			if err := f.database.Model(&record).Update("capability", record.Capability).Error; err != nil {
				t.Fatal(err)
			}
			var paid, deleted atomic.Bool
			data := []byte("png")
			var operation context.Context
			f.service.httpClient = dispatchGateHTTPDoer{next: geminiEdgeDoer(func(r *http.Request) (*http.Response, error) {
				switch r.Method {
				case http.MethodPost:
					if r.Header.Get(geminiUploadCommandHeader) == geminiUploadCommandStart {
						h := make(http.Header)
						h.Set(geminiUploadURLHeader, "https://provider.test/upload")
						return geminiEdgeResponse(http.StatusOK, strings.NewReader(""), h), nil
					}
					state := "ACTIVE"
					if !test.paid {
						state = "PROCESSING"
						if _, err := f.service.cancel(t.Context(), f.tenant, record.OperationID); err != nil {
							t.Error(err)
						}
					}
					body := fmt.Sprintf(`{"file":{"name":"files/first","mimeType":"image/png","sizeBytes":"3","sha256Hash":"%s","uri":"https://provider.test/files/first","state":"%s"}}`, base64.StdEncoding.EncodeToString([]byte(mediaSHA256Hex(data))), state)
					return geminiEdgeResponse(http.StatusOK, strings.NewReader(body), nil), nil
				case http.MethodDelete:
					if deleted.Swap(true) || r.URL.Path != "/files/first" {
						t.Error("wrong cleanup target")
					}
					<-operation.Done()
					if r.Context().Err() != nil || (test.paid && !errors.Is(operation.Err(), context.DeadlineExceeded)) {
						t.Errorf("operation %v cleanup %v", operation.Err(), r.Context().Err())
					}
					var claim mediaOperationClaimRecord
					if err := f.database.First(&claim, &mediaOperationClaimRecord{OperationID: record.OperationID}).Error; err != nil {
						t.Errorf("worker released before cleanup: %v", err)
					}
					return geminiEdgeResponse(http.StatusNoContent, strings.NewReader(""), nil), nil
				default:
					t.Errorf("unexpected request %s", r.Method)
					return nil, ErrProviderAPI
				}
			})}
			f.service.adapters[mediaOperationAdapterKey(record.Capability, record.Provider, record.Model)] = mediaOperationContextAdapter{
				mediaOperationInternalAdapter: f.adapter,
				execute: func(ctx context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
					operation = ctx
					if err := request.HTTP.filePreparation.stage(ctx, providerDefinition{textBaseURL: "https://provider.test"}, []geminiImagePart{{Type: "image", MIMEType: "image/png", Data: data}}); err != nil {
						if test.paid {
							t.Errorf("stage failed: %v", err)
						}
						return MediaOperationExecutionResult{State: MediaOperationStateFailed}
					}
					if err := request.Dispatch(ctx); err != nil {
						t.Errorf("generation dispatch: %v", err)
					}
					paid.Store(true)
					return MediaOperationExecutionResult{State: MediaOperationStateSucceeded, Outputs: []MediaOperationOutput{{MIMEType: "image/png", Data: data}}}
				},
			}
			if err := f.service.executeOperation("worker", record.OperationID); err != nil {
				t.Fatal(err)
			}
			f.service.workers.Wait()
			stored := f.storedRecord(t, record.OperationID)
			if stored.PublicState != test.state || paid.Load() != test.paid || !deleted.Load() {
				t.Fatalf("terminal %s paid %v deleted %v", stored.PublicState, paid.Load(), deleted.Load())
			}
		})
	}
}

// Even a transport that fails to unwind after cancellation cannot keep the
// operation alive indefinitely.
func TestGeminiImageFileCleanupStagingTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service := &mediaOperationService{claimRenewal: time.Minute, logger: zap.NewNop().Sugar()}
		files := &mediaImageFileTransport{service: service}
		files.batch.Store(&mediaImageFileBatch{ready: make(chan []geminiUploadedFile)})
		start := time.Now()
		files.release(t.Context())
		service.workers.Wait()
		if elapsed := time.Since(start); elapsed != geminiInteractionCleanupTimeout {
			t.Fatalf("unexpected cleanup wait %s", elapsed)
		}
	})
}
