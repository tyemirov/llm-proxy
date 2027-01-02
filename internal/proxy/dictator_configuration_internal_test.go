package proxy_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
)

func TestDictatorGatewayAcceptanceWithoutBaseRecognizer(t *testing.T) {
	schema := testfixtures.ProviderCatalog(t).Schema()
	schema.Models = slices.DeleteFunc(schema.Models, func(model proxy.ProviderCatalogModel) bool {
		return model.ID == proxy.ModelNameDictatorWhisperBase
	})
	defaults := map[string][]string{
		proxy.ModelNameDictatorWhisperTiny:    {proxy.ModelOperationAudioTranscription},
		proxy.ModelNameDictatorWhisperSmall:   {proxy.ModelOperationAudioDiarization},
		proxy.ModelNameDictatorWhisperMedium:  {proxy.ModelOperationAudioAlignment, proxy.ModelOperationSubtitleCreation},
		proxy.ModelNameDictatorWhisperLargeV3: {proxy.ModelOperationVoiceExtraction},
	}
	for index := range schema.Providers {
		provider := &schema.Providers[index]
		if provider.ID != proxy.ProviderNameDictator {
			continue
		}
		provider.Offerings = slices.DeleteFunc(provider.Offerings, func(offering proxy.ProviderCatalogOffering) bool {
			return offering.UpstreamModel == proxy.ModelNameDictatorWhisperBase
		})
		for index := range provider.Offerings {
			offering := &provider.Offerings[index]
			if operations, changed := defaults[offering.UpstreamModel]; changed {
				offering.DefaultOperations = operations
			}
		}
	}
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	fixture, listener := newDictatorAcceptanceUpstream(t, proxy.ProviderNameDictator)
	client := newDictatorGatewayAcceptanceClient(t, catalog, listener.Addr().String(), fixture.token, "false")
	exerciseDictatorGatewayAcceptance(t, catalog, client, []byte("fixture audio"), dictatorAcceptanceText{
		transcript: "A clear transcript.", transcription: "A clear transcript.", diarization: "Speaker one.", alignment: "A", subtitles: "A clear transcript.",
	})
	for _, size := range []struct{ operation, got, want string }{
		{"transcription", fixture.transcriptionRequest.Load().GetModelSize(), "tiny"},
		{"diarization", fixture.diarizationRequest.Load().GetModelSize(), "small"},
		{"subtitles", fixture.subtitleRequest.Load().GetModelSize(), "medium"},
		{"voice extraction", fixture.extractionRequest.Load().GetModelSize(), "large-v3"},
	} {
		if size.got != size.want {
			t.Errorf("%s sent model_size=%q, want %q", size.operation, size.got, size.want)
		}
	}
}

func TestDictatorConfiguredSelectors(t *testing.T) {
	schema := testfixtures.ProviderCatalog(t).Schema()
	renamed := map[string]string{
		proxy.ModelNameDictatorWhisperBase: "transcription-replacement",
		proxy.ModelNameDictatorHiggsTTS3:   "extracted-speech-replacement",
		proxy.ModelNameDictatorPocketTTS:   "preset-speech-replacement",
	}
	for index := range schema.Models {
		model := &schema.Models[index]
		if selector, changed := renamed[model.ID]; changed {
			model.ID = selector
		}
	}
	for _, provider := range schema.Providers {
		if provider.ID != proxy.ProviderNameDictator {
			continue
		}
		for index := range provider.Offerings {
			offering := &provider.Offerings[index]
			if selector, changed := renamed[offering.Model]; changed {
				offering.Model = selector
				if offering.UpstreamModel == proxy.ModelNameDictatorHiggsTTS3 {
					// A renamed selector has no grant to advertise the exact Higgs control format.
					offering.Controls = []proxy.CatalogControl{{ID: "text_format", Kind: proxy.CatalogControlEnum, Values: []string{"plain"}}}
				}
			}
		}
	}
	catalog, err := proxy.NewProviderCatalog(schema)
	if err != nil {
		t.Fatal(err)
	}
	fixture, listener := newDictatorAcceptanceUpstream(t, proxy.ProviderNameDictator)
	client := newDictatorGatewayAcceptanceClient(t, catalog, listener.Addr().String(), fixture.token, "false")
	asset, err := client.UploadAsset(t.Context(), llmproxyclient.AssetUploadInput{MIMEType: "audio/wav", Data: []byte("fixture audio")})
	if err != nil {
		t.Fatal(err)
	}
	request := llmproxyclient.MediaOperationInput{
		Provider: proxy.ProviderNameDictator, Model: proxy.ModelNameDictatorWhisperBase, Capability: "audio.diarize",
		Input: json.RawMessage(`{"audio_asset_id":"` + asset.AssetID + `"}`), Controls: json.RawMessage(`{"language":"en"}`),
	}
	if _, err := client.CreateMediaOperation(t.Context(), "retired-selector", request); httpFailureStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("retired selector error=%v", err)
	}
	request.Model = renamed[request.Model]
	request.Controls = json.RawMessage(`{"language":"en","model_size":"tiny"}`)
	if _, err := client.CreateMediaOperation(t.Context(), "conflicting-size", request); httpFailureStatus(err) != http.StatusBadRequest || fixture.submissions.Load() != 0 {
		t.Fatalf("conflicting size error=%v submissions=%d", err, fixture.submissions.Load())
	}
	request.Controls = json.RawMessage(`{"language":"en"}`)
	accepted, err := client.CreateMediaOperation(t.Context(), "derived-size", request)
	if err != nil {
		t.Fatal(err)
	}
	completed, err := waitForDictatorAcceptanceOperation(t, client, accepted.OperationID)
	if err != nil || completed.State != "succeeded" || completed.Model != request.Model || fixture.diarizationRequest.Load().GetModelSize() != "base" {
		t.Fatalf("diarization=%+v error=%v", completed, err)
	}
	exerciseDictatorGatewayAcceptance(t, catalog, client, []byte("fixture audio"), dictatorAcceptanceText{
		transcript: "A clear transcript.", transcription: "A clear transcript.", diarization: "Speaker one.", alignment: "A", subtitles: "A clear transcript.",
	})
	if fixture.transcriptionRequest.Load().GetModelSize() != "base" || fixture.subtitleRequest.Load().GetModelSize() != "base" {
		t.Fatal("transcription or subtitles omitted the configured upstream size")
	}
	voices, err := client.GetMediaVoices(t.Context(), llmproxyclient.MediaVoiceQuery{Provider: proxy.ProviderNameDictator})
	if err != nil {
		t.Fatal(err)
	}
	for _, voice := range voices.Voices {
		if voice.Mode != "preset" || *voice.Language != "ru" {
			continue
		}
		preset := pocketSpeech(voice.VoiceID, pocketTexts["ru"], "ru")
		preset.Model = renamed[proxy.ModelNameDictatorPocketTTS]
		operation, err := client.CreateMediaOperation(t.Context(), "renamed-preset", preset)
		if err != nil {
			t.Fatal(err)
		}
		result, err := waitForDictatorAcceptanceOperation(t, client, operation.OperationID)
		if err != nil || result.Model != preset.Model || result.State != "succeeded" {
			t.Fatalf("synthesis=%+v error=%v", result, err)
		}
		return
	}
	t.Fatal("preset voice missing")
}

func TestDictatorConfiguredEngines(t *testing.T) {
	for _, test := range []struct{ model, engine string }{
		{proxy.ModelNameDictatorWhisperBase, "whisper-unknown"},
		{proxy.ModelNameDictatorHiggsTTS3, "unknown-synthesis"},
		{proxy.ModelNameDictatorWhisperBase, proxy.ModelNameDictatorPocketTTS},
		{proxy.ModelNameDictatorHiggsTTS3, proxy.ModelNameDictatorWhisperBase},
	} {
		t.Run(test.model+"/"+test.engine, func(t *testing.T) {
			schema := testfixtures.ProviderCatalog(t).Schema()
			for _, provider := range schema.Providers {
				if provider.ID != proxy.ProviderNameDictator {
					continue
				}
				for index := range provider.Offerings {
					offering := &provider.Offerings[index]
					switch offering.Model {
					case test.model:
						offering.UpstreamModel = test.engine
					case test.engine:
						offering.UpstreamModel = test.model
					}
				}
			}
			if _, err := proxy.NewProviderCatalog(schema); !errors.Is(err, proxy.ErrInvalidModelCatalog) || !strings.Contains(err.Error(), "unsupported_dictator_engine") {
				t.Fatalf("unsupported engine error=%v", err)
			}
		})
	}
}
