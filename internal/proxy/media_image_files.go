package proxy

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"

	"gorm.io/gorm"
)

// Each file request gets a fresh authorization check after it leaves the
// admission queue. Only the separate image submission opens the operation's
// dispatch gate and records a billable attempt.
type mediaImageFileTransport struct {
	service    *mediaOperationService
	record     mediaOperationRecord
	generation uint64
	hosted     hostedMediaAuthorize
	batch      atomic.Pointer[mediaImageFileBatch]
}

func (files *mediaImageFileTransport) Do(request *http.Request) (*http.Response, error) {
	account, _, _ := strings.Cut(files.record.CredentialReference, ":v")
	scope := upstreamRequestScope{tenant: files.record.TenantID, account: account, operationID: files.record.OperationID, class: upstreamTransfer,
		dispatch: &upstreamDispatchGate{transition: func() error {
			return files.authorize(request.Context(), request.Method)
		}},
	}
	client := scopedUpstreamHTTPDoer{next: files.service.httpClient, scope: scope}
	return client.Do(request)
}

func (files *mediaImageFileTransport) authorize(ctx context.Context, method string) error {
	role := hostedProviderAuxiliary
	switch method {
	case http.MethodPost:
		role = hostedProviderStaging
		store := files.service.store
		err := store.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := checkMediaDispatchState(tx, files.record.OperationID, files.generation, files.record, store.now()); err != nil {
				return err
			}
			if files.hosted == nil {
				return checkMediaDispatchCredential(tx, files.record)
			}
			return nil
		})
		if err != nil {
			return err
		}
	case http.MethodGet, http.MethodDelete:
		// Existing uploads can still be inspected and deleted after cancellation.
	default:
		return errHostedAuthorityDenied
	}
	if files.hosted != nil {
		return files.hosted(ctx, role)
	}
	return nil
}

// The worker can observe cancellation while an upload is still returning.
// Register the batch before the first POST so it can collect partial receipts.
type mediaImageFileBatch struct {
	client  *geminiInteractionsClient
	baseURL string
	ready   chan []geminiUploadedFile
}

func (files *mediaImageFileTransport) stage(ctx context.Context, provider providerDefinition, parts []geminiImagePart) error {
	batch := &mediaImageFileBatch{
		client:  newGeminiInteractionsClient(newProviderTransportHTTPDoer(files, provider, provider.textAPIKey)),
		baseURL: provider.textBaseURL,
		ready:   make(chan []geminiUploadedFile, 1),
	}
	files.batch.Store(batch)
	uploaded, err := batch.client.stageGeminiImageParts(ctx, batch.baseURL, parts)
	batch.ready <- uploaded
	return err
}

// Release runs after the generation result is known and before the claim is
// released. Deleting temporary files consumes only its own bounded deadline.
func (files *mediaImageFileTransport) release(ctx context.Context) {
	batch := files.batch.Load()
	if batch == nil {
		return
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), geminiInteractionCleanupTimeout)
	defer cancel()
	files.service.runWithClaimRenewal(cleanup, files.record.OperationID, files.generation, func() MediaOperationExecutionResult {
		select {
		case uploaded := <-batch.ready:
			if err := batch.client.deleteGeminiFiles(cleanup, "", batch.baseURL, uploaded); err != nil {
				batch.client.logFileCleanupError(err, files.service.logger)
			}
		case <-cleanup.Done():
			batch.client.logFileCleanupError(cleanup.Err(), files.service.logger)
		}
		return MediaOperationExecutionResult{}
	})
}
