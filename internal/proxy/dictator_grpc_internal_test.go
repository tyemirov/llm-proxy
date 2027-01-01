package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"
	"strings"
	"testing"

	dictator "github.com/tyemirov/llm-proxy/internal/dictatorspeech"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// Inject failures at the generated SDK transport boundary. The released SDK
// clients and the production mapping, binding, and artifact checks remain real.
func dictatorProtocolBoundary(t *testing.T, unary func(string, any, any) error, stream func(string) (grpc.ClientStream, error)) *dictatorGRPCProtocol {
	t.Helper()
	connection, err := grpc.NewClient("passthrough:///dictator-fixture", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithUnaryInterceptor(func(ctx context.Context, method string, request, response any, _ *grpc.ClientConn, _ grpc.UnaryInvoker, _ ...grpc.CallOption) error {
		if values, _ := metadata.FromOutgoingContext(ctx); strings.Join(values.Get("authorization"), "") != "Bearer token" {
			t.Fatal("missing native authorization")
		}
		return unary(method, request, response)
	}), grpc.WithStreamInterceptor(func(_ context.Context, _ *grpc.StreamDesc, _ *grpc.ClientConn, method string, _ grpc.Streamer, _ ...grpc.CallOption) (grpc.ClientStream, error) {
		return stream(method)
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	return &dictatorGRPCProtocol{provider: ProviderNameDictator, model: ModelNameDictatorWhisperBase, upstreamModel: ModelNameDictatorWhisperBase, connection: connection, token: "token", binding: "account-a", maxAssetBytes: 32}
}

type dictatorBoundaryStream struct {
	grpc.ClientStream
	replies      []proto.Message
	receiveError error
	sendErrorAt  int
	sends        int
}

func (stream *dictatorBoundaryStream) SendMsg(any) error {
	stream.sends++
	if stream.sends == stream.sendErrorAt {
		return errors.New("transport send interrupted")
	}
	return nil
}
func (stream *dictatorBoundaryStream) CloseSend() error { return nil }
func (stream *dictatorBoundaryStream) RecvMsg(value any) error {
	if len(stream.replies) > 0 {
		proto.Merge(value.(proto.Message), stream.replies[0])
		stream.replies = stream.replies[1:]
		return nil
	}
	if stream.receiveError != nil {
		return stream.receiveError
	}
	return io.EOF
}

func TestDictatorArtifactIntegrityAtSDKBoundary(t *testing.T) {
	content := []byte("audio")
	metadata := &dictator.ArtifactRef{ArtifactId: "artifact", MediaType: "audio/wav", SizeBytes: int64(len(content)), Sha256: mediaSHA256Hex(content)}
	for _, scenario := range []struct {
		name      string
		stream    *dictatorBoundaryStream
		openError bool
	}{
		{name: "open", openError: true},
		{name: "receive", stream: &dictatorBoundaryStream{receiveError: errors.New("provider stream lost")}},
		{name: "offset", stream: &dictatorBoundaryStream{replies: []proto.Message{&dictator.DownloadArtifactChunk{Offset: 1}}}},
		{name: "size", stream: &dictatorBoundaryStream{replies: []proto.Message{&dictator.DownloadArtifactChunk{Content: make([]byte, 33)}}}},
		{name: "after eof", stream: &dictatorBoundaryStream{replies: []proto.Message{&dictator.DownloadArtifactChunk{Eof: true}, &dictator.DownloadArtifactChunk{}}}},
		{name: "metadata changes", stream: &dictatorBoundaryStream{replies: []proto.Message{&dictator.DownloadArtifactChunk{Artifact: metadata}, &dictator.DownloadArtifactChunk{Artifact: &dictator.ArtifactRef{ArtifactId: "other"}}}}},
		{name: "hash", stream: &dictatorBoundaryStream{replies: []proto.Message{&dictator.DownloadArtifactChunk{Artifact: metadata, Content: []byte("wrong"), Eof: true}}}},
		{name: "missing eof", stream: &dictatorBoundaryStream{replies: []proto.Message{&dictator.DownloadArtifactChunk{Artifact: metadata, Content: content}}}},
	} {
		t.Run("download "+scenario.name, func(t *testing.T) {
			protocol := dictatorProtocolBoundary(t, nil, func(string) (grpc.ClientStream, error) {
				if scenario.openError {
					return nil, errors.New("stream unavailable")
				}
				return scenario.stream, nil
			})
			output, err := protocol.download(context.Background(), "artifact")
			if err == nil || len(output.Data) != 0 {
				t.Fatalf("unverified artifact published: %+v error=%v", output, err)
			}
		})
	}
	for _, scenario := range []struct {
		name      string
		stream    *dictatorBoundaryStream
		openError bool
	}{
		{name: "open", openError: true},
		{name: "metadata send", stream: &dictatorBoundaryStream{sendErrorAt: 1}},
		{name: "data send", stream: &dictatorBoundaryStream{sendErrorAt: 2}},
		{name: "receive", stream: &dictatorBoundaryStream{receiveError: errors.New("upload acknowledgment lost")}},
		{name: "identity", stream: &dictatorBoundaryStream{replies: []proto.Message{&dictator.UploadArtifactResponse{}}}},
	} {
		t.Run("upload "+scenario.name, func(t *testing.T) {
			protocol := dictatorProtocolBoundary(t, nil, func(string) (grpc.ClientStream, error) {
				if scenario.openError {
					return nil, errors.New("stream unavailable")
				}
				return scenario.stream, nil
			})
			observation, err := protocol.Submit(context.Background(), dictatorProtocolRequest{Capability: llmproxycontract.MediaCapabilityAudioTranscribe, Input: json.RawMessage(`{}`), Controls: json.RawMessage(`{}`), Assets: []dictatorProtocolAsset{{MIMEType: "audio/wav", Data: content}}})
			if err == nil || observation.Handle.JobID != "" {
				t.Fatalf("unverified upload submitted a job: %+v error=%v", observation, err)
			}
		})
	}
}

func TestDictatorRejectsNonSRTAlignmentArtifact(t *testing.T) {
	data := []byte("unexpected audio")
	artifact := &dictator.ArtifactRef{ArtifactId: "artifact", MediaType: "audio/wav", SizeBytes: int64(len(data)), Sha256: mediaSHA256Hex(data)}
	protocol := dictatorProtocolBoundary(t, func(_ string, _ any, response any) error {
		proto.Merge(response.(proto.Message), &dictator.GetAlignTranscriptJobResponse{
			JobId: "job", State: dictator.AlignmentJobState_ALIGNMENT_JOB_STATE_SUCCEEDED, SrtArtifactId: artifact.ArtifactId,
		})
		return nil
	}, func(string) (grpc.ClientStream, error) {
		return &dictatorBoundaryStream{replies: []proto.Message{&dictator.DownloadArtifactChunk{Artifact: artifact, Content: data, Eof: true}}}, nil
	})
	handle := dictatorProviderHandle{Binding: protocol.binding, JobID: "job"}
	result, err := protocol.Observe(t.Context(), llmproxycontract.MediaCapabilityAudioAlign, handle)
	if err == nil || len(result.Outputs) != 0 {
		t.Fatalf("published alignment with an audio artifact: %d outputs, err=%v", len(result.Outputs), err)
	}
}

func TestDictatorJobAndVoiceBindingAtSDKBoundary(t *testing.T) {
	ctx := context.Background()
	handle := dictatorProviderHandle{Version: dictatorProviderHandleVersion, Binding: "account-a", JobID: "job"}
	fault := errors.New("private provider diagnostic")
	protocol := dictatorProtocolBoundary(t, func(string, any, any) error { return fault }, nil)
	request := dictatorProtocolRequest{Capability: llmproxycontract.MediaCapabilityAudioTranscribe, Input: json.RawMessage(`{}`), Controls: json.RawMessage(`{}`)}
	if _, err := protocol.Submit(ctx, request); !errors.Is(err, fault) {
		t.Fatal(err)
	}
	if _, err := protocol.Observe(ctx, request.Capability, handle); !errors.Is(err, fault) {
		t.Fatal(err)
	}
	if _, err := protocol.Cancel(ctx, request.Capability, handle); !errors.Is(err, fault) {
		t.Fatal(err)
	}
	if _, err := protocol.DiscoverVoices(ctx); !errors.Is(err, fault) {
		t.Fatal(err)
	}
	for _, invalid := range []dictatorProtocolRequest{
		{Input: json.RawMessage(`{`), Controls: json.RawMessage(`{}`)},
		{Input: json.RawMessage(`{}`), Controls: json.RawMessage(`{`)},
		{Input: json.RawMessage(`{}`), Controls: json.RawMessage(`{}`), Capability: "unsupported"},
		{Input: json.RawMessage(`{}`), Controls: json.RawMessage(`{}`), Capability: llmproxycontract.MediaCapabilityAudioSpeechGenerate},
	} {
		if _, err := protocol.Submit(ctx, invalid); err == nil {
			t.Fatal("accepted invalid persisted request")
		}
	}
	if _, err := protocol.Observe(ctx, "unsupported", handle); err == nil {
		t.Fatal("accepted unknown operation")
	}
	if _, err := protocol.Cancel(ctx, "unsupported", handle); err == nil {
		t.Fatal("cancelled unknown operation")
	}
	foreign := handle
	foreign.Binding = "account-b"
	if _, err := protocol.Observe(ctx, request.Capability, foreign); err == nil {
		t.Fatal("recovered another account's job")
	}
	if _, err := protocol.Cancel(ctx, request.Capability, foreign); err == nil {
		t.Fatal("cancelled another account's job")
	}
	for _, reference := range []string{`{`, `{"binding":"account-b","engine":1}`, `{"binding":"account-a","engine":0}`} {
		if _, err := protocol.synthesisRequest(dictatorCanonicalInput{}, dictatorCanonicalControls{TextFormat: "plain"}, &mediaVoiceRecord{ProviderVoiceReference: reference}); err == nil {
			t.Fatal("accepted unusable voice")
		}
	}
	reference, _ := json.Marshal(dictatorVoiceReference{Binding: protocol.binding, Engine: dictator.SynthesisEngine_SYNTHESIS_ENGINE_POCKET_TTS, Language: "en", Preset: dictatorPocketNarrator})
	if _, err := protocol.synthesisRequest(dictatorCanonicalInput{}, dictatorCanonicalControls{TextFormat: "plain"}, &mediaVoiceRecord{ProviderVoiceReference: string(reference)}); err == nil {
		t.Fatal("used a voice engine for a model without synthesis support")
	}
	protocol.upstreamModel = ModelNameDictatorPocketTTS
	if _, err := protocol.synthesisRequest(dictatorCanonicalInput{Text: "Hello"}, dictatorCanonicalControls{Language: "en", SampleRateHz: 24000}, &mediaVoiceRecord{ProviderVoiceReference: string(reference)}); err == nil {
		t.Fatal("accepted unspecified text format")
	}
	for _, scenario := range []struct {
		name       string
		reply      proto.Message
		capability string
	}{
		{"wrong job", &dictator.GetTranscribeJobResponse{JobId: "another", State: 3}, llmproxycontract.MediaCapabilityAudioTranscribe},
		{"unknown state", &dictator.GetTranscribeJobResponse{JobId: "job", State: 99}, llmproxycontract.MediaCapabilityAudioTranscribe},
		{"missing sample", &dictator.GetExtractReferenceSampleJobResponse{JobId: "job", State: 3}, llmproxycontract.MediaCapabilityAudioVoiceExtract},
		{"missing subtitles", &dictator.GetRenderSubtitlesJobResponse{JobId: "job", State: 3}, llmproxycontract.MediaCapabilitySubtitlesCreate},
		{"invalid word timestamp", &dictator.GetTranscribeJobResponse{JobId: "job", State: 3, Words: []*dictator.WordSegment{{StartSeconds: math.NaN()}}}, llmproxycontract.MediaCapabilityAudioTranscribe},
		{"artifact unavailable", &dictator.GetRenderSubtitlesJobResponse{JobId: "job", State: 3, SrtArtifactId: "missing"}, llmproxycontract.MediaCapabilitySubtitlesCreate},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			protocol := dictatorProtocolBoundary(t, func(_ string, _ any, response any) error {
				proto.Merge(response.(proto.Message), scenario.reply)
				return nil
			}, func(string) (grpc.ClientStream, error) { return nil, fault })
			observed, err := protocol.Observe(ctx, scenario.capability, handle)
			if err == nil || len(observed.Outputs) != 0 {
				t.Fatalf("invalid provider output=%+v error=%v", observed, err)
			}
		})
	}
	protocol = dictatorProtocolBoundary(t, func(_ string, _ any, response any) error {
		proto.Merge(response.(proto.Message), &dictator.CancelTranscribeJobResponse{JobId: "wrong", State: 5})
		return nil
	}, nil)
	if confirmed, err := protocol.Cancel(ctx, request.Capability, handle); err == nil || confirmed {
		t.Fatal("confirmed another job's cancellation")
	}
	protocol = dictatorProtocolBoundary(t, func(_ string, _ any, response any) error {
		proto.Merge(response.(proto.Message), &dictator.SubmitTranscribeJobResponse{JobId: "job", State: 99})
		return nil
	}, nil)
	if _, err := protocol.Submit(ctx, request); err == nil {
		t.Fatal("accepted undefined native state")
	}
	protocol = dictatorProtocolBoundary(t, func(_ string, _ any, response any) error {
		proto.Merge(response.(proto.Message), &dictator.GetTranscribeJobResponse{JobId: "job", State: 4})
		return nil
	}, nil)
	if observed, err := protocol.Observe(ctx, request.Capability, handle); err != nil || observed.State != dictatorProtocolStateFailed {
		t.Fatalf("failed job=%+v error=%v", observed, err)
	}
	protocol = dictatorProtocolBoundary(t, func(_ string, request, response any) error {
		subtitles := request.(*dictator.RenderSubtitlesRequest)
		if subtitles.Granularity != dictator.SubtitleGranularity_SUBTITLE_GRANULARITY_WORDS || subtitles.GetSourceText() != "" {
			t.Fatal("word subtitle controls changed")
		}
		proto.Merge(response.(proto.Message), &dictator.SubmitRenderSubtitlesJobResponse{JobId: "job", State: 1})
		return nil
	}, nil)
	if _, err := protocol.Submit(ctx, dictatorProtocolRequest{Capability: llmproxycontract.MediaCapabilitySubtitlesCreate, Input: json.RawMessage(`{}`), Controls: json.RawMessage(`{"granularity":"word"}`)}); err != nil {
		t.Fatal(err)
	}
}

func TestDictatorVoiceDiscoveryListsOfferedEngines(t *testing.T) {
	const pocket = dictator.SynthesisEngine_SYNTHESIS_ENGINE_POCKET_TTS
	narrator := func(language string, change func(*dictator.SynthesisVoice)) *dictator.SynthesisVoice {
		voice := &dictator.SynthesisVoice{VoiceId: "narrator", LanguageCode: language, DisplayName: "Narrator " + language, SynthesisEngine: pocket, IsDefault: true, NativeSampleRateHz: []int32{24000}, DefaultSampleRateHz: 24000}
		if change != nil {
			change(voice)
		}
		return voice
	}
	const silero, higgs, unspecified, unoffered = dictator.SynthesisEngine_SYNTHESIS_ENGINE_SILERO_RU, dictator.SynthesisEngine_SYNTHESIS_ENGINE_HIGGS_TTS3, dictator.SynthesisEngine_SYNTHESIS_ENGINE_UNSPECIFIED, dictator.SynthesisEngine(99)
	for _, scenario := range []struct {
		name     string
		voices   []*dictator.SynthesisVoice
		listed   []string
		rejected bool
	}{
		{name: "engines without an offering do not hide offered presets", voices: []*dictator.SynthesisVoice{narrator("en", nil), {VoiceId: "narrator", LanguageCode: "en", DisplayName: "Other", SynthesisEngine: unoffered}, narrator("ru", nil)}, listed: []string{"Narrator en", "Narrator ru"}},
		{name: "Silero presets are not offered", voices: []*dictator.SynthesisVoice{{VoiceId: "baya", LanguageCode: "ru", DisplayName: "Baya", SynthesisEngine: silero, IsDefault: true, NativeSampleRateHz: []int32{24000, 48000}, DefaultSampleRateHz: 48000}, {VoiceId: "narrator", LanguageCode: "ru", DisplayName: "Xenia", SynthesisEngine: silero}, narrator("ru", nil)}, listed: []string{"Narrator ru"}},
		{name: "Higgs TTS 3 has no presets", voices: []*dictator.SynthesisVoice{{VoiceId: "clone", DisplayName: "Clone", SynthesisEngine: higgs}, {VoiceId: "narrator", LanguageCode: "en", DisplayName: "Narrator", SynthesisEngine: higgs}, narrator("en", nil)}, listed: []string{"Narrator en"}},
		{name: "only engines without an offering", voices: []*dictator.SynthesisVoice{{VoiceId: "narrator", DisplayName: "Narrator", SynthesisEngine: unoffered}}},
		{name: "voices that require reference audio are not presets", voices: []*dictator.SynthesisVoice{{VoiceId: "clone", SynthesisEngine: higgs, RequiresReferenceAudio: true}}},
		{name: "an unspecified engine is malformed", voices: []*dictator.SynthesisVoice{narrator("en", nil), {VoiceId: "unknown", SynthesisEngine: unspecified}}, rejected: true},
		{name: "a missing voice identifier is malformed", voices: []*dictator.SynthesisVoice{{SynthesisEngine: pocket}}, rejected: true},
		{name: "a missing voice identifier is malformed with reference audio", voices: []*dictator.SynthesisVoice{{SynthesisEngine: higgs, RequiresReferenceAudio: true}}, rejected: true},
		{name: "an unspecified engine is malformed with reference audio", voices: []*dictator.SynthesisVoice{{VoiceId: "clone", SynthesisEngine: unspecified, RequiresReferenceAudio: true}}, rejected: true},
		{name: "one narrator per language", voices: []*dictator.SynthesisVoice{narrator("en", nil), narrator("fr", nil), narrator("es", nil), narrator("ru", nil)}, listed: []string{"Narrator en", "Narrator fr", "Narrator es", "Narrator ru"}},
		{name: "other narrators and languages are not offered", voices: []*dictator.SynthesisVoice{narrator("en", nil), narrator("de", nil), narrator("fr", func(voice *dictator.SynthesisVoice) { voice.VoiceId = "storyteller" })}, listed: []string{"Narrator en"}},
		{name: "a narrator that is not the default is malformed", voices: []*dictator.SynthesisVoice{narrator("en", func(voice *dictator.SynthesisVoice) { voice.IsDefault = false })}, rejected: true},
		{name: "a narrator with another sample rate is malformed", voices: []*dictator.SynthesisVoice{narrator("en", func(voice *dictator.SynthesisVoice) { voice.DefaultSampleRateHz = 48000 })}, rejected: true},
		{name: "a narrator without the supported sample rate is malformed", voices: []*dictator.SynthesisVoice{narrator("en", func(voice *dictator.SynthesisVoice) { voice.NativeSampleRateHz = []int32{48000} })}, rejected: true},
		{name: "a narrator that requires reference audio is malformed", voices: []*dictator.SynthesisVoice{narrator("en", func(voice *dictator.SynthesisVoice) { voice.RequiresReferenceAudio = true })}, rejected: true},
		{name: "a narrator offers only the supported sample rate", voices: []*dictator.SynthesisVoice{narrator("en", func(voice *dictator.SynthesisVoice) { voice.NativeSampleRateHz = []int32{24000, 48000} })}, listed: []string{"Narrator en"}},
		{name: "a repeated narrator is malformed", voices: []*dictator.SynthesisVoice{narrator("en", nil), narrator("en", nil)}, rejected: true},
		{name: "a missing voice identifier is malformed without an offering", voices: []*dictator.SynthesisVoice{{SynthesisEngine: unoffered}}, rejected: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			protocol := dictatorProtocolBoundary(t, func(_ string, _ any, response any) error {
				proto.Merge(response.(proto.Message), &dictator.ListSynthesisVoicesResponse{Voices: scenario.voices})
				return nil
			}, nil)
			discovered, err := protocol.DiscoverVoices(t.Context())
			if (err != nil) != scenario.rejected {
				t.Fatalf("discovery error=%v, rejected=%v", err, scenario.rejected)
			}
			var listed []string
			for _, voice := range discovered {
				listed = append(listed, voice.DisplayName)
				if strings.HasPrefix(voice.DisplayName, "Narrator") && !slices.Equal(voice.SampleRates, []int{24000}) {
					t.Fatalf("narrator sample rates=%v", voice.SampleRates)
				}
			}
			if !slices.Equal(listed, scenario.listed) {
				t.Fatalf("listed voices=%v, want %v", listed, scenario.listed)
			}
		})
	}
}

func TestDictatorChangedEngineStopsBeforeDispatch(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	asset, err := fixture.service.assets.upload(fixture.tenant, "audio/wav", bytesReader("audio"))
	if err != nil {
		t.Fatal(err)
	}
	adapter := accountDictatorAdapter{provider: ProviderNameDictator, model: "public-recognizer", upstreamModel: ModelNameDictatorWhisperBase, assets: fixture.service.assets}
	accepted, err := adapter.Validate(t.Context(), MediaOperationAdapterRequest{
		TenantID: fixture.tenant.identifier.string(), Provider: adapter.provider, Model: adapter.model,
		Capability: llmproxycontract.MediaCapabilityAudioTranscribe,
		Input:      json.RawMessage(`{"audio_asset_id":"` + asset.AssetID + `"}`), Controls: json.RawMessage(`{"language":"en"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	adapter.upstreamModel = ModelNameDictatorWhisperSmall
	request := MediaOperationExecutionRequest{
		ExecutionBinding: accepted.ExecutionBinding,
		dispatch: &upstreamDispatchGate{transition: func() error {
			t.Fatal("marked a job dispatched with a different Dictator engine")
			return nil
		}},
	}
	if result := adapter.Execute(t.Context(), request); result.State != MediaOperationStateFailed || result.ErrorCode != errMediaOperationUnavailable.Error() {
		t.Fatalf("changed engine result = %+v", result)
	}
}

func TestDictatorConnectionAuthorityAtExecutionBoundary(t *testing.T) {
	fixture := newMediaOperationInternalFixture(t)
	if err := fixture.database.AutoMigrate(&managedConnectionFieldRecord{}); err != nil {
		t.Fatal(err)
	}
	store := &managedTenantStore{routingDefaults: fixture.service.providers, providerKeyCipher: internalManagedProviderKeyCipher()}
	adapter := &accountDictatorAdapter{provider: ProviderNameDictator, model: ModelNameDictatorWhisperBase, upstreamModel: ModelNameDictatorWhisperBase, transport: fixture.service.providers.definitions[providerID(ProviderNameDictator)].transports["speech"], tenants: store, store: fixture.service.store, assets: fixture.service.assets}
	request := MediaOperationExecutionRequest{
		TenantID: fixture.tenant.identifier.string(), CredentialReference: "connection-internal:v3", ProviderHandle: "private-handle",
		ExecutionBinding: dictatorExecutionBinding(adapter.upstreamModel),
		dispatch:         &upstreamDispatchGate{transition: func() error { return nil }},
	}
	if result := adapter.Execute(context.Background(), request); result.State != MediaOperationStateFailed {
		t.Fatalf("dispatched without assignment: %+v", result)
	}
	if result := adapter.Recover(context.Background(), request); result.State != MediaOperationStateUncertain || result.ProviderHandle != request.ProviderHandle {
		t.Fatalf("recovered without authority: %+v", result)
	}
	if result := adapter.Cancel(context.Background(), request); result.State != MediaCancellationUnsupported {
		t.Fatalf("cancelled without authority: %+v", result)
	}
	if _, err := adapter.MediaVoiceAuthority(context.Background(), request.TenantID); err == nil {
		t.Fatal("voice authority accepted an absent assignment")
	}
	if _, err := adapter.DiscoverMediaVoices(context.Background(), request.TenantID, MediaVoiceQuery{}); err == nil {
		t.Fatal("discovered without assignment")
	}
	if err := fixture.database.Model(&managedTenantConnectionRecord{}).Where(&managedTenantConnectionRecord{TenantID: request.TenantID}).Update("ProviderID", ProviderNameDictator).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := adapter.bind(context.Background(), request.TenantID, "connection-internal:v2"); !errors.Is(err, errMediaOperationUnavailable) {
		t.Fatalf("obsolete credential error=%v", err)
	}
	if err := fixture.database.Model(&managedAccountConnectionRecord{ID: "connection-internal"}).Update("ProviderID", "unknown").Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := adapter.bind(context.Background(), request.TenantID, request.CredentialReference); !errors.Is(err, errManagedConnectionInvalid) {
		t.Fatalf("unknown provider error=%v", err)
	}

	if err := fixture.database.Model(&managedAccountConnectionRecord{ID: "connection-internal"}).Update("ProviderID", ProviderNameDictator).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := adapter.bind(context.Background(), request.TenantID, request.CredentialReference); !errors.Is(err, errManagedConnectionInvalid) || !strings.Contains(err.Error(), "TLS") {
		t.Fatalf("missing TLS setting error=%v", err)
	}
}

func TestDictatorTLSAndTargetConstruction(t *testing.T) {
	ctx := context.Background()
	transport := providerTransportDefinition{endpoint: ProviderCatalogEndpoint{SettingField: dictatorAddressField}, authentication: ProviderCatalogAuthentication{Field: dictatorTokenField}}
	connection, authenticated, err := openDictatorConnection(ctx, map[string]string{dictatorAddressField: "localhost:50051", dictatorTLSField: "true", dictatorTokenField: "token"}, transport)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	values, _ := metadata.FromOutgoingContext(authenticated)
	if strings.Join(values.Get("authorization"), "") != "Bearer token" {
		t.Fatal("TLS connection lost authentication")
	}
	for _, values := range []map[string]string{{dictatorTLSField: "invalid"}, {dictatorTLSField: "false", dictatorAddressField: "%"}} {
		if connection, _, err := openDictatorConnection(ctx, values, transport); err == nil {
			connection.Close()
			t.Fatal("accepted invalid connection settings")
		}
		if err := verifyDictatorConnection(ctx, values, transport); !errors.Is(err, errProviderKeyVerificationUnavailable) {
			t.Fatalf("invalid connection verification=%v", err)
		}
	}
}

func TestDictatorDiarizationRejectsNativeResourceFields(t *testing.T) {
	for _, document := range []map[string]any{nil, {"text": "Speaker one.", "source_artifact_id": "private-artifact"}, {"text": "Speaker one.", "words": []any{map[string]any{"word": "Speaker", "speaker": "speaker_1", "start": math.NaN(), "end": 1.0}}}} {
		var result *structpb.Struct
		if document != nil {
			var err error
			result, err = structpb.NewStruct(document)
			if err != nil {
				t.Fatal(err)
			}
		}
		protocol := dictatorProtocolBoundary(t, func(_ string, _ any, response any) error {
			proto.Merge(response.(proto.Message), &dictator.GetDiarizeAudioJobResponse{JobId: "job", State: 3, Diarization: result})
			return nil
		}, nil)
		observed, err := protocol.Observe(context.Background(), llmproxycontract.MediaCapabilityAudioDiarize, dictatorProviderHandle{Version: dictatorProviderHandleVersion, Binding: "account-a", JobID: "job"})
		if err == nil || len(observed.Outputs) != 0 {
			t.Fatalf("invalid native result escaped: %+v error=%v", observed, err)
		}
	}
}
