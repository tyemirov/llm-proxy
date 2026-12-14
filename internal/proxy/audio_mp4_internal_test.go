package proxy

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Eyevinn/mp4ff/mp4"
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
	fragmented, err := os.ReadFile("testdata/voice-fragmented.m4a")
	if err != nil {
		t.Fatal(err)
	}
	oversized := make([]byte, maxAudioMP4MovieBytes+1)
	binary.BigEndian.PutUint32(oversized, uint32(len(oversized)))
	copy(oversized[4:], "moof")
	field := func(data []byte, box string, offset int, value uint32) []byte {
		t.Helper()
		index := bytes.Index(data, []byte(box))
		if index < 0 {
			t.Fatalf("no %s in fixture", box)
		}
		result := bytes.Clone(data)
		binary.BigEndian.PutUint32(result[index+offset:], value)
		return result
	}
	for _, scenario := range []struct {
		name string
		data []byte
		want string
	}{
		{"truncated header", audio[:6], "invalid audio/mp4 box"},
		{"oversized fragment", oversized, "invalid audio/mp4 fragment size"},
		{"zero-sized non-media box", field(audio, "ftyp", -4, 0), "invalid audio/mp4 box"},
		{"duplicate movie", bytes.Repeat(audio, 2), "movie metadata size or count"},
		{"damaged movie", replace("mvhd", "stsd"), "invalid audio/mp4 movie metadata"},
		{"missing recording", replace("mdat", "free"), "missing file type, media or tracks"},
		{"missing offsets", replace("stco", "free"), "invalid audio/mp4 sample"},
		{"missing sizes", replace("stsz", "free"), "invalid audio/mp4 sample"},
		{"missing chunk map", replace("stsc", "free"), "invalid audio/mp4 sample"},
		{"missing timing", replace("stts", "free"), "invalid audio/mp4 sample"},
		{"chunk in header", field(audio, "stco", 12, 43), "invalid audio/mp4 sample"},
		{"last sample overruns mdat", field(audio, "stsz", 24, 72), "invalid audio/mp4 sample"},
		{"empty sample", field(audio, "stsz", 20, 0), "invalid audio/mp4 sample"},
		{"timing count", field(audio, "stts", 12, 2), "invalid audio/mp4 sample"},
		{"missing first chunk", field(audio, "stsc", 12, 2), "invalid audio/mp4 sample"},
		{"unmapped sample", field(audio, "stsc", 16, 2), "invalid audio/mp4 sample"},
		{"excess samples", field(audio, "stsc", 16, 4), "invalid audio/mp4 sample"},
		{"missing description", field(audio, "stsc", 20, 2), "invalid audio/mp4 sample"},
		{"initialization only", bytes.ReplaceAll(fragmented, []byte("moof"), []byte("free")), "invalid audio/mp4 sample"},
		{"wrong track", field(fragmented, "tfhd", 8, 2), "invalid audio/mp4 sample"},
		{"missing fragment header", bytes.Replace(fragmented, []byte("mfhd"), []byte("free"), 1), "invalid audio/mp4 sample"},
		{"missing first run", bytes.Replace(fragmented, []byte("trun"), []byte("free"), 1), "invalid audio/mp4 sample"},
		{"missing track defaults", field(fragmented, "trex", 8, 2), "invalid audio/mp4 sample"},
		{"bad default description", field(fragmented, "trex", 12, 2), "invalid audio/mp4 sample"},
		{"empty run sample", field(fragmented, "trun", 16, 0), "invalid audio/mp4 sample"},
		{"run in header", field(fragmented, "trun", 12, 115), "invalid audio/mp4 sample"},
		{"run exceeds payload", field(fragmented, "trun", 20, 42), "invalid audio/mp4 sample"},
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

func TestGeminiAudioMP4ChunkOffsets(t *testing.T) {
	// Three uniformly sized samples in two chunks, with disjoint media
	// payloads and offsets that do not fit in a 32-bit stco box.
	const start = 1 << 32
	payloads := audioMP4Payloads{{start, start + 16}, {start + 32, start + 40}}
	table := &mp4.StblBox{
		Stsd: &mp4.StsdBox{SampleCount: 1},
		Stsz: &mp4.StszBox{SampleNumber: 3, SampleUniformSize: 8},
		Stts: &mp4.SttsBox{SampleCount: []uint32{3}},
		Stsc: &mp4.StscBox{},
		Co64: &mp4.Co64Box{ChunkOffset: []uint64{start, start + 32}},
	}
	if err := table.Stsc.AddEntry(1, 2, 1); err != nil {
		t.Fatal(err)
	}
	if err := table.Stsc.AddEntry(2, 1, 1); err != nil {
		t.Fatal(err)
	}
	if !payloads.validTable(table) {
		t.Fatal("valid 64-bit chunk offsets rejected")
	}
	table.Children = []mp4.Box{mp4.CreateUnknownBox("stz2", 8, nil)}
	if payloads.validTable(table) {
		t.Fatal("accepted competing size tables")
	}
	table.Children = nil
	table.Co64.ChunkOffset[1]++
	if payloads.validTable(table) {
		t.Fatal("accepted chunk beyond the second payload")
	}
}

func TestGeminiAudioMP4CompactSampleSizes(t *testing.T) {
	// The recording has mdat before moov, so changing the table size
	// leaves the original chunk offset intact.
	audio, err := os.ReadFile("testdata/voice.m4a")
	if err != nil {
		t.Fatal(err)
	}
	file, err := mp4.DecodeFile(bytes.NewReader(audio))
	if err != nil {
		t.Fatal(err)
	}
	table := file.Moov.Traks[0].Mdia.Minf.Stbl
	index := slices.Index(table.Children, mp4.Box(table.Stsz))
	for _, test := range []struct {
		name   string
		width  byte
		sizes  []byte
		accept bool
	}{
		{"eight bit", 8, []byte{185, 41, 71}, true},
		{"sixteen bit", 16, []byte{0, 185, 0, 41, 0, 71}, true},
		{"sixteen bit overflow", 16, []byte{1, 185, 0, 41, 0, 71}, false},
		{"four bit", 4, []byte{0x12, 0x30}, true},
		{"empty second sample", 4, []byte{0x10, 0x30}, false},
		{"short table", 8, []byte{185, 41}, false},
		{"unknown field size", 6, []byte{1, 2, 3}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			payload := make([]byte, 12)
			payload[7] = test.width
			binary.BigEndian.PutUint32(payload[8:], 3)
			payload = append(payload, test.sizes...)
			table.Children[index] = mp4.CreateUnknownBox("stz2", uint64(len(payload)+8), payload)
			var recording bytes.Buffer
			if err := file.Encode(&recording); err != nil {
				t.Fatal(err)
			}
			err := validateAudioMP4(messageMedia{data: recording.Bytes(), sizeBytes: int64(recording.Len())})
			if (err == nil) != test.accept {
				t.Fatalf("error=%v, want accepted=%t", err, test.accept)
			}
		})
	}
}

func TestGeminiAudioMP4FragmentOffsets(t *testing.T) {
	// The first run starts before the explicit base. The second run
	// inherits its predecessor's end and its sample size from trex.
	payloads := audioMP4Payloads{{100, 116}}
	defaults := &mp4.MvexBox{Trexs: []*mp4.TrexBox{{TrackID: 1, DefaultSampleSize: 8}}}
	header := &mp4.TfhdBox{
		TrackID: 1, BaseDataOffset: 108, SampleDescriptionIndex: 1,
		Flags: mp4.TfhdBaseDataOffsetPresentFlag | mp4.TfhdSampleDescriptionIndexPresentFlag,
	}
	fragment := &mp4.MoofBox{Mfhd: &mp4.MfhdBox{}, Trafs: []*mp4.TrafBox{{
		Tfhd: header,
		Truns: []*mp4.TrunBox{
			{Flags: mp4.TrunDataOffsetPresentFlag, DataOffset: -8, Samples: []mp4.Sample{{}}},
			{Samples: []mp4.Sample{{}}},
		},
	}}}
	tracks := map[uint32]*audioMP4Track{1: {descriptions: 1}}
	if !payloads.validFragment(fragment, defaults, tracks) || !tracks[1].hasSamples {
		t.Fatal("rejected valid runs with inherited size and offset")
	}
	header.BaseDataOffset = ^uint64(0)
	if payloads.validFragment(fragment, defaults, tracks) {
		t.Fatal("accepted out-of-range base data offset")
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
