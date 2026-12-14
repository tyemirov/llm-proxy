package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sort"

	"github.com/Eyevinn/mp4ff/aac"
	"github.com/Eyevinn/mp4ff/bits"
	"github.com/Eyevinn/mp4ff/mp4"
)

const (
	// Bound the metadata decoder independently of the size of the recording.
	maxAudioMP4MovieBytes = 32 << 20
	audioMP4HeaderBytes   = 8
	audioMP4ReadBytes     = 64 << 10
)

type audioMP4Range struct {
	start, end uint64
}

// The top-level scan records disjoint mdat payloads in file order, excluding
// their headers. A chunk or run must fit entirely within one payload.
type audioMP4Payloads []audioMP4Range

func (payloads audioMP4Payloads) contains(offset, size uint64) bool {
	index := sort.Search(len(payloads), func(i int) bool { return payloads[i].end > offset })
	return index < len(payloads) && offset >= payloads[index].start && size <= payloads[index].end-offset
}

// mp4ff only accepts extended sizes on mdat. Read the actual size and
// header length for every box before computing any file offsets.
func readAudioMP4Header(reader io.Reader, remaining int64) (mp4.BoxHeader, error) {
	var prefix [audioMP4HeaderBytes]byte
	if _, err := io.ReadFull(reader, prefix[:]); err != nil {
		return mp4.BoxHeader{}, err
	}
	header := mp4.BoxHeader{Name: string(prefix[4:]), Size: uint64(binary.BigEndian.Uint32(prefix[:])), Hdrlen: len(prefix)}
	switch header.Size {
	case 0:
		if header.Name == "mdat" {
			header.Size = uint64(remaining)
		}
	case 1:
		if _, err := io.ReadFull(reader, prefix[:]); err != nil {
			return mp4.BoxHeader{}, err
		}
		header.Size = binary.BigEndian.Uint64(prefix[:])
		header.Hdrlen += len(prefix)
	}
	if header.Size < uint64(header.Hdrlen) || header.Size > uint64(remaining) {
		return mp4.BoxHeader{}, io.ErrUnexpectedEOF
	}
	return header, nil
}

type audioMP4Fragment struct {
	offset int64
	header mp4.BoxHeader
}

// mp4ff expects eight-byte headers even for nested metadata. Compact a
// private, size-limited copy for the decoder. Chunk offsets and moof bases
// still refer to the original recording.
func decodeAudioMP4Metadata(ctx context.Context, reader io.Reader, header mp4.BoxHeader, offset int64, decode mp4.BoxDecoderSR) (mp4.Box, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data := make([]byte, int(header.Size)-header.Hdrlen)
	for unread := data; len(unread) > 0; {
		n, err := io.ReadFull(reader, unread[:min(len(unread), audioMP4ReadBytes)])
		if err != nil {
			return nil, err
		}
		unread = unread[n:]
	}
	data, err := compactAudioMP4Children(ctx, data, 1)
	if err != nil {
		return nil, err
	}
	header.Size = uint64(len(data)) + audioMP4HeaderBytes
	header.Hdrlen = audioMP4HeaderBytes
	return decode(header, uint64(offset), bits.NewFixedSliceReader(data))
}

func compactAudioMP4Children(ctx context.Context, data []byte, depth int) ([]byte, error) {
	if depth > mp4.MaxBoxDepth {
		return nil, mp4.ErrBoxTooDeep
	}
	out := data[:0]
	var reader bytes.Reader
	for len(data) >= audioMP4HeaderBytes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		reader.Reset(data)
		header, err := readAudioMP4Header(&reader, int64(len(data)))
		if err != nil {
			return nil, err
		}
		body := data[header.Hdrlen:header.Size]
		// Only descend into known child-box sequences. Leave opaque values,
		// QuickTime sound descriptions and codec data to mp4ff.
		prefix := len(body)
		switch header.Name {
		case "trak", "edts", "mdia", "minf", "dinf", "stbl", "mvex", "traf", "udta":
			prefix = 0
		case "stsd", "dref":
			prefix = 8 // FullBox version and flags, entry count
		case "mp4a":
			if len(body) >= 28 && binary.BigEndian.Uint16(body[8:]) == 0 {
				prefix = 28 // ISO audio sample entry
			}
		}
		if prefix < len(body) {
			children, err := compactAudioMP4Children(ctx, body[prefix:], depth+1)
			if err != nil {
				return nil, err
			}
			body = body[:prefix+len(children)]
		}
		start := len(out)
		out = append(out, data[:audioMP4HeaderBytes]...)
		out = append(out, body...)
		binary.BigEndian.PutUint32(out[start:], uint32(len(out)-start))
		data = data[header.Size:]
	}
	// Some containers allow trailing padding. The decoder applies their rules.
	return append(out, data...), nil
}

func validateAudioMP4(ctx context.Context, source io.ReaderAt, sizeBytes int64) error {
	err := scanAudioMP4(ctx, source, sizeBytes)
	// A cancelled read or interrupted table walk is not malformed media.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

func scanAudioMP4(ctx context.Context, source io.ReaderAt, sizeBytes int64) error {
	// Media can precede the movie box. Index its bounds without loading
	// audio, then decode one fragment at a time against the complete index.
	var movie *mp4.MoovBox
	var hasFileType bool
	var payloads audioMP4Payloads
	var fragments []audioMP4Fragment
	for offset := int64(0); offset < sizeBytes; {
		remaining := sizeBytes - offset
		reader := contextReader{contextValue: ctx, reader: io.NewSectionReader(source, offset, remaining)}
		header, err := readAudioMP4Header(reader, remaining)
		if err != nil {
			return fmt.Errorf("%w: invalid audio/mp4 box at offset %d", ErrInvalidChatMessages, offset)
		}
		switch header.Name {
		case "ftyp":
			hasFileType = header.Size >= uint64(header.Hdrlen)+8 && header.Size%4 == 0
		case "mdat":
			if header.Size > uint64(header.Hdrlen) {
				payloads = append(payloads, audioMP4Range{uint64(offset) + uint64(header.Hdrlen), uint64(offset) + header.Size})
			}
		case "moof":
			if header.Size > maxAudioMP4MovieBytes {
				return fmt.Errorf("%w: invalid audio/mp4 fragment size", ErrInvalidChatMessages)
			}
			fragments = append(fragments, audioMP4Fragment{offset, header})
		case "moov":
			if movie != nil || header.Size > maxAudioMP4MovieBytes {
				return fmt.Errorf("%w: invalid audio/mp4 movie metadata size or count", ErrInvalidChatMessages)
			}
			box, err := decodeAudioMP4Metadata(ctx, reader, header, offset, mp4.DecodeMoovSR)
			if err != nil {
				return fmt.Errorf("%w: invalid audio/mp4 movie metadata", ErrInvalidChatMessages)
			}
			movie = box.(*mp4.MoovBox)
		}
		offset += int64(header.Size)
	}
	if !hasFileType || len(payloads) == 0 || movie == nil || len(movie.Traks) == 0 {
		return fmt.Errorf("%w: invalid audio/mp4 recording: missing file type, media or tracks", ErrInvalidChatMessages)
	}
	if movie.Mvhd == nil || movie.Mvhd.Timescale == 0 {
		return fmt.Errorf("%w: invalid audio/mp4 movie timing", ErrInvalidChatMessages)
	}
	tracks := make(map[uint32]*audioMP4Track, len(movie.Traks))
	for _, track := range movie.Traks {
		media := track.Mdia
		if ctx.Err() != nil || track.Tkhd == nil || track.Tkhd.TrackID == 0 || tracks[track.Tkhd.TrackID] != nil ||
			media == nil || media.Hdlr == nil || media.Minf == nil || media.Minf.Stbl == nil || media.Minf.Stbl.Stsd == nil {
			return fmt.Errorf("%w: invalid audio/mp4 track metadata", ErrInvalidChatMessages)
		}
		if media.Hdlr.HandlerType == "vide" {
			return fmt.Errorf("%w: audio/mp4 contains a video track", ErrInvalidChatMessages)
		}
		if media.Hdlr.HandlerType != "soun" {
			return fmt.Errorf("%w: audio/mp4 requires audio-only tracks", ErrInvalidChatMessages)
		}
		if media.Mdhd == nil || media.Mdhd.Timescale == 0 {
			return fmt.Errorf("%w: invalid audio/mp4 media timing", ErrInvalidChatMessages)
		}
		table := media.Minf.Stbl
		descriptions := table.Stsd
		if descriptions.SampleCount == 0 {
			return fmt.Errorf("%w: invalid audio/mp4 track without a sample description", ErrInvalidChatMessages)
		}
		for _, entry := range descriptions.Children {
			if ctx.Err() != nil || !isAACSampleEntry(entry) {
				return fmt.Errorf("%w: unsupported audio/mp4 codec: expected AAC", ErrInvalidChatMessages)
			}
		}
		if !payloads.validTable(ctx, table) {
			return fmt.Errorf("%w: invalid audio/mp4 sample table", ErrInvalidChatMessages)
		}
		tracks[track.Tkhd.TrackID] = &audioMP4Track{descriptions: descriptions.SampleCount, hasSamples: len(table.Stsc.Entries) > 0}
	}
	for _, fragment := range fragments {
		start := fragment.offset + int64(fragment.header.Hdrlen)
		length := int64(fragment.header.Size) - int64(fragment.header.Hdrlen)
		reader := contextReader{contextValue: ctx, reader: io.NewSectionReader(source, start, length)}
		box, err := decodeAudioMP4Metadata(ctx, reader, fragment.header, fragment.offset, mp4.DecodeMoofSR)
		if err != nil || !payloads.validFragment(ctx, box.(*mp4.MoofBox), movie.Mvex, tracks) {
			return fmt.Errorf("%w: invalid audio/mp4 sample fragment", ErrInvalidChatMessages)
		}
	}
	for _, track := range tracks {
		if ctx.Err() != nil || !track.hasSamples {
			return fmt.Errorf("%w: invalid audio/mp4 sample table: empty track", ErrInvalidChatMessages)
		}
	}
	return nil
}

func isAACSampleEntry(entry mp4.Box) bool {
	audio, ok := entry.(*mp4.AudioSampleEntryBox)
	if !ok || audio.Type() != "mp4a" || audio.Esds == nil {
		return false
	}
	config := audio.Esds.DecConfigDescriptor
	if config == nil || config.StreamTypeValue() != mp4.StreamTypeAudio || config.ObjectType != mp4.ObjectTypeAAC || config.DecSpecificInfo == nil {
		return false
	}
	_, err := aac.DecodeAudioSpecificConfig(bytes.NewReader(config.DecSpecificInfo.DecConfig))
	return err == nil
}

type audioMP4Track struct {
	descriptions uint32
	hasSamples   bool
}

type audioMP4Sizes struct {
	count, uniform uint32
	at             func(uint32) uint32
}

// mp4ff decodes stsz but exposes the alternative stz2 as an unknown box.
// Read packed sizes in place so a 4-bit table never expands into a large slice.
func audioMP4SampleSizes(ctx context.Context, table *mp4.StblBox) *audioMP4Sizes {
	var sizes *audioMP4Sizes
	if box := table.Stsz; box != nil {
		sizes = &audioMP4Sizes{
			count: box.SampleNumber, uniform: box.SampleUniformSize,
			at: func(i uint32) uint32 { return box.SampleSize[i] },
		}
	}
	for _, child := range table.Children {
		if ctx.Err() != nil {
			return nil
		}
		box, ok := child.(*mp4.UnknownBox)
		if !ok || box.Type() != "stz2" {
			continue
		}
		payload := box.Payload()
		if sizes != nil || len(payload) < 12 {
			return nil
		}
		width := payload[7]
		count := binary.BigEndian.Uint32(payload[8:12])
		data := payload[12:]
		if uint64(len(data)) != (uint64(count)*uint64(width)+7)/8 {
			return nil
		}
		sizes = &audioMP4Sizes{count: count}
		switch width {
		case 4:
			// Each byte stores the earlier sample in its high nibble.
			sizes.at = func(i uint32) uint32 { return uint32(data[i/2] >> (4 - 4*(i%2)) & 0xf) }
		case 8:
			sizes.at = func(i uint32) uint32 { return uint32(data[i]) }
		case 16:
			sizes.at = func(i uint32) uint32 { return uint32(binary.BigEndian.Uint16(data[2*i:])) }
		default:
			return nil
		}
	}
	return sizes
}

func (payloads audioMP4Payloads) validTable(ctx context.Context, table *mp4.StblBox) bool {
	sizes := audioMP4SampleSizes(ctx, table)
	if sizes == nil || table.Stsc == nil || table.Stts == nil || (table.Stco == nil) == (table.Co64 == nil) {
		return false
	}
	var timed uint64
	for _, count := range table.Stts.SampleCount {
		if ctx.Err() != nil {
			return false
		}
		timed += uint64(count)
	}
	if timed != uint64(sizes.count) {
		return false
	}
	if table.Co64 != nil {
		return validAudioMP4Chunks(ctx, payloads, table, sizes, table.Co64.ChunkOffset)
	}
	return validAudioMP4Chunks(ctx, payloads, table, sizes, table.Stco.ChunkOffset)
}

// stsc describes runs of consecutive chunks using one-based chunk numbers.
// Empty initial tables are valid when fragments supply the track's samples.
func validAudioMP4Chunks[T uint32 | uint64](ctx context.Context, payloads audioMP4Payloads, table *mp4.StblBox, sizes *audioMP4Sizes, offsets []T) bool {
	var consumed uint32
	chunk := 1
	for index, entry := range table.Stsc.Entries {
		limit := len(offsets) + 1
		if index+1 < len(table.Stsc.Entries) {
			limit = int(table.Stsc.Entries[index+1].FirstChunk)
		}
		if int(entry.FirstChunk) != chunk || limit <= chunk || limit > len(offsets)+1 || entry.SamplesPerChunk == 0 ||
			table.Stsc.GetSampleDescriptionID(chunk) > table.Stsd.SampleCount {
			return false
		}
		for ; chunk < limit; chunk++ {
			if ctx.Err() != nil || entry.SamplesPerChunk > sizes.count-consumed {
				return false
			}
			next := consumed + entry.SamplesPerChunk
			size := uint64(sizes.uniform) * uint64(entry.SamplesPerChunk)
			if sizes.uniform == 0 {
				for i := consumed; i < next; i++ {
					if ctx.Err() != nil {
						return false
					}
					sample := sizes.at(i)
					if sample == 0 {
						return false
					}
					size += uint64(sample)
				}
			}
			if !payloads.contains(uint64(offsets[chunk-1]), size) {
				return false
			}
			consumed = next
		}
	}
	return chunk == len(offsets)+1 && consumed == sizes.count
}

func (payloads audioMP4Payloads) validFragment(ctx context.Context, fragment *mp4.MoofBox, defaults *mp4.MvexBox, tracks map[uint32]*audioMP4Track) bool {
	if defaults == nil || fragment.Mfhd == nil || len(fragment.Trafs) == 0 {
		return false
	}
	// Without an explicit base, the first traf starts at moof and each
	// subsequent traf follows the preceding track fragment's data.
	offset := fragment.StartPos
	for _, part := range fragment.Trafs {
		header := part.Tfhd
		if ctx.Err() != nil || header == nil || tracks[header.TrackID] == nil || (len(part.Truns) == 0 && !header.DurationIsEmpty()) {
			return false
		}
		track := tracks[header.TrackID]
		trex, ok := defaults.GetTrex(header.TrackID)
		if !ok {
			return false
		}
		description := trex.DefaultSampleDescriptionIndex
		if header.HasSampleDescriptionIndex() {
			description = header.SampleDescriptionIndex
		}
		if description == 0 || description > track.descriptions {
			return false
		}
		switch {
		case header.HasBaseDataOffset():
			if header.BaseDataOffset > math.MaxInt64 {
				return false
			}
			offset = header.BaseDataOffset
		case header.DefaultBaseIfMoof():
			offset = fragment.StartPos
		}
		base := offset
		defaultSize := trex.DefaultSampleSize
		if header.HasDefaultSampleSize() {
			defaultSize = header.DefaultSampleSize
		}
		for _, run := range part.Truns {
			if run.HasDataOffset() {
				// A negative result falls outside every payload after conversion.
				offset = uint64(int64(base) + int64(run.DataOffset))
			}
			// Only the byte span is needed. Avoid expanding defaults into
			// every sample in an uninterruptible pass.
			size := uint64(defaultSize) * uint64(len(run.Samples))
			if run.HasSampleSize() {
				size = 0
				for _, sample := range run.Samples {
					if ctx.Err() != nil || sample.Size == 0 {
						return false
					}
					size += uint64(sample.Size)
				}
			}
			if ctx.Err() != nil || size == 0 || header.DurationIsEmpty() || !payloads.contains(offset, size) {
				return false
			}
			track.hasSamples = true
			offset += size
		}
	}
	return true
}
