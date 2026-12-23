package proxy_test

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyemirov/llm-proxy/internal/proxy"
	"github.com/tyemirov/llm-proxy/internal/testfixtures"
	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
)

// "The Blue Door" in each language of the narrator.
var pocketLivePassages = map[string]string{
	"en": "At the edge of the forest stood a little house with a blue door. Every evening, an old woman left a bowl of milk on the step. One night, someone knocked. “Who’s there?” she asked. “It’s me,” whispered a tiny voice. “I’ve come to return your bowl.”\n\n“Mila, how many lights do you see?” asked Anna.\n\n“One, two, three,” said Mila. “The last one is blue.”",
	"es": "Al borde del bosque había una casita con una puerta azul. Cada tarde, al anochecer, una anciana dejaba un cuenco de leche en el escalón de la entrada. Una noche, alguien llamó a la puerta. —¿Quién es? —preguntó la anciana. —Soy yo —susurró una vocecita—. He venido a devolverle su cuenco.\n\n—Mila, ¿cuántas luces ves? —preguntó Ana.\n\n—Una, dos, tres —respondió Mila—. La última es azul.",
	"fr": "À la lisière de la forêt se dressait une petite maison à la porte bleue. Chaque soir, une vieille dame déposait un bol de lait sur le seuil. Une nuit, quelqu’un frappa à la porte. « Qui est là ? » demanda-t-elle. « C’est moi, murmura une toute petite voix. Je viens vous rendre votre bol. »\n\n« Mila, combien de lumières vois-tu ? » demanda Anna.\n\n« Une, deux, trois, répondit Mila. La dernière est bleue. »",
	"ru": "На краю леса стоял маленький домик с синей дверью. Каждый вечер старушка оставляла на крыльце миску молока. Однажды ночью в дверь постучали. «Кто там?» — спросила старушка. «Это я, — прошептал тоненький голосок. — Я пришёл вернуть вам миску».\n\n«Ми\u0301ла, сколько огоньков ты видишь?» — спросила А\u0301нна.\n\n«Один, два, три, — ответила Ми\u0301ла. — Последний огонёк синий».",
}

// This test creates one recording for each language through the public gateway API.
// Run it with -artifacts to keep the recordings.
func TestDictatorPocketLiveAcceptance(t *testing.T) {
	address, token, tls := dictatorLiveConnection(t)
	client := newDictatorGatewayAcceptanceClient(t, testfixtures.ShippedProviderCatalog(t), address, token, tls)
	voices := map[string]llmproxyclient.MediaVoice{}
	query := llmproxyclient.MediaVoiceQuery{Provider: proxy.ProviderNameDictator, PageSize: 1}
	for {
		page, err := client.GetMediaVoices(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		for _, voice := range page.Voices {
			if slices.Contains(voice.CompatibleModels, pocketModel) {
				if voice.Language == nil || voices[*voice.Language].VoiceID != "" {
					t.Fatalf("narrator=%+v", voice)
				}
				voices[*voice.Language] = voice
			}
		}
		if page.NextCursor == nil {
			break
		}
		query = llmproxyclient.MediaVoiceQuery{Provider: proxy.ProviderNameDictator, Cursor: *page.NextCursor}
	}
	if len(voices) != len(pocketLivePassages) {
		t.Fatalf("narrators=%+v", voices)
	}
	recordings := t.ArtifactDir()
	t.Run("languages", func(t *testing.T) {
		for language, text := range pocketLivePassages {
			t.Run(language, func(t *testing.T) {
				t.Parallel()
				input, _ := json.Marshal(map[string]string{"voice_id": voices[language].VoiceID, "text": text})
				controls, _ := json.Marshal(map[string]any{"language": language, "text_format": "plain", "sample_rate_hz": 24000, "include_timeline": true})
				request := llmproxyclient.MediaOperationInput{Provider: proxy.ProviderNameDictator, Model: pocketModel, Capability: "audio.speech.generate", Input: input, Controls: controls}
				operation, err := client.CreateMediaOperation(t.Context(), "pocket-live-"+language, request)
				if err != nil {
					t.Fatal(err)
				}
				started := time.Now()
				result, err := client.WaitMediaOperation(t.Context(), operation.OperationID, 200*time.Millisecond)
				if err != nil || result.State != "succeeded" || result.Model != pocketModel || len(result.Outputs) != 2 {
					t.Fatalf("result=%+v error=%v", result, err)
				}
				elapsed := time.Since(started)
				outputs := make([][]byte, len(result.Outputs))
				for index, output := range result.Outputs {
					metadata, err := client.GetAsset(t.Context(), output.AssetID)
					if err != nil {
						t.Fatal(err)
					}
					if outputs[index], err = client.DownloadAsset(t.Context(), metadata); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(recordings, language+".wav"), outputs[0], 0o600); err != nil {
					t.Fatal(err)
				}
				seconds := pocketRecordingSeconds(t, outputs[0])
				assertPocketTimeline(t, outputs[1], text, seconds)
				t.Logf("%s: %.2f seconds of speech in %.2f seconds", language, seconds, elapsed.Seconds())
			})
		}
	})
}

// pocketRecordingSeconds requires a mono PCM16 WAV file at 24000 Hz that contains sound.
func pocketRecordingSeconds(t *testing.T, audio []byte) float64 {
	t.Helper()
	if len(audio) < 12 || string(audio[:4]) != "RIFF" || string(audio[8:12]) != "WAVE" {
		t.Fatal("recording is not a WAV file")
	}
	header := binary.LittleEndian
	chunks := map[string][]byte{}
	for rest := audio[12:]; len(rest) >= 8; {
		size := int(header.Uint32(rest[4:]))
		if size > len(rest)-8 {
			t.Fatal("recording is truncated")
		}
		chunks[string(rest[:4])] = rest[8 : 8+size]
		rest = rest[min(len(rest), 8+size+size%2):]
	}
	layout, samples := chunks["fmt "], chunks["data"]
	if len(layout) < 16 || header.Uint16(layout) != 1 || header.Uint16(layout[2:]) != 1 || header.Uint32(layout[4:]) != 24000 || header.Uint16(layout[14:]) != 16 {
		t.Fatalf("audio layout=%v", layout)
	}
	peak := 0.0
	for offset := 0; offset+1 < len(samples); offset += 2 {
		peak = max(peak, math.Abs(float64(int16(header.Uint16(samples[offset:])))))
	}
	seconds := float64(len(samples)) / 2 / 24000
	if peak < 3000 || seconds < 10 || seconds > 60 {
		t.Fatalf("peak=%.0f seconds=%.2f", peak, seconds)
	}
	return seconds
}

// assertPocketTimeline requires ordered segments with the words of the text inside the recording.
func assertPocketTimeline(t *testing.T, document []byte, text string, seconds float64) {
	t.Helper()
	var timeline struct {
		Segments []struct {
			Content string  `json:"content"`
			Start   float64 `json:"start"`
			End     float64 `json:"end"`
		} `json:"textSegments"`
	}
	if err := json.Unmarshal(document, &timeline); err != nil || len(timeline.Segments) == 0 {
		t.Fatalf("timeline=%s error=%v", document, err)
	}
	previous := 0.0
	var spoken strings.Builder
	for _, segment := range timeline.Segments {
		if segment.Start < previous || segment.End <= segment.Start || segment.End > seconds+0.05 {
			t.Fatalf("segment=%+v previous=%.3f seconds=%.3f", segment, previous, seconds)
		}
		previous = segment.End
		spoken.WriteString(segment.Content + " ")
	}
	letters := func(value string) string {
		return strings.Map(func(character rune) rune {
			if strings.ContainsRune(" \n.,…?¿!“”«»‘’'—-", character) {
				return -1
			}
			return character
		}, value)
	}
	if letters(spoken.String()) != letters(text) {
		t.Fatalf("timeline text=%q", spoken.String())
	}
}
