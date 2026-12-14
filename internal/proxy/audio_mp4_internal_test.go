package proxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestGeminiAudioMP4RouteContracts(t *testing.T) {
	for _, route := range []textRouteCapabilities{geminiInteractionsPollableRouteCapabilities, geminiInteractionsSynchronousRouteCapabilities, vertexGenerateContentRouteCapabilities} {
		if !textRouteSupportsMessageMediaMIME(route, messageMediaTypeAudio, "audio/m4a") {
			t.Errorf("route %+v lost M4A", route)
		}
		if got := textRouteSupportsMessageMediaMIME(route, messageMediaTypeAudio, "audio/mp4"); got != (route != vertexGenerateContentRouteCapabilities) {
			t.Errorf("route %+v accepts audio/mp4 = %t", route, got)
		}
	}
}

func TestGeminiAudioMP4ContainerValidation(t *testing.T) {
	audio, err := os.ReadFile("testdata/voice.m4a")
	if err != nil {
		t.Fatal(err)
	}
	replace := func(from, to string) []byte {
		t.Helper()
		if !bytes.Contains(audio, []byte(from)) || len(from) != len(to) {
			t.Fatalf("invalid fixture replacement for %q", from)
		}
		return bytes.Replace(audio, []byte(from), []byte(to), 1)
	}
	for _, scenario := range []struct {
		name string
		data []byte
		want string
	}{
		{"truncated header", audio[:6], "invalid audio/mp4 box"},
		{"duplicate movie", bytes.Repeat(audio, 2), "movie metadata size or count"},
		{"damaged movie", replace("mvhd", "stsd"), "invalid audio/mp4 movie metadata"},
		{"missing recording", replace("mdat", "free"), "missing file type, media or tracks"},
		{"missing handler", replace("hdlr", "free"), "invalid audio/mp4 track metadata"},
		{"non-audio track", replace("soun", "text"), "requires audio-only tracks"},
		{"empty sample descriptions", replace("\x00\x00\x00\x6astsd\x00\x00\x00\x00\x00\x00\x00\x01", "\x00\x00\x00\x10stsd\x00\x00\x00\x00\x00\x00\x00\x00"), "without a sample description"},
		{"MPEG audio inside mp4a", replace("\x40\x15\x00\x00\x00", "\x6b\x15\x00\x00\x00"), "expected AAC"},
		{"invalid AAC configuration", replace("\x14\x08\x56\xe5", "\xff\xff\xff\xff"), "expected AAC"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			err := validateAudioMP4(messageMedia{data: scenario.data, sizeBytes: int64(len(scenario.data))})
			if !errors.Is(err, ErrInvalidChatMessages) || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("error=%v want=%q", err, scenario.want)
			}
		})
	}
}

func TestGeminiAudioMP4DoesNotExpandMediaOperationInputs(t *testing.T) {
	owner := tenant{identifier: "narration"}
	assets := newTenantAssetStore(t.TempDir(), 4096, 60)
	upload := func(mimeType string) string {
		t.Helper()
		metadata, err := assets.upload(owner, mimeType, strings.NewReader("fixture"))
		if err != nil {
			t.Fatal(err)
		}
		return metadata.AssetID
	}
	videoID := upload("video/mp4")
	alignment := providerAlignmentAdapter{assets: assets, maximumInputBytes: assets.maxAssetBytes}
	dictator := accountDictatorAdapter{assets: assets, provider: ProviderNameDictator, model: ModelNameDictatorWhisperMedium}
	heygen := heygenAdapter{route: ProviderCatalogService{Operation: ModelOperationVideoLipSync}, assets: assets, limits: map[string]int64{heygenInputAudioBytes: assets.maxAssetBytes, heygenInputVideoBytes: assets.maxAssetBytes}}
	for _, mimeType := range []string{"audio/mp4", "audio/m4a", "audio/mpeg", "audio/wav", "audio/ogg", "audio/flac"} {
		t.Run(mimeType, func(t *testing.T) {
			id := upload(mimeType)
			check := func(name string, err error) {
				t.Helper()
				if mimeType == "audio/mp4" {
					if !errors.Is(err, errMediaOperationInvalid) {
						t.Errorf("%s accepted Gemini-only audio: %v", name, err)
					}
				} else if err != nil {
					t.Errorf("%s rejected %s: %v", name, mimeType, err)
				}
			}
			request := MediaOperationAdapterRequest{TenantID: owner.identifier.string(), Controls: json.RawMessage(`{}`)}
			request.Input = json.RawMessage(`{"audio_asset_id":"` + id + `","transcript":"Hello."}`)
			_, err := alignment.Validate(t.Context(), request)
			check("ElevenLabs alignment", err)
			request.Input = json.RawMessage(`{"audio_asset_id":"` + id + `","video_asset_id":"` + videoID + `"}`)
			request.Controls = json.RawMessage(`{"mode":"speed"}`)
			_, err = heygen.Validate(t.Context(), request)
			check("HeyGen", err)
			request.Provider, request.Model, request.Capability = dictator.provider, dictator.model, "audio.transcribe"
			request.Input = json.RawMessage(`{"audio_asset_id":"` + id + `"}`)
			request.Controls = json.RawMessage(`{"language":"en"}`)
			_, err = dictator.Validate(t.Context(), request)
			check("Dictator", err)
		})
	}
}
