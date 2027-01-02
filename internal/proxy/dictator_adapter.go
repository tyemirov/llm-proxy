package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	dictatorProtocolStateQueued    = "queued"
	dictatorProtocolStateRunning   = "running"
	dictatorProtocolStateSucceeded = "succeeded"
	dictatorProtocolStateFailed    = "failed"
	dictatorProtocolStateCancelled = "cancelled"
	dictatorProviderHandleVersion  = 1
)

type dictatorProtocol interface {
	Submit(context.Context, dictatorProtocolRequest) (dictatorProtocolObservation, error)
	Observe(context.Context, string, dictatorProviderHandle) (dictatorProtocolObservation, error)
	Cancel(context.Context, string, dictatorProviderHandle) (bool, error)
	DiscoverVoices(context.Context) ([]MediaVoiceProviderRecord, error)
}

type dictatorProtocolRequest struct {
	Capability    string
	DispatchToken string
	Input         json.RawMessage
	Controls      json.RawMessage
	Assets        []dictatorProtocolAsset
	Voice         *mediaVoiceRecord
}

type dictatorProtocolAsset struct {
	AssetID  string
	MIMEType string
	Data     []byte
}

type dictatorProviderHandle struct {
	Version           int                        `json:"version"`
	Binding           string                     `json:"binding,omitempty"`
	Extraction        *dictatorExtractionContext `json:"extraction,omitempty"`
	JobID             string                     `json:"job_id"`
	SourceArtifactIDs []string                   `json:"source_artifact_ids,omitempty"`
	ResultArtifactIDs []string                   `json:"result_artifact_ids,omitempty"`
}

type dictatorProtocolObservation struct {
	SpeechError string
	State       string
	Handle      dictatorProviderHandle
	Outputs     []MediaOperationOutput
	Voice       *MediaVoiceProviderRecord
}

type dictatorMediaOperationAdapter struct {
	provider       string
	model          string
	upstreamModel  string
	voiceAuthority string
	protocol       dictatorProtocol
	assets         *tenantAssetStore
	store          *mediaOperationStore
	pollInterval   time.Duration
}

type dictatorCanonicalInput struct {
	AudioAssetID string `json:"audio_asset_id,omitempty"`
	Transcript   string `json:"transcript,omitempty"`
	Text         string `json:"text,omitempty"`
	VoiceID      string `json:"voice_id,omitempty"`
	DisplayName  string `json:"display_name,omitempty"`
	Language     string `json:"language,omitempty"`
}

const (
	dictatorExtractionDurationSeconds = 20
	// Dictator completes the last word and adds a short margin, so the sample can
	// be longer than the requested duration.
	dictatorExtractionMaximumSeconds = 28
	// Higgs TTS 3 rejects a longer reference recording.
	dictatorReferenceMaximumSeconds = llmproxycontract.HiggsReferenceSeconds
)

type dictatorCanonicalControls struct {
	DurationSeconds     *float64 `json:"duration_seconds,omitempty"`
	Language            string   `json:"language,omitempty"`
	DetectLanguage      bool     `json:"detect_language,omitempty"`
	RemovePunctuation   bool     `json:"remove_punctuation,omitempty"`
	Granularity         string   `json:"granularity,omitempty"`
	GroupSize           int      `json:"group_size,omitempty"`
	ModelSize           string   `json:"model_size,omitempty"`
	UtteranceGapSeconds *float64 `json:"utterance_gap_seconds,omitempty"`
	TextFormat          string   `json:"text_format,omitempty"`
	SampleRateHz        int      `json:"sample_rate_hz,omitempty"`
	MaxDurationSeconds  float64  `json:"max_duration_seconds,omitempty"`
	IncludeTimeline     bool     `json:"include_timeline,omitempty"`
}

func (adapter *dictatorMediaOperationAdapter) DiscoverMediaVoices(requestContext context.Context, _ string, _ MediaVoiceQuery) (MediaVoiceDiscovery, error) {
	voices, err := adapter.protocol.DiscoverVoices(requestContext)
	switch status.Code(err) {
	case codes.Unauthenticated, codes.PermissionDenied:
		return MediaVoiceDiscovery{}, errors.New(llmproxycontract.ErrorCodeMediaVoiceProviderRefused)
	}
	return MediaVoiceDiscovery{Authority: adapter.voiceAuthority, Voices: voices}, err
}

// A public selector can be remapped independently of the native engine.
func dictatorExecutionBinding(upstreamModel string) string {
	return CatalogProtocolDictatorSpeechV1 + ":" + upstreamModel
}

func (adapter *dictatorMediaOperationAdapter) Validate(_ context.Context, request MediaOperationAdapterRequest) (MediaOperationValidatedRequest, error) {
	if request.Provider != adapter.provider || request.Model != adapter.model {
		return MediaOperationValidatedRequest{}, errMediaOperationInvalid
	}
	input, controls, validationError := validateDictatorOperation(adapter.upstreamModel, request.Capability, request.Input, request.Controls)
	if validationError != nil {
		return MediaOperationValidatedRequest{}, validationError
	}
	if controls.TextFormat == llmproxycontract.DictatorTextHiggsControlTokens && !exactHiggsRoute(adapter.provider, adapter.model) {
		return MediaOperationValidatedRequest{}, higgsFormatUnsupported
	}
	canonicalInput, _ := json.Marshal(input)
	canonicalControls, _ := json.Marshal(controls)
	inputAssets := []string{}
	if input.AudioAssetID != "" {
		if !adapter.assets.allowsOperationAudio(request.TenantID, input.AudioAssetID, adapter.assets.maxAssetBytes) {
			return MediaOperationValidatedRequest{}, errMediaOperationInvalid
		}
		inputAssets = append(inputAssets, input.AudioAssetID)
	}
	return MediaOperationValidatedRequest{
		InputAssetIDs: inputAssets, Input: canonicalInput, Controls: canonicalControls,
		ExecutionBinding: dictatorExecutionBinding(adapter.upstreamModel),
	}, nil
}

func (adapter *dictatorMediaOperationAdapter) Execute(requestContext context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
	protocolRequest, requestError := adapter.protocolRequest(requestContext, request)
	if requestError != nil {
		return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: errMediaOperationUnavailable.Error()}
	}
	observation, submitError := adapter.protocol.Submit(requestContext, protocolRequest)
	if submitError != nil {
		var refusal dictatorSpeechError
		if errors.As(submitError, &refusal) {
			return MediaOperationExecutionResult{State: MediaOperationStateFailed, ErrorCode: refusal.Error()}
		}
		return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ErrorCode: "provider_outcome_unknown"}
	}
	handle, handleError := canonicalDictatorProviderHandle(observation.Handle)
	if handleError != nil {
		return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ErrorCode: "provider_outcome_unknown"}
	}
	handleJSON, _ := json.Marshal(handle)
	if request.PersistProviderReceipt == nil || request.PersistProviderReceipt(MediaOperationProviderReceipt{Handle: string(handleJSON), RequestID: handle.JobID}) != nil {
		return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ProviderHandle: string(handleJSON), ErrorCode: "provider_outcome_unknown"}
	}
	return adapter.awaitObservation(requestContext, request.Capability, observation)
}

func (adapter *dictatorMediaOperationAdapter) Recover(requestContext context.Context, request MediaOperationExecutionRequest) MediaOperationExecutionResult {
	handle, handleError := decodeDictatorProviderHandle(request.ProviderHandle)
	if handleError != nil {
		return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ErrorCode: "provider_outcome_unknown"}
	}
	observation, observeError := adapter.protocol.Observe(requestContext, request.Capability, handle)
	if observeError != nil {
		return dictatorObservationFailure(request.ProviderHandle, observeError)
	}
	return adapter.awaitObservation(requestContext, request.Capability, observation)
}

func (adapter *dictatorMediaOperationAdapter) Cancel(requestContext context.Context, request MediaOperationExecutionRequest) MediaOperationCancellationResult {
	handle, handleError := decodeDictatorProviderHandle(request.ProviderHandle)
	if handleError != nil {
		return MediaOperationCancellationResult{State: MediaCancellationUnsupported}
	}
	confirmed, cancelError := adapter.protocol.Cancel(requestContext, request.Capability, handle)
	if cancelError != nil || !confirmed {
		return MediaOperationCancellationResult{State: MediaCancellationUnsupported}
	}
	return MediaOperationCancellationResult{State: MediaCancellationConfirmed}
}

func (adapter *dictatorMediaOperationAdapter) awaitObservation(requestContext context.Context, capability string, observation dictatorProtocolObservation) MediaOperationExecutionResult {
	for {
		result, terminal := dictatorExecutionResult(observation)
		if terminal {
			return result
		}
		if observation.State != dictatorProtocolStateQueued && observation.State != dictatorProtocolStateRunning {
			return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ErrorCode: "provider_outcome_unknown"}
		}
		timer := time.NewTimer(adapter.pollInterval)
		select {
		case <-requestContext.Done():
			timer.Stop()
			return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ProviderHandle: encodedDictatorProviderHandle(observation.Handle), ErrorCode: "operation_deadline_exceeded"}
		case <-timer.C:
		}
		next, observeError := adapter.protocol.Observe(requestContext, capability, observation.Handle)
		if observeError != nil {
			return dictatorObservationFailure(encodedDictatorProviderHandle(observation.Handle), observeError)
		}
		observation = next
	}
}

func dictatorObservationFailure(handle string, err error) MediaOperationExecutionResult {
	code := "provider_outcome_unknown"
	if errors.Is(err, errUsageJournalUnavailable) {
		code = llmproxycontract.ErrorCodeUsageJournalUnavailable
	}
	return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ProviderHandle: handle, ErrorCode: code}
}

func dictatorExecutionResult(observation dictatorProtocolObservation) (MediaOperationExecutionResult, bool) {
	handle, handleError := canonicalDictatorProviderHandle(observation.Handle)
	if handleError != nil {
		return MediaOperationExecutionResult{State: MediaOperationStateUncertain, ErrorCode: "provider_outcome_unknown"}, true
	}
	encodedHandle := encodedDictatorProviderHandle(handle)
	switch observation.State {
	case dictatorProtocolStateSucceeded:
		return MediaOperationExecutionResult{State: MediaOperationStateSucceeded, ProviderHandle: encodedHandle, Outputs: observation.Outputs, Voice: observation.Voice}, true
	case dictatorProtocolStateFailed:
		code := llmproxycontract.DictatorSpeechCode(observation.SpeechError)
		if code == "" {
			code = llmproxycontract.ErrorCodeProviderError
		}
		return MediaOperationExecutionResult{State: MediaOperationStateFailed, ProviderHandle: encodedHandle, ErrorCode: code}, true
	case dictatorProtocolStateCancelled:
		return MediaOperationExecutionResult{State: MediaOperationStateCancelled, ProviderHandle: encodedHandle}, true
	default:
		return MediaOperationExecutionResult{}, false
	}
}

func (adapter *dictatorMediaOperationAdapter) protocolRequest(requestContext context.Context, request MediaOperationExecutionRequest) (dictatorProtocolRequest, error) {
	var input dictatorCanonicalInput
	if decodeError := decodeExactDictatorJSON(request.Input, &input); decodeError != nil {
		return dictatorProtocolRequest{}, decodeError
	}
	protocolRequest := dictatorProtocolRequest{Capability: request.Capability, DispatchToken: request.DispatchToken, Input: append(json.RawMessage(nil), request.Input...), Controls: append(json.RawMessage(nil), request.Controls...)}
	requestTenant := tenant{identifier: tenantID(request.TenantID)}
	if input.AudioAssetID != "" {
		metadata, metadataError := adapter.assets.metadata(requestTenant, input.AudioAssetID)
		if metadataError != nil {
			return dictatorProtocolRequest{}, metadataError
		}
		reader, resolveError := adapter.assets.resolve(requestContext, requestTenant, input.AudioAssetID, metadata.MIMEType)
		if resolveError != nil {
			return dictatorProtocolRequest{}, resolveError
		}
		data, readError := io.ReadAll(reader.file)
		closeError := reader.Close()
		if readError != nil || closeError != nil {
			return dictatorProtocolRequest{}, errAssetStore
		}
		protocolRequest.Assets = append(protocolRequest.Assets, dictatorProtocolAsset{AssetID: input.AudioAssetID, MIMEType: metadata.MIMEType, Data: data})
	}
	if input.VoiceID != "" {
		voice, voiceError := adapter.store.providerMediaVoice(requestContext, request.TenantID, input.VoiceID)
		if voiceError != nil || voice.Provider != adapter.provider || voice.Authority != adapter.voiceAuthority {
			return dictatorProtocolRequest{}, errors.New(llmproxycontract.ErrorCodeMediaVoiceNotFound)
		}
		protocolRequest.Voice = &voice
	}
	return protocolRequest, nil
}

func dictatorWhisperSizeForModel(model string) (string, bool) {
	size, found := strings.CutPrefix(model, "whisper-")
	if !found || size == "" {
		return "", false
	}
	switch size {
	case "tiny", "base", "small", "medium", "large-v3":
		return size, true
	default:
		return "", false
	}
}

// Dictator uses a native Whisper size or a synthesis engine enum. Only the
// upstream binding identifies the engine. Public selectors remain opaque.
func dictatorSupportsOperation(upstreamModel, operation string) bool {
	switch operation {
	case ModelOperationAudioTranscription, ModelOperationAudioDiarization, ModelOperationAudioAlignment, ModelOperationSubtitleCreation, ModelOperationVoiceExtraction:
		_, supported := dictatorWhisperSizeForModel(upstreamModel)
		return supported
	case ModelOperationSpeechGeneration:
		_, supported := dictatorSynthesisEngineForModel(upstreamModel)
		return supported
	default:
		return false
	}
}

func validateDictatorOffering(offering ProviderOffering, field string) error {
	for _, operation := range offering.Operations {
		if !dictatorSupportsOperation(offering.ProviderModel, operation) {
			return fmt.Errorf("%w: field=%s.provider_model model=%s operation=%s reason=unsupported_dictator_engine", ErrInvalidModelCatalog, field, offering.Model, operation)
		}
	}
	speech := slices.Contains(offering.Operations, ModelOperationSpeechGeneration)
	formats := []string{llmproxycontract.DictatorTextPlain}
	if exactHiggsRoute(offering.Provider, offering.Model) && offering.ProviderModel == ModelNameDictatorHiggsTTS3 {
		formats = append(formats, llmproxycontract.DictatorTextHiggsControlTokens)
	}
	// Other controls have their own catalog validation. Reserve this format
	// for the speech text_format control, regardless of its position.
	foundFormat := false
	for _, control := range offering.Controls {
		if control.ID != "text_format" {
			if slices.Contains(control.Values, llmproxycontract.DictatorTextHiggsControlTokens) {
				return fmt.Errorf("%w: field=%s.controls reason=unsupported_dictator_controls", ErrInvalidModelCatalog, field)
			}
			continue
		}
		if foundFormat || control.Kind != CatalogControlEnum || control.AccountDependent || !slices.Equal(control.Values, formats) {
			return fmt.Errorf("%w: field=%s.controls reason=dictator_text_format", ErrInvalidModelCatalog, field)
		}
		foundFormat = true
	}
	if foundFormat != speech {
		return fmt.Errorf("%w: field=%s.controls reason=dictator_text_format", ErrInvalidModelCatalog, field)
	}
	if offering.ProviderModel == ModelNameDictatorHiggsTTS3 {
		required := map[string]struct {
			unit  string
			value int
		}{
			"control_span_characters":          {"characters", llmproxycontract.HiggsChunkCharacters},
			"control_span_characters_ja_ko_zh": {"characters", llmproxycontract.HiggsDenseChunkCharacters},
			"reference_seconds":                {"seconds", dictatorReferenceMaximumSeconds},
		}
		for _, limit := range offering.Limits {
			if bound, found := required[limit.ID]; found && !limit.AccountDependent && limit.Value != nil && *limit.Value == bound.value && limit.Unit == bound.unit {
				delete(required, limit.ID)
			}
		}
		if len(required) > 0 {
			return fmt.Errorf("%w: field=%s.limits reason=dictator_higgs_limits", ErrInvalidModelCatalog, field)
		}
	}
	return nil
}

func exactHiggsRoute(provider, model string) bool {
	return provider == ProviderNameDictator && model == ModelNameDictatorHiggsTTS3
}

func validateDictatorOperation(upstreamModel string, capability string, rawInput json.RawMessage, rawControls json.RawMessage) (dictatorCanonicalInput, dictatorCanonicalControls, error) {
	var input dictatorCanonicalInput
	var controls dictatorCanonicalControls
	if !dictatorSupportsOperation(upstreamModel, catalogOperationForMediaCapability(capability)) {
		return input, controls, errMediaOperationInvalid
	}
	if capability == llmproxycontract.MediaCapabilityAudioVoiceExtract {
		duration := float64(dictatorExtractionDurationSeconds)
		controls.DurationSeconds = &duration
	}
	if decodeError := decodeExactDictatorJSON(rawInput, &input); decodeError != nil {
		return input, controls, errMediaOperationInvalid
	}
	if decodeError := decodeExactDictatorJSON(rawControls, &controls); decodeError != nil {
		return input, controls, errMediaOperationInvalid
	}
	input.AudioAssetID = strings.TrimSpace(input.AudioAssetID)
	input.Transcript = strings.TrimSpace(input.Transcript)
	input.VoiceID = strings.TrimSpace(input.VoiceID)
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	input.Language = strings.TrimSpace(input.Language)
	controls.Language = strings.TrimSpace(controls.Language)
	controls.Granularity = strings.TrimSpace(controls.Granularity)
	controls.ModelSize = strings.TrimSpace(controls.ModelSize)
	validAudio := assetIdentifierPattern.MatchString(input.AudioAssetID)
	if capability != llmproxycontract.MediaCapabilityAudioVoiceExtract && controls.DurationSeconds != nil {
		return input, controls, errMediaOperationInvalid
	}
	if capability == llmproxycontract.MediaCapabilityAudioDiarize || capability == llmproxycontract.MediaCapabilityAudioVoiceExtract {
		size, _ := dictatorWhisperSizeForModel(upstreamModel)
		if controls.ModelSize != "" && controls.ModelSize != size {
			return input, controls, errMediaOperationInvalid
		}
		controls.ModelSize = size
	}
	switch capability {
	case llmproxycontract.MediaCapabilityAudioTranscribe:
		if !validAudio || !dictatorInputOnlyAudio(input) || !validDictatorLanguageSelection(controls) || !dictatorControlsOnlyLanguage(controls) {
			return input, controls, errMediaOperationInvalid
		}
	case llmproxycontract.MediaCapabilityAudioDiarize:
		if !validAudio || !dictatorInputOnlyAudio(input) || !validDictatorLanguageSelection(controls) || (controls.UtteranceGapSeconds != nil && *controls.UtteranceGapSeconds < 0) || controls.RemovePunctuation || controls.Granularity != "" || controls.GroupSize != 0 || controls.TextFormat != "" || controls.SampleRateHz != 0 || controls.MaxDurationSeconds != 0 || controls.IncludeTimeline {
			return input, controls, errMediaOperationInvalid
		}
	case llmproxycontract.MediaCapabilityAudioAlign:
		if !validAudio || input.Transcript == "" || input.Text != "" || input.VoiceID != "" || input.DisplayName != "" || input.Language != "" || controls.DetectLanguage || controls.Language == "" || controls.Granularity != "" || controls.GroupSize != 0 || controls.ModelSize != "" || controls.UtteranceGapSeconds != nil || controls.TextFormat != "" || controls.SampleRateHz != 0 || controls.MaxDurationSeconds != 0 || controls.IncludeTimeline {
			return input, controls, errMediaOperationInvalid
		}
	case llmproxycontract.MediaCapabilitySubtitlesCreate:
		if !validAudio || input.Text != "" || input.VoiceID != "" || input.DisplayName != "" || input.Language != "" || !validDictatorLanguageSelection(controls) || (controls.Granularity != "word" && controls.Granularity != "sentence") || controls.GroupSize <= 0 || controls.RemovePunctuation || controls.ModelSize != "" || controls.UtteranceGapSeconds != nil || controls.TextFormat != "" || controls.SampleRateHz != 0 || controls.MaxDurationSeconds != 0 || controls.IncludeTimeline {
			return input, controls, errMediaOperationInvalid
		}
	case llmproxycontract.MediaCapabilityAudioSpeechGenerate:
		if input.AudioAssetID != "" || input.Transcript != "" || !mediaVoiceIdentifierPattern.MatchString(input.VoiceID) || input.DisplayName != "" || input.Language != "" || controls.MaxDurationSeconds < 0 || controls.Language == "" || controls.DetectLanguage || controls.RemovePunctuation || controls.Granularity != "" || controls.GroupSize != 0 || controls.ModelSize != "" || controls.UtteranceGapSeconds != nil {
			return input, controls, errMediaOperationInvalid
		}
		if _, err := dictatorSpeechTarget(upstreamModel, input.Text, controls); err != nil {
			return input, controls, err
		}
	case llmproxycontract.MediaCapabilityAudioVoiceExtract:
		if err := dictatorLiteral(input.Transcript, higgsTokenUnsupported); err != nil {
			return input, controls, err
		}
		if controls.DurationSeconds == nil || *controls.DurationSeconds <= 0 || *controls.DurationSeconds > dictatorExtractionMaximumSeconds || !validAudio || input.Transcript == "" || input.Text != "" || input.VoiceID != "" || input.DisplayName == "" || input.Language == "" || controls.Language != "" || controls.DetectLanguage || controls.RemovePunctuation || controls.Granularity != "" || controls.GroupSize != 0 || controls.UtteranceGapSeconds != nil || controls.TextFormat != "" || controls.SampleRateHz != 0 || controls.MaxDurationSeconds != 0 || controls.IncludeTimeline {
			return input, controls, errMediaOperationInvalid
		}
	}
	return input, controls, nil
}

func dictatorInputOnlyAudio(input dictatorCanonicalInput) bool {
	return input.Transcript == "" && input.Text == "" && input.VoiceID == "" && input.DisplayName == "" && input.Language == ""
}

func dictatorControlsOnlyLanguage(controls dictatorCanonicalControls) bool {
	return !controls.RemovePunctuation && controls.Granularity == "" && controls.GroupSize == 0 && controls.ModelSize == "" && controls.UtteranceGapSeconds == nil && controls.TextFormat == "" && controls.SampleRateHz == 0 && controls.MaxDurationSeconds == 0 && !controls.IncludeTimeline
}

func validDictatorLanguageSelection(controls dictatorCanonicalControls) bool {
	return (controls.Language != "") != controls.DetectLanguage
}

func decodeExactDictatorJSON(document []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(document))
	decoder.DisallowUnknownFields()
	if decodeError := decoder.Decode(destination); decodeError != nil {
		return decodeError
	}
	if decodeError := decoder.Decode(&struct{}{}); !errors.Is(decodeError, io.EOF) {
		return fmt.Errorf("trailing JSON value")
	}
	return nil
}

func canonicalDictatorProviderHandle(handle dictatorProviderHandle) (dictatorProviderHandle, error) {
	handle.JobID = strings.TrimSpace(handle.JobID)
	if handle.Version != dictatorProviderHandleVersion || handle.JobID == "" {
		return dictatorProviderHandle{}, errors.New("invalid Dictator provider handle")
	}
	for index := range handle.SourceArtifactIDs {
		handle.SourceArtifactIDs[index] = strings.TrimSpace(handle.SourceArtifactIDs[index])
		if handle.SourceArtifactIDs[index] == "" {
			return dictatorProviderHandle{}, errors.New("invalid Dictator source artifact")
		}
	}
	for index := range handle.ResultArtifactIDs {
		handle.ResultArtifactIDs[index] = strings.TrimSpace(handle.ResultArtifactIDs[index])
		if handle.ResultArtifactIDs[index] == "" {
			return dictatorProviderHandle{}, errors.New("invalid Dictator result artifact")
		}
	}
	return handle, nil
}

func decodeDictatorProviderHandle(encoded string) (dictatorProviderHandle, error) {
	var handle dictatorProviderHandle
	if decodeError := decodeExactDictatorJSON([]byte(encoded), &handle); decodeError != nil {
		return dictatorProviderHandle{}, decodeError
	}
	return canonicalDictatorProviderHandle(handle)
}

func encodedDictatorProviderHandle(handle dictatorProviderHandle) string {
	canonical, canonicalError := canonicalDictatorProviderHandle(handle)
	if canonicalError != nil {
		return ""
	}
	encoded, _ := json.Marshal(canonical)
	return string(encoded)
}
