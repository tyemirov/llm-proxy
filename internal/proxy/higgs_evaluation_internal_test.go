package proxy

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"gorm.io/gorm"
)

// Only the isolated billing and native-transport fixtures exercise synthetic
// hosted Higgs requests. Production assembly refuses those routes outright.
func allowSyntheticHostedHiggs(t *testing.T, service *mediaOperationService) {
	t.Helper()
	access, err := newHiggsEvaluation(nil, internalCanonicalProviderCatalog().ModelCatalog(), nil)
	if err != nil {
		t.Fatal(err)
	}
	access.permits = func(id string, _ bool) bool { return id == "managed-first" }
	service.store.higgs = access
	service.assets.higgs = access
}

func TestHiggsEvaluationNativeRoutesAndHostedDenial(t *testing.T) {
	catalog := internalShippedProviderCatalog(t).ModelCatalog()
	const owner = "managed-123456789abcdef0123456789abcdef0"
	const alternate = "preserved-tenant"
	ids := []string{owner, alternate}
	alias := ProviderOffering{Provider: "speech-lab", Model: "lab-clone", ProviderModel: ModelNameDictatorHiggsTTS3, WireContract: CatalogProtocolDictatorSpeechV1, Operations: []string{ModelOperationSpeechGeneration}}
	copyCatalog := catalog
	copyCatalog.Offerings = append(slices.Clone(catalog.Offerings), alias)
	access, err := newHiggsEvaluation(ids, copyCatalog, nil)
	if err != nil {
		t.Fatal(err)
	}
	ids[0] = "unlisted"
	for _, route := range []higgsRoute{
		{ProviderNameDictator, ModelNameDictatorHiggsTTS3, llmproxycontract.MediaCapabilityAudioSpeechGenerate},
		{ProviderNameDictator, ModelNameDictatorWhisperBase, llmproxycontract.MediaCapabilityAudioVoiceExtract},
		{alias.Provider, alias.Model, llmproxycontract.MediaCapabilityAudioSpeechGenerate},
	} {
		for _, id := range []string{owner, alternate, "unlisted", owner + "x", strings.ToUpper(owner)} {
			identity := tenant{identifier: tenantID(id), providerSettings: map[providerID]managedProviderSettings{providerID(route.provider): {connectionID: "self-managed"}}}
			if got, want := access.offers(identity, route.provider, route.model, route.capability), id == owner || id == alternate; got != want {
				t.Errorf("offer %+v for %s = %t", route, id, got)
			}
			identity.providerSettings[providerID(route.provider)] = managedProviderSettings{hostedGrantID: "hosted"}
			if access.offers(identity, route.provider, route.model, route.capability) {
				t.Error("hosted grant enabled owner-only work")
			}
			service := mediaOperationService{store: &mediaOperationStore{higgs: access}}
			payload := mediaOperationCreatePayload{Provider: route.provider, Model: route.model, Capability: route.capability}
			if _, _, err := service.create(t.Context(), identity, "existing", payload); !errors.Is(err, errMediaOperationUnavailable) {
				t.Fatalf("hosted admission: %v", err)
			}
			if _, _, _, err := service.prepareNewMediaOperation(t.Context(), identity, payload, nil, nil, "", "", catalogOperationForMediaCapability(route.capability)); !errors.Is(err, errMediaOperationUnavailable) {
				t.Fatalf("hosted quote: %v", err)
			}
		}
	}
	for _, scope := range []HostedOfferingConfiguration{
		{Provider: ProviderNameDictator, Model: ModelNameDictatorHiggsTTS3, Operation: ModelOperationSpeechGeneration, MaximumAttempts: 1},
		{Provider: ProviderNameDictator, Model: ModelNameDictatorWhisperBase, Operation: ModelOperationVoiceExtraction, MaximumAttempts: 1},
		{Provider: ProviderNameDictator, Model: ModelNameDictatorPocketTTS, Operation: ModelOperationSpeechGeneration, MaximumAttempts: 1},
		{Provider: ProviderNameDictator, Model: ModelNameDictatorWhisperBase, Operation: ModelOperationAudioTranscription, MaximumAttempts: 1},
	} {
		runtime, err := newHostedRuntimeSettings(&HostedConfiguration{Offerings: []HostedOfferingConfiguration{scope}}, catalog)
		if err != nil {
			t.Fatal(err)
		}
		_, err = newHiggsEvaluation([]string{owner}, catalog, runtime)
		denied := scope.Model == ModelNameDictatorHiggsTTS3 || scope.Operation == ModelOperationVoiceExtraction
		if denied && (err == nil || !strings.Contains(err.Error(), "hosted.offerings")) || !denied && err != nil {
			t.Errorf("hosted scope %v: %v", scope, err)
		}
	}
}

func TestHiggsEvaluationRevokedWorkers(t *testing.T) {
	for _, scenario := range []struct {
		name, capability, upstream string
		dispatched                 bool
	}{
		{"queued_speech", llmproxycontract.MediaCapabilityAudioSpeechGenerate, ModelNameDictatorHiggsTTS3, false},
		{"dispatched_speech", llmproxycontract.MediaCapabilityAudioSpeechGenerate, ModelNameDictatorHiggsTTS3, true},
		{"queued_extraction", llmproxycontract.MediaCapabilityAudioVoiceExtract, ModelNameDictatorWhisperBase, false},
		{"dispatched_extraction", llmproxycontract.MediaCapabilityAudioVoiceExtract, ModelNameDictatorWhisperBase, true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			fixture := newMediaOperationInternalFixture(t)
			access, err := newHiggsEvaluation(nil, internalCanonicalProviderCatalog().ModelCatalog(), nil)
			if err != nil {
				t.Fatal(err)
			}
			fixture.service.store.higgs = access
			op := fixture.record(MediaOperationStateQueued, MediaProviderExecutionNotDispatched)
			op.Capability = scenario.capability
			op.CatalogOperation = catalogOperationForMediaCapability(op.Capability)
			op.Model = "retired-public-selector"
			op.ExecutionBinding = dictatorExecutionBinding(scenario.upstream)
			op.DeadlineAt = time.Now().Add(time.Hour)
			want := MediaOperationStateFailed
			if scenario.dispatched {
				op.PublicState = MediaOperationStateRunning
				op.ProviderExecutionState = MediaProviderExecutionDispatched
				op.ProviderHandle = "accepted-receipt"
				want = MediaOperationStateUncertain
			}
			if err := fixture.database.Save(&op).Error; err != nil {
				t.Fatal(err)
			}
			fixture.service.adapters[mediaOperationAdapterKey(op.Capability, op.Provider, op.Model)] = fixture.adapter
			fixture.adapter.executeHook = func(MediaOperationExecutionRequest) { t.Error("revoked operation reached provider") }
			fixture.adapter.recoverHook = fixture.adapter.executeHook
			if err := fixture.service.executeOperation("worker", op.OperationID); !errors.Is(err, errMediaOperationUnavailable) {
				t.Fatalf("authority denial: %v", err)
			}
			saved := mediaOperationRecord{OperationID: op.OperationID}
			if err := fixture.database.First(&saved).Error; err != nil {
				t.Fatal(err)
			}
			if saved.PublicState != want || saved.ProviderHandle != op.ProviderHandle || saved.PublicErrorCode != errMediaOperationUnavailable.Error() {
				t.Fatalf("state %s, handle %q, reason %q", saved.PublicState, saved.ProviderHandle, saved.PublicErrorCode)
			}
			if _, err := fixture.service.store.publicResponse(t.Context(), op.TenantID, op.OperationID); !errors.Is(err, errMediaOperationNotFound) {
				t.Fatalf("exposed revoked result: %v", err)
			}
			var count int64
			if err := fixture.database.Model(&mediaOperationUsageDeliveryRecord{}).Where(map[string]any{"operation_id": op.OperationID}).Count(&count).Error; err != nil || count != 1 {
				t.Fatalf("usage deliveries=%d error=%v", count, err)
			}
		})
	}
}

func TestHiggsEvaluationRetainedOutputsStayProtected(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	store, assets := fixture.service.store, fixture.service.assets
	access, err := newHiggsEvaluation(nil, internalCanonicalProviderCatalog().ModelCatalog(), nil)
	if err != nil {
		t.Fatal(err)
	}
	store.higgs, assets.higgs = access, access
	op := fixture.record(MediaOperationStateSucceeded, MediaProviderExecutionSucceeded)
	terminalAt := fixture.now.Add(-2 * time.Hour)
	op.TerminalAt = &terminalAt
	op.Capability = llmproxycontract.MediaCapabilityAudioSpeechGenerate
	op.ExecutionBinding = dictatorExecutionBinding(ModelNameDictatorHiggsTTS3)
	op.CatalogOperation = ModelOperationSpeechGeneration
	if err := fixture.database.Save(&op).Error; err != nil {
		t.Fatal(err)
	}
	upload := func() tenantAssetMetadata {
		material, err := assets.upload(fixture.tenant, "audio/wav", strings.NewReader("recording"))
		if err != nil {
			t.Fatal(err)
		}
		return material
	}
	input, output, partial := upload(), upload(), upload()
	for role, item := range map[string]tenantAssetMetadata{"input": input, "output": output} {
		ref := mediaOperationAssetReferenceRecord{OperationID: op.OperationID, TenantID: op.TenantID, Role: role, AssetID: item.AssetID, MIMEType: item.MIMEType, SizeBytes: item.SizeBytes, Active: true}
		if err := fixture.database.Create(&ref).Error; err != nil {
			t.Fatal(err)
		}
	}
	ref := mediaOperationPartialReferenceRecord{OperationID: op.OperationID, TenantID: op.TenantID, AssetID: partial.AssetID, MIMEType: partial.MIMEType, SizeBytes: partial.SizeBytes, ContentSHA256: partial.ContentSHA256}
	if err := fixture.database.Create(&ref).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.protectRetainedHiggsOutputs(assets); err != nil {
			t.Fatal(err)
		}
	}
	fixture.service.expireTerminalData()
	var count int64
	if err := fixture.database.Model(&mediaOperationRecord{}).Where(map[string]any{"operation_id": op.OperationID}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("retained operations %d: %v", count, err)
	}
	for _, asset := range []tenantAssetMetadata{output, partial} {
		if _, err := assets.metadata(fixture.tenant, asset.AssetID); !errors.Is(err, errAssetNotFound) {
			t.Errorf("metadata returned after retention: %v", err)
		}
		if _, err := assets.resolve(t.Context(), tenant{identifier: fixture.tenant.identifier}, asset.AssetID, asset.MIMEType); !errors.Is(err, errAssetNotFound) {
			t.Errorf("reused output after revocation: %v", err)
		}
	}
	if _, err := assets.metadata(fixture.tenant, input.AssetID); err != nil {
		t.Errorf("ordinary input hidden: %v", err)
	}
	allowed, err := newHiggsEvaluation([]string{op.TenantID}, internalCanonicalProviderCatalog().ModelCatalog(), nil)
	if err != nil {
		t.Fatal(err)
	}
	assets.higgs = allowed
	fixture.tenant.providerSettings[providerID(op.Provider)] = managedProviderSettings{connectionID: "connection-internal"}
	if _, err := assets.metadata(fixture.tenant, output.AssetID); err != nil {
		t.Errorf("authorized access: %v", err)
	}
	fixture.tenant.providerSettings[providerID(op.Provider)] = managedProviderSettings{hostedGrantID: "hosted"}
	if _, err := assets.metadata(fixture.tenant, output.AssetID); !errors.Is(err, errAssetNotFound) {
		t.Errorf("hosted assignment retrieved retained output: %v", err)
	}
	if err := assets.delete(fixture.tenant, output.AssetID); err != nil {
		t.Errorf("delete protected output: %v", err)
	}
}

type evaluationReferenceProvider struct{ internalMediaVoiceProvider }

func (evaluationReferenceProvider) SpeaksMediaVoice(string, string) bool { return true }

func TestHiggsEvaluationWithholdsPersistedPreviews(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	service := fixture.service
	access, err := newHiggsEvaluation(nil, internalCanonicalProviderCatalog().ModelCatalog(), nil)
	if err != nil {
		t.Fatal(err)
	}
	service.store.higgs = access
	service.voiceProviders = map[string]MediaVoiceProvider{ProviderNameDictator: evaluationReferenceProvider{}}
	record := mediaVoiceRecord{
		VoiceID: "voi_00000000000000000000000000000001", TenantID: fixture.tenant.identifier.string(), Provider: ProviderNameDictator,
		Mode: MediaVoiceModeExtracted, SampleRates: []byte(`[24000]`), ProviderVoiceReference: "private-reference",
		Metadata:    []byte(`{"labels":{},"high_quality_base_model_ids":[],"verified_languages":[{"language":"en"}]}`),
		PreviewURLs: []byte(`["https://example.invalid/default","https://example.invalid/en"]`),
	}
	if err := fixture.database.Create(&record).Error; err != nil {
		t.Fatal(err)
	}
	original, err := publicMediaVoice(record)
	if err != nil || original.Preview == nil || original.VerifiedLanguages[0].Preview == nil {
		t.Fatalf("fixture preview missing: %v", err)
	}
	voice, err := service.tenantMediaVoice(fixture.tenant, record)
	if err != nil || voice.Preview != nil || voice.VerifiedLanguages[0].Preview != nil || voice.CompatibleModels == nil || len(voice.CompatibleModels) != 0 {
		t.Fatalf("restricted voice: %+v error=%v", voice, err)
	}
	for _, index := range []string{"0", "1"} {
		response := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(response)
		ctx.Set(contextKeyTenant, fixture.tenant)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/model/v1/voices/"+record.VoiceID+"/previews/"+index, nil)
		ctx.Params = gin.Params{{Key: "voice_id", Value: record.VoiceID}, {Key: "preview", Value: index}}
		service.mediaVoicePreviewHandler()(ctx)
		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), llmproxycontract.ErrorCodeMediaVoiceNotFound) {
			t.Fatalf("preview %s: %d %s", index, response.Code, response.Body)
		}
	}
}

func TestHiggsEvaluationRechecksDispatchGrant(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	op := fixture.record(MediaOperationStateQueued, MediaProviderExecutionNotDispatched)
	op.ExecutionBinding = dictatorExecutionBinding(ModelNameDictatorHiggsTTS3)
	if err := fixture.database.Save(&op).Error; err != nil {
		t.Fatal(err)
	}
	claimed, generation, _, err := fixture.service.claim("worker", op.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	fixture.service.store.higgs, err = newHiggsEvaluation(nil, internalCanonicalProviderCatalog().ModelCatalog(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.markDispatched(op.OperationID, generation, claimed, true); !errors.Is(err, errMediaOperationUnavailable) {
		t.Fatalf("dispatch after revocation: %v", err)
	}
	saved := mediaOperationRecord{OperationID: op.OperationID}
	if err := fixture.database.First(&saved).Error; err != nil || saved.ProviderExecutionState != MediaProviderExecutionNotDispatched {
		t.Fatalf("unauthorized dispatch state %s: %v", saved.ProviderExecutionState, err)
	}
}

func TestHiggsEvaluationPreventsAudioRedistribution(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	access, err := newHiggsEvaluation([]string{fixture.tenant.identifier.string()}, internalCanonicalProviderCatalog().ModelCatalog(), nil)
	if err != nil {
		t.Fatal(err)
	}
	fixture.service.store.higgs, fixture.service.assets.higgs = access, access
	fixture.tenant.providerSettings[ProviderNameDictator] = managedProviderSettings{connectionID: "private"}
	origin := &higgsAssetOrigin{Provider: ProviderNameDictator, ConnectionID: "private"}
	audio, err := fixture.service.assets.publish(fixture.tenant, "audio/wav", strings.NewReader("speech"), origin)
	if err != nil {
		t.Fatal(err)
	}
	request := fixture.payloadWithAsset(audio.AssetID)
	fixture.adapter.validateResult = MediaOperationValidatedRequest{Input: request.Input, InputAssetIDs: []string{audio.AssetID}}
	if _, _, err := fixture.service.create(t.Context(), fixture.tenant, "video-from-speech", request); !errors.Is(err, errMediaOperationInvalid) {
		t.Errorf("admitted generated voice into a video: %v", err)
	}
	if _, err := newMessageMedia(t.Context(), chatMessageAttachmentPayload{Type: "audio", MIMEType: "audio/wav", AssetID: &audio.AssetID}, fixture.tenant, fixture.service.assets); !errors.Is(err, errAssetNotFound) {
		t.Errorf("attached owner speech to an unrelated provider: %v", err)
	}
}

func TestHiggsEvaluationRetainedDerivativeChain(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	store, assets := fixture.service.store, fixture.service.assets
	owner := fixture.tenant.identifier.string()
	fixture.tenant.providerSettings[ProviderNameDictator] = managedProviderSettings{connectionID: "private"}
	source, err := assets.publish(fixture.tenant, "audio/wav", strings.NewReader("speech"), &higgsAssetOrigin{Provider: ProviderNameDictator, ConnectionID: "private"})
	if err != nil {
		t.Fatal(err)
	}
	// The source operation is already gone. Its server-owned asset remains.
	var derived []tenantAssetMetadata
	previous := source
	for i := range 3 {
		op := fixture.record(MediaOperationStateSucceeded, MediaProviderExecutionSucceeded)
		if i == 0 {
			terminal := fixture.now.Add(-2 * time.Hour)
			op.TerminalAt = &terminal
			if err := fixture.database.Save(&op).Error; err != nil {
				t.Fatal(err)
			}
		}
		next, err := assets.upload(fixture.tenant, "video/mp4", strings.NewReader("generated"))
		if err != nil {
			t.Fatal(err)
		}
		for role, item := range map[string]tenantAssetMetadata{"input": previous, "output": next} {
			ref := mediaOperationAssetReferenceRecord{OperationID: op.OperationID, TenantID: owner, Role: role, AssetID: item.AssetID, MIMEType: item.MIMEType, SizeBytes: item.SizeBytes, Active: true}
			if err := fixture.database.Create(&ref).Error; err != nil {
				t.Fatal(err)
			}
		}
		preview, err := assets.upload(fixture.tenant, "video/mp4", strings.NewReader("preview"))
		if err != nil {
			t.Fatal(err)
		}
		partial := mediaOperationPartialReferenceRecord{OperationID: op.OperationID, TenantID: owner, AssetID: preview.AssetID, MIMEType: preview.MIMEType, SizeBytes: preview.SizeBytes, ContentSHA256: preview.ContentSHA256}
		if err := fixture.database.Create(&partial).Error; err != nil {
			t.Fatal(err)
		}
		derived = append(derived, next, preview)
		previous = next
	}
	pending := fixture.record(MediaOperationStateRunning, MediaProviderExecutionDispatched)
	pending.ProviderHandle = "retained-job"
	if err := fixture.database.Save(&pending).Error; err != nil {
		t.Fatal(err)
	}
	input := mediaOperationAssetReferenceRecord{OperationID: pending.OperationID, TenantID: owner, Role: "input", AssetID: previous.AssetID, MIMEType: previous.MIMEType, SizeBytes: previous.SizeBytes, Active: true}
	if err := fixture.database.Create(&input).Error; err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]string{{owner}, nil} {
		access, err := newHiggsEvaluation(ids, internalCanonicalProviderCatalog().ModelCatalog(), nil)
		if err != nil {
			t.Fatal(err)
		}
		store.higgs, assets.higgs = access, access
		if err := store.protectRetainedHiggsOutputs(assets); err != nil {
			t.Fatal(err)
		}
		for _, asset := range derived {
			if _, err := assets.metadata(fixture.tenant, asset.AssetID); !errors.Is(err, errAssetNotFound) {
				t.Errorf("derived asset available: %v", err)
			}
		}
		if _, err := store.publicResponse(t.Context(), owner, pending.OperationID); !errors.Is(err, errMediaOperationNotFound) {
			t.Errorf("derived result available: %v", err)
		}
		fixture.service.expireTerminalData()
	}
	fixture.adapter.recoverHook = func(MediaOperationExecutionRequest) { t.Error("recovered restricted derivative") }
	if err := fixture.service.executeOperation("worker", pending.OperationID); !errors.Is(err, errMediaOperationUnavailable) {
		t.Errorf("recovery: %v", err)
	}
	saved := mediaOperationRecord{OperationID: pending.OperationID}
	if err := fixture.database.First(&saved).Error; err != nil || saved.PublicState != MediaOperationStateUncertain || saved.ProviderHandle != pending.ProviderHandle {
		t.Fatalf("receipt lost: %v", err)
	}
}

func TestHiggsEvaluationAnalysisAfterSourceExpiry(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	store, assets := fixture.service.store, fixture.service.assets
	op := fixture.record(MediaOperationStateSucceeded, MediaProviderExecutionSucceeded)
	op.Provider, op.Model = ProviderNameDictator, ModelNameDictatorWhisperBase
	op.Capability, op.CatalogOperation = llmproxycontract.MediaCapabilityAudioAlign, ModelOperationAudioAlignment
	op.ExecutionBinding = dictatorExecutionBinding(op.Model)
	op.HiggsAnalysis = true
	if err := fixture.database.Save(&op).Error; err != nil {
		t.Fatal(err)
	}
	// The source and its generating operation have already expired. Only the
	// analysis receipt and its output reference are still available.
	output, err := assets.upload(fixture.tenant, "application/x-subrip", strings.NewReader("subtitles"))
	if err != nil {
		t.Fatal(err)
	}
	ref := mediaOperationAssetReferenceRecord{OperationID: op.OperationID, TenantID: op.TenantID, Role: "output", AssetID: output.AssetID, MIMEType: output.MIMEType, SizeBytes: output.SizeBytes}
	if err := fixture.database.Create(&ref).Error; err != nil {
		t.Fatal(err)
	}
	fixture.tenant.providerSettings[ProviderNameDictator] = managedProviderSettings{connectionID: "connection-internal"}
	for _, ids := range [][]string{nil, {op.TenantID}} {
		access, err := newHiggsEvaluation(ids, internalCanonicalProviderCatalog().ModelCatalog(), nil)
		if err != nil {
			t.Fatal(err)
		}
		store.higgs, assets.higgs = access, access
		if err := store.protectRetainedHiggsOutputs(assets); err != nil {
			t.Fatal(err)
		}
		want := higgsAssetOrigin{Provider: ProviderNameDictator, ConnectionID: "connection-internal"}
		if got := store.higgs.retained[op.OperationID]; got != want {
			t.Fatalf("protected receipt after expiry: got %+v, want %+v", got, want)
		}
		_, err = assets.metadata(fixture.tenant, output.AssetID)
		if (len(ids) == 0 && !errors.Is(err, errAssetNotFound)) || (len(ids) > 0 && err != nil) {
			t.Fatalf("owner access after source expiry with %d grants: %v", len(ids), err)
		}
	}
}

func TestHiggsEvaluationInputAuthority(t *testing.T) {
	access, err := newHiggsEvaluation([]string{"owner"}, internalCanonicalProviderCatalog().ModelCatalog(), nil)
	if err != nil {
		t.Fatal(err)
	}
	origin := &higgsAssetOrigin{Provider: ProviderNameDictator, ConnectionID: "private"}
	record := mediaOperationRecord{Provider: ProviderNameDictator, TenantID: "owner", CredentialReference: "private:v3", ExecutionBinding: dictatorExecutionBinding(ModelNameDictatorWhisperBase)}
	for _, capability := range []string{
		llmproxycontract.MediaCapabilityAvatarVideoGenerate, llmproxycontract.MediaCapabilityVideoLipSync,
		llmproxycontract.MediaCapabilityVideoTranslate, llmproxycontract.MediaCapabilityVideoGenerate,
		llmproxycontract.MediaCapabilityAudioSpeechConvert, llmproxycontract.MediaCapabilityAudioVoiceExtract,
		llmproxycontract.MediaCapabilityAudioTranscribe, llmproxycontract.MediaCapabilityAudioAlign,
	} {
		record.Capability = capability
		permitted := capability == llmproxycontract.MediaCapabilityAudioTranscribe || capability == llmproxycontract.MediaCapabilityAudioAlign
		if access.acceptsInput(record, origin, false) != permitted || access.acceptsInput(record, origin, true) || !access.acceptsInput(record, nil, true) {
			t.Errorf("source scope for %s", capability)
		}
	}
	changed := record
	changed.CredentialReference = "different:v3"
	if access.acceptsInput(changed, origin, false) {
		t.Error("different connection accepted private audio")
	}
	changed = record
	changed.TenantID = "other"
	if access.acceptsInput(changed, origin, false) {
		t.Error("unlisted tenant accepted private audio")
	}
	changed = record
	changed.Provider = "other"
	if access.acceptsInput(changed, origin, false) {
		t.Error("different provider accepted private audio")
	}
}

func TestHiggsEvaluationTenantProfileDefaultOutsideGrant(t *testing.T) {
	catalog := internalCanonicalProviderCatalog().ModelCatalog()
	if _, err := newHiggsEvaluation([]string{"owner", "owner"}, catalog, nil); err == nil {
		t.Fatal("accepted repeated tenant grant")
	}
	access, err := newHiggsEvaluation(nil, catalog, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, pocket := range []bool{true, false} {
		models := []string{ModelNameDictatorHiggsTTS3}
		if pocket {
			models = append(models, ModelNameDictatorPocketTTS)
		}
		profile := managementTenantProfileResponse{Providers: []managementProviderResponse{{
			ID: ProviderNameDictator, SpeechModels: models, SpeechDefaultModel: ModelNameDictatorHiggsTTS3, SupportsSpeech: true,
			Capabilities: []string{ModelOperationSpeechGeneration, ModelOperationVoiceExtraction, ModelOperationAudioTranscription},
		}}}
		access.scopeProfile(managedTenantSnapshot{tenantID: "unlisted"}, &profile)
		result := profile.Providers[0]
		if result.SupportsSpeech != pocket || result.SpeechDefaultModel != "" || slices.Contains(result.Capabilities, ModelOperationSpeechGeneration) != pocket || slices.Contains(result.Capabilities, ModelOperationVoiceExtraction) || !slices.Contains(result.Capabilities, ModelOperationAudioTranscription) {
			t.Errorf("inconsistent scoped profile %+v", result)
		}
	}
}

func TestHiggsEvaluationRetainedReferenceIntegrity(t *testing.T) {
	for _, test := range []struct {
		role, problem string
		reject        bool
	}{
		{"input", "wrong-owner", true}, {"input", "foreign", true}, {"input", "expired", false},
		{"output", "wrong-owner", true}, {"output", "foreign", true}, {"output", "expired", false},
		{"partial", "foreign", true}, {"output", "conflict", true},
	} {
		t.Run(test.role+"-"+test.problem, func(t *testing.T) {
			fixture := newMediaOperationInternalFixture(t)
			store, assets := fixture.service.store, fixture.service.assets
			op := fixture.record(MediaOperationStateSucceeded, MediaProviderExecutionSucceeded)
			op.ExecutionBinding = dictatorExecutionBinding(ModelNameDictatorHiggsTTS3)
			if err := fixture.database.Save(&op).Error; err != nil {
				t.Fatal(err)
			}
			identity, owner := fixture.tenant, op.TenantID
			var origin *higgsAssetOrigin
			switch test.problem {
			case "foreign":
				identity.identifier = "foreign"
			case "wrong-owner":
				owner = "foreign"
			case "conflict":
				origin = &higgsAssetOrigin{Provider: op.Provider, ConnectionID: "different"}
			}
			item, err := assets.publish(identity, "audio/wav", strings.NewReader("audio"), origin)
			if err != nil {
				t.Fatal(err)
			}
			if test.problem == "expired" {
				item.AssetID = newAssetIdentifier()
			}
			if test.role == "partial" {
				ref := mediaOperationPartialReferenceRecord{OperationID: op.OperationID, TenantID: owner, AssetID: item.AssetID, MIMEType: item.MIMEType, SizeBytes: item.SizeBytes, ContentSHA256: item.ContentSHA256}
				if err := fixture.database.Create(&ref).Error; err != nil {
					t.Fatal(err)
				}
			} else {
				ref := mediaOperationAssetReferenceRecord{OperationID: op.OperationID, TenantID: owner, Role: test.role, AssetID: item.AssetID, MIMEType: item.MIMEType, SizeBytes: item.SizeBytes}
				if err := fixture.database.Create(&ref).Error; err != nil {
					t.Fatal(err)
				}
			}
			err = store.protectRetainedHiggsOutputs(assets)
			if test.reject && !errors.Is(err, errAssetStore) || !test.reject && err != nil {
				t.Fatalf("retained reference validation: %v", err)
			}
		})
	}
}

func TestHiggsEvaluationRetainedSourceFailures(t *testing.T) {
	for _, test := range []struct {
		name  string
		table any
	}{
		{"inputs", &mediaOperationAssetReferenceRecord{}}, {"previews", &mediaOperationPartialReferenceRecord{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newMediaOperationInternalFixture(t)
			op := fixture.record(MediaOperationStateSucceeded, MediaProviderExecutionSucceeded)
			if err := fixture.database.Migrator().DropTable(test.table); err != nil {
				t.Fatal(err)
			}
			change := map[string]protectedMediaOutput{op.OperationID: {tenantID: op.TenantID, origin: higgsAssetOrigin{Provider: op.Provider, ConnectionID: "private"}}}
			if err := fixture.service.assets.stampRetainedOutputs(fixture.database, change); err == nil {
				t.Fatal("ignored unavailable output records")
			}
			if test.name == "inputs" {
				if err := fixture.service.store.protectRetainedHiggsOutputs(fixture.service.assets); err == nil {
					t.Fatal("ignored unavailable input records")
				}
			}
		})
	}
}

func TestHiggsEvaluationRetainedParentAcrossBatches(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	store, assets := fixture.service.store, fixture.service.assets
	template := fixture.record(MediaOperationStateSucceeded, MediaProviderExecutionSucceeded)
	// The child sorts before the protected parent and has its own source marker.
	parent := template
	parent.OperationID = "mop_ffffffffffffffffffffffffffffffff"
	parent.IdempotencyKeyDigest = mediaSHA256Hex([]byte(parent.OperationID))
	parent.ExecutionBinding = dictatorExecutionBinding(ModelNameDictatorHiggsTTS3)
	child := template
	child.OperationID = "mop_00000000000000000000000000000000"
	child.IdempotencyKeyDigest = mediaSHA256Hex([]byte(child.OperationID))
	child.ParentOperationID = parent.OperationID
	child.ExecutionBinding = parent.ExecutionBinding
	records := []mediaOperationRecord{child, parent}
	for range 128 {
		record := template
		record.OperationID = newMediaOperationIdentifier()
		record.IdempotencyKeyDigest = mediaSHA256Hex([]byte(record.OperationID))
		records = append(records, record)
	}
	if err := fixture.database.CreateInBatches(&records, 32).Error; err != nil {
		t.Fatal(err)
	}
	output, err := assets.publish(fixture.tenant, "video/mp4", strings.NewReader("preview"), store.higgs.assetOrigin(child))
	if err != nil {
		t.Fatal(err)
	}
	ref := mediaOperationAssetReferenceRecord{OperationID: child.OperationID, TenantID: child.TenantID, Role: "output", AssetID: output.AssetID, MIMEType: output.MIMEType, SizeBytes: output.SizeBytes}
	if err := fixture.database.Create(&ref).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.protectRetainedHiggsOutputs(assets); err != nil {
		t.Fatal(err)
	}
	saved, err := assets.readMetadata(output.AssetID)
	if err != nil || saved.HiggsOrigin == nil || !saved.HiggsOrigin.Withheld || !store.higgs.retained[child.OperationID].Withheld {
		t.Fatalf("lost inherited restriction: %+v error=%v", saved.HiggsOrigin, err)
	}
}

func TestHiggsEvaluationRetainedBindingPrecedesReplay(t *testing.T) {
	for _, concurrent := range []bool{false, true} {
		fixture := newMediaOperationInternalFixture(t)
		insert := func() {
			op := fixture.record(MediaOperationStateQueued, MediaProviderExecutionNotDispatched)
			op.IdempotencyKeyDigest = mediaSHA256Hex([]byte("old-key"))
			op.ExecutionBinding = dictatorExecutionBinding(ModelNameDictatorHiggsTTS3)
			if err := fixture.database.Save(&op).Error; err != nil {
				t.Fatal(err)
			}
		}
		if concurrent {
			fixture.adapter.validateHook = insert
		} else {
			insert()
		}
		if _, created, err := fixture.service.create(t.Context(), fixture.tenant, "old-key", fixture.payload()); created || !errors.Is(err, errMediaOperationUnavailable) {
			t.Errorf("replayed revoked native binding: concurrent=%t err=%v", concurrent, err)
		}
	}
}

func TestHiggsEvaluationAssignmentLookup(t *testing.T) {
	for _, scenario := range []struct {
		name           string
		change         func(*gorm.DB) error
		read, replay   error
		readStatusCode int
	}{
		{"storage failure", func(database *gorm.DB) error {
			return database.Callback().Query().Before("gorm:query").Register("reject_assignment_read", func(transaction *gorm.DB) {
				if transaction.Statement.Table == "managed_tenant_connection_records" {
					transaction.AddError(errInternalTestDatabase)
				}
			})
		}, errMediaOperationStore, errMediaOperationStore, http.StatusInternalServerError},
		{"no assignment", func(database *gorm.DB) error {
			return database.Where(map[string]any{"provider_id": ProviderNameXAI}).Delete(&managedTenantConnectionRecord{}).Error
		}, errMediaOperationNotFound, errMediaOperationUnavailable, http.StatusNotFound},
		{"other connection", func(database *gorm.DB) error {
			return database.Model(&mediaOperationRecord{}).Where(map[string]any{"provider": ProviderNameXAI}).Update("credential_reference", "connection-other:v1").Error
		}, errMediaOperationNotFound, errMediaOperationUnavailable, http.StatusNotFound},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			fixture := newMediaOperationInternalFixture(t)
			fixture.service.store.higgs.permits = func(_ string, hosted bool) bool { return !hosted }
			accepted, _, err := fixture.service.create(t.Context(), fixture.tenant, "owner-key", fixture.payload())
			if err != nil {
				t.Fatal(err)
			}
			if err := fixture.database.Model(&accepted).Update("higgs_analysis", true).Error; err != nil {
				t.Fatal(err)
			}
			if _, err := fixture.service.store.publicResponse(t.Context(), accepted.TenantID, accepted.OperationID); err != nil {
				t.Fatalf("owner read: %v", err)
			}
			if err := scenario.change(fixture.database); err != nil {
				t.Fatal(err)
			}
			_, readError := fixture.service.store.publicResponse(t.Context(), accepted.TenantID, accepted.OperationID)
			if !errors.Is(readError, scenario.read) {
				t.Errorf("read error=%v, want %v", readError, scenario.read)
			}
			response := httptest.NewRecorder()
			ginContext, _ := gin.CreateTestContext(response)
			writeMediaOperationError(ginContext, readError)
			if response.Code != scenario.readStatusCode {
				t.Errorf("read status=%d, want %d", response.Code, scenario.readStatusCode)
			}
			if _, created, err := fixture.service.create(t.Context(), fixture.tenant, "owner-key", fixture.payload()); created || !errors.Is(err, scenario.replay) {
				t.Errorf("replay created=%t error=%v, want %v", created, err, scenario.replay)
			}
		})
	}
}

func TestHiggsEvaluationStartupRefusesUntrustedOrigin(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	op := fixture.record(MediaOperationStateSucceeded, MediaProviderExecutionSucceeded)
	op.ExecutionBinding = dictatorExecutionBinding(ModelNameDictatorHiggsTTS3)
	if err := fixture.database.Save(&op).Error; err != nil {
		t.Fatal(err)
	}
	ref := mediaOperationAssetReferenceRecord{TenantID: "foreign", OperationID: op.OperationID, Role: "output", AssetID: newAssetIdentifier(), MIMEType: "audio/wav", SizeBytes: 10}
	if err := fixture.database.Create(&ref).Error; err != nil {
		t.Fatal(err)
	}
	managed := &managedTenantStore{database: &gormManagedTenantDatabase{database: fixture.database}}
	if _, err := newMediaOperationService(Configuration{}, managed, fixture.service.assets, fixture.service.providers, http.DefaultClient, fixture.service.logger); !errors.Is(err, errMediaOperationStore) || !errors.Is(err, errAssetStore) {
		t.Fatalf("opened corrupt asset provenance: %v", err)
	}
}

func TestHiggsEvaluationBlocksRetainedParentAdmission(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	service := fixture.service
	var err error
	service.catalog, err = NewCatalogService(internalCanonicalProviderCatalog().ModelCatalog())
	if err != nil {
		t.Fatal(err)
	}
	request := fixture.payload()
	request.Capability, request.Provider, request.Model = llmproxycontract.MediaCapabilityImageGenerate, ProviderNameOpenAI, "gpt-image-2"
	parent := newMediaOperationIdentifier()
	service.store.higgs.retained = map[string]higgsAssetOrigin{parent: {Withheld: true}}
	fixture.adapter.validateResult.ParentOperationID = parent
	invoked := false
	fixture.adapter.validateHook = func() { invoked = true }
	service.adapters[mediaOperationAdapterKey(request.Capability, request.Provider, request.Model)] = &deploymentMediaOperationAdapter{mediaOperationInternalAdapter: fixture.adapter, credentialReference: "test-credential"}
	if _, created, err := service.create(t.Context(), fixture.tenant, "previous", request); !invoked || created || !errors.Is(err, errMediaOperationInvalid) {
		t.Fatalf("protected parent admission invoked=%t created=%t err=%v", invoked, created, err)
	}
}

func TestHiggsEvaluationAttachmentCloseFailure(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	owner := fixture.tenant.identifier.string()
	access, err := newHiggsEvaluation([]string{owner}, internalCanonicalProviderCatalog().ModelCatalog(), nil)
	if err != nil {
		t.Fatal(err)
	}
	fixture.service.assets.higgs = access
	fixture.tenant.providerSettings[ProviderNameDictator] = managedProviderSettings{connectionID: "private"}
	audio, err := fixture.service.assets.publish(fixture.tenant, "audio/wav", strings.NewReader("speech"), &higgsAssetOrigin{Provider: ProviderNameDictator, ConnectionID: "private"})
	if err != nil {
		t.Fatal(err)
	}
	originalSeek := assetSeek
	t.Cleanup(func() { assetSeek = originalSeek })
	assetSeek = func(file *os.File, offset int64, whence int) (int64, error) {
		if _, err := originalSeek(file, offset, whence); err != nil {
			return 0, err
		}
		return 0, file.Close()
	}
	if _, err := newMessageMedia(t.Context(), chatMessageAttachmentPayload{Type: "audio", MIMEType: "audio/wav", AssetID: &audio.AssetID}, fixture.tenant, fixture.service.assets); !errors.Is(err, errAssetStore) {
		t.Errorf("closed attachment file: %v", err)
	}
}
