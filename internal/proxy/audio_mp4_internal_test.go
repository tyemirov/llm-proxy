package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Eyevinn/mp4ff/mp4"
)

func TestGeminiAudioMP4RequestCancellation(t *testing.T) {
	audio, err := os.ReadFile("testdata/voice-fragmented.m4a")
	if err != nil {
		t.Fatal(err)
	}
	owner := tenant{
		identifier: "narration",
		providerSettings: map[providerID]managedProviderSettings{
			providerID(ProviderNameGemini): internalManagedProviderSettings("gemini-test-key", "", ModelNameGemini38Flash, ""),
		},
	}
	assets := newTenantAssetStore(t.TempDir(), 4096, 60)
	metadata, err := assets.upload(owner, messageAudioMIMEMP4, bytes.NewReader(audio))
	if err != nil {
		t.Fatal(err)
	}
	providers := newProviderRegistry(Configuration{ProviderCatalog: internalCanonicalProviderCatalog()})
	validator := newModelValidator(providers.forTenant(owner))
	defaults := textRequestDefaults{provider: ProviderNameGemini, model: ModelNameGemini38Flash}
	for _, test := range []struct {
		name   string
		stored bool
		cause  error
		status int
	}{
		{"inline disconnect", false, context.Canceled, statusClientClosedRequest},
		{"stored disconnect", true, context.Canceled, statusClientClosedRequest},
		{"stored timeout", true, errRequestTimeoutBudgetExpired, http.StatusGatewayTimeout},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			attachment := chatMessageAttachmentPayload{Type: string(messageMediaTypeAudio), MIMEType: messageAudioMIMEMP4}
			var opened *os.File
			if test.stored {
				attachment.AssetID = &metadata.AssetID
				// Resolution rewinds the verified file just before validation.
				seek := assetSeek
				assetSeek = func(file *os.File, offset int64, whence int) (int64, error) {
					opened = file
					cancel(test.cause)
					return seek(file, offset, whence)
				}
				t.Cleanup(func() { assetSeek = seek })
			} else {
				data := base64.StdEncoding.EncodeToString(audio)
				attachment.Data = &data
				cancel(test.cause)
			}
			attachments, err := json.Marshal([]chatMessageAttachmentPayload{attachment})
			if err != nil {
				t.Fatal(err)
			}
			messages := []chatV2MessagePayload{{Role: "user", Content: "Review narration.", Attachments: attachments}}
			payload := chatV2RequestPayload{Messages: &messages, Model: ModelNameGemini38Flash}
			request, response := structuredSubmitContext(t, ctx)
			prepared, ok := chatRequestFromV2Payload(request, payload, defaults, validator, owner, assets)
			if ok {
				prepared.messages.closeMedia()
				t.Fatal("accepted an interrupted MP4 request")
			}
			if request.Writer.Status() != test.status || (test.status == http.StatusGatewayTimeout && !strings.Contains(response.Body.String(), "request_timeout")) {
				t.Fatalf("status=%d body=%s", request.Writer.Status(), response.Body.String())
			}
			if test.stored {
				if opened == nil {
					t.Fatal("asset was never opened")
				}
				if _, err := opened.Stat(); !errors.Is(err, os.ErrClosed) {
					t.Fatalf("expected closed asset, got %v", err)
				}
			}
		})
	}
}

func TestGeminiAudioMP4AssetHashCancellation(t *testing.T) {
	owner := tenant{identifier: "narration"}
	assets := newTenantAssetStore(t.TempDir(), 4096, 60)
	metadata, err := assets.upload(owner, messageAudioMIMEMP4, strings.NewReader("sample bytes"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	originalCopy := assetCopy
	t.Cleanup(func() { assetCopy = originalCopy })
	assetCopy = func(dst io.Writer, src io.Reader) (int64, error) {
		n, err := io.CopyN(dst, src, 1)
		if err != nil {
			t.Fatal(err)
		}
		cancel()
		rest, err := originalCopy(dst, src)
		if rest != 0 {
			t.Fatalf("hashed %d bytes after cancellation", rest)
		}
		return n + rest, err
	}
	if _, err := assets.resolve(ctx, owner, metadata.AssetID, metadata.MIMEType); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled checksum returned %v", err)
	}
	assetCopy = originalCopy
	reader, err := assets.resolve(t.Context(), owner, metadata.AssetID, metadata.MIMEType)
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
}

type audioMP4ReaderAtFunc func([]byte, int64) (int, error)

func (read audioMP4ReaderAtFunc) ReadAt(buffer []byte, offset int64) (int, error) {
	return read(buffer, offset)
}

func TestGeminiAudioMP4ScanCancellation(t *testing.T) {
	audio, err := os.ReadFile("testdata/voice-fragmented.m4a")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		offset int64
	}{
		{"top-level header", 0},
		{"movie header", int64(bytes.Index(audio, []byte("moov")) - 4)},
		{"first fragment payload", int64(bytes.Index(audio, []byte("moof")) + 4)},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			source := bytes.NewReader(audio)
			reader := audioMP4ReaderAtFunc(func(buffer []byte, offset int64) (int, error) {
				if ctx.Err() != nil {
					t.Fatalf("read at %d after cancellation", offset)
				}
				n, err := source.ReadAt(buffer, offset)
				if offset == test.offset {
					cancel()
				}
				return n, err
			})
			if err := validateAudioMP4(ctx, reader, int64(len(audio))); !errors.Is(err, context.Canceled) {
				t.Fatalf("interrupted scan returned %v", err)
			}
		})
	}
}

func TestGeminiAudioMP4MetadataReadBound(t *testing.T) {
	const size = maxAudioMP4MovieBytes
	header := extendedAudioMP4Header("moov", size)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	source := audioMP4ReaderAtFunc(func(data []byte, offset int64) (int, error) {
		if offset < int64(len(header)) {
			return copy(data, header[offset:]), nil
		}
		if offset != int64(len(header)) || len(data) > audioMP4ReadBytes {
			t.Fatalf("unbounded metadata read at %d for %d bytes", offset, len(data))
		}
		cancel()
		return len(data), nil
	})
	if err := validateAudioMP4(ctx, source, size); !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupted metadata read returned %v", err)
	}
}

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

func extendedAudioMP4Header(name string, size uint64) []byte {
	header := make([]byte, 16)
	binary.BigEndian.PutUint32(header, 1)
	copy(header[4:], name)
	binary.BigEndian.PutUint64(header[8:], size)
	return header
}

func TestGeminiAudioMP4ExtendedBoxes(t *testing.T) {
	audio, err := os.ReadFile("testdata/voice.m4a")
	if err != nil {
		t.Fatal(err)
	}
	fragmented, err := os.ReadFile("testdata/voice-fragmented.m4a")
	if err != nil {
		t.Fatal(err)
	}
	extend := func(data []byte, name string, parents ...string) []byte {
		t.Helper()
		data = bytes.Clone(data)
		for _, parent := range parents {
			pos := bytes.LastIndex(data, []byte(parent)) - 4
			if pos < 0 {
				t.Fatalf("missing %s", parent)
			}
			binary.BigEndian.PutUint32(data[pos:], binary.BigEndian.Uint32(data[pos:])+8)
		}
		start := bytes.LastIndex(data, []byte(name)) - 4
		if start < 0 {
			t.Fatalf("missing %s", name)
		}
		size := binary.BigEndian.Uint32(data[start:])
		return bytes.Join([][]byte{data[:start], extendedAudioMP4Header(name, uint64(size)+8), data[start+8:]}, nil)
	}
	// The last run's data offset is relative to the start of its moof.
	// Extending that header moves the media by exactly eight bytes.
	offset := fragmented[bytes.LastIndex(fragmented, []byte("trun"))+12:]
	binary.BigEndian.PutUint32(offset, binary.BigEndian.Uint32(offset)+8)
	nested := extend(audio, "mdhd", "moov", "trak", "mdia")
	nested = extend(nested, "mvhd", "moov")
	nested = extend(nested, "stsz", "moov", "trak", "mdia", "minf", "stbl")
	nested = extend(nested, "trak", "moov")
	for _, test := range []struct {
		name string
		data []byte
	}{
		{"padding", append(bytes.Clone(audio), extendedAudioMP4Header("free", 16)...)},
		{"movie", extend(audio, "moov")},
		{"relative fragment", extend(fragmented, "moof")},
		{"nested timing and sample sizes", nested},
		{"nested AAC descriptor", extend(audio, "esds", "moov", "trak", "mdia", "minf", "stbl", "stsd", "mp4a")},
		{"nested track run", extend(fragmented, "trun", "moof", "traf")},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := bytes.Clone(test.data)
			if err := validateAudioMP4(t.Context(), bytes.NewReader(test.data), int64(len(test.data))); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(test.data, original) {
				t.Fatal("validation modified the recording")
			}
		})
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
	for _, name := range []string{"moov", "moof"} {
		const size = maxAudioMP4MovieBytes + 1
		err := validateAudioMP4(t.Context(), bytes.NewReader(extendedAudioMP4Header(name, size)), size)
		if !errors.Is(err, ErrInvalidChatMessages) || !strings.Contains(err.Error(), "size") {
			t.Fatalf("oversized %s returned %v", name, err)
		}
	}
	deep := extendedAudioMP4Header("free", 16)
	for range mp4.MaxBoxDepth {
		deep = append(extendedAudioMP4Header("trak", uint64(len(deep)+16)), deep...)
	}
	deep = append(extendedAudioMP4Header("moov", uint64(len(deep)+16)), deep...)
	overrun := bytes.Clone(audio)
	copy(overrun[bytes.Index(audio, []byte("mdhd"))-4:], extendedAudioMP4Header("mdhd", uint64(len(audio))))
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
		{"truncated extended size", extendedAudioMP4Header("free", 16)[:15], "invalid audio/mp4 box"},
		{"extended size below header", extendedAudioMP4Header("free", 15), "invalid audio/mp4 box"},
		{"extended size past EOF", extendedAudioMP4Header("free", ^uint64(0)), "invalid audio/mp4 box"},
		{"empty extended file type", append(bytes.Clone(audio), extendedAudioMP4Header("ftyp", 16)...), "missing file type"},
		{"extended child past parent", overrun, "invalid audio/mp4 movie metadata"},
		{"excessive metadata nesting", deep, "invalid audio/mp4 movie metadata"},
		{"zero-sized non-media box", field(audio, "ftyp", -4, 0), "invalid audio/mp4 box"},
		{"duplicate movie", bytes.Repeat(audio, 2), "movie metadata size or count"},
		{"damaged movie", replace("mvhd", "stsd"), "invalid audio/mp4 movie metadata"},
		{"missing movie header", replace("mvhd", "free"), "invalid audio/mp4 movie timing"},
		{"zero movie timescale", field(audio, "mvhd", 16, 0), "invalid audio/mp4 movie timing"},
		{"missing media header", replace("mdhd", "free"), "invalid audio/mp4 media timing"},
		{"zero media timescale", field(audio, "mdhd", 16, 0), "invalid audio/mp4 media timing"},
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
			err := validateAudioMP4(t.Context(), bytes.NewReader(scenario.data), int64(len(scenario.data)))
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
	if !payloads.validTable(t.Context(), table) {
		t.Fatal("valid 64-bit chunk offsets rejected")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var visited int
	sizes := &audioMP4Sizes{count: 3, at: func(uint32) uint32 {
		visited++
		cancel()
		return 8
	}}
	if validAudioMP4Chunks(ctx, payloads, table, sizes, table.Co64.ChunkOffset) || visited != 1 {
		t.Fatalf("visited %d samples before cancellation", visited)
	}
	if payloads.validTable(ctx, table) {
		t.Fatal("accepted interrupted timing table")
	}
	table.Children = []mp4.Box{table.Stsz}
	if payloads.validTable(ctx, table) {
		t.Fatal("accepted interrupted size table")
	}
	table.Children = []mp4.Box{mp4.CreateUnknownBox("stz2", 8, nil)}
	if payloads.validTable(t.Context(), table) {
		t.Fatal("accepted competing size tables")
	}
	table.Children = nil
	table.Co64.ChunkOffset[1]++
	if payloads.validTable(t.Context(), table) {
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
			err := validateAudioMP4(t.Context(), bytes.NewReader(recording.Bytes()), int64(recording.Len()))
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
	if !payloads.validFragment(t.Context(), fragment, defaults, tracks) || !tracks[1].hasSamples {
		t.Fatal("rejected valid runs with inherited size and offset")
	}
	header.Flags |= mp4.TfhdDefaultSampleSizePresentFlag
	header.DefaultSampleSize = 9
	if payloads.validFragment(t.Context(), fragment, defaults, tracks) {
		t.Fatal("ignored the fragment header's sample size override")
	}
	header.DefaultSampleSize = 8
	header.BaseDataOffset = ^uint64(0)
	if payloads.validFragment(t.Context(), fragment, defaults, tracks) {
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
	dictator := accountDictatorAdapter{assets: assets, provider: ProviderNameDictator, model: ModelNameDictatorWhisperMedium, upstreamModel: ModelNameDictatorWhisperMedium}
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
