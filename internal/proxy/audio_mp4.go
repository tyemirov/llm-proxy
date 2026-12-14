package proxy

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sort"

	"github.com/Eyevinn/mp4ff/aac"
	"github.com/Eyevinn/mp4ff/mp4"
)

// Bound the metadata decoder independently of the size of the recording.
const maxAudioMP4MovieBytes = 32 << 20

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

// mp4ff rejects size zero. For a final mdat it means the payload runs to
// EOF, so use the attachment length without rewriting any of its bytes.
func readAudioMP4Header(reader io.Reader, remaining int64) (mp4.BoxHeader, error) {
	var prefix [8]byte
	if _, err := io.ReadFull(reader, prefix[:]); err != nil {
		return mp4.BoxHeader{}, err
	}
	if string(prefix[:]) == "\x00\x00\x00\x00mdat" {
		return mp4.BoxHeader{Name: "mdat", Size: uint64(remaining), Hdrlen: len(prefix)}, nil
	}
	return mp4.DecodeHeader(io.MultiReader(bytes.NewReader(prefix[:]), reader))
}

func validateAudioMP4(attachment messageMedia) error {
	var source io.ReaderAt = bytes.NewReader(attachment.data)
	if attachment.asset != nil {
		source = attachment.asset.file
	}

	// Media can precede the movie box. Index its bounds without loading
	// audio, then decode one fragment at a time against the complete index.
	var movie *mp4.MoovBox
	var hasFileType bool
	var payloads audioMP4Payloads
	var fragments []audioMP4Range
	for offset := int64(0); offset < attachment.sizeBytes; {
		remaining := attachment.sizeBytes - offset
		reader := io.NewSectionReader(source, offset, remaining)
		header, err := readAudioMP4Header(reader, remaining)
		if err != nil || header.Size > uint64(remaining) {
			return fmt.Errorf("%w: invalid audio/mp4 box at offset %d", ErrInvalidChatMessages, offset)
		}
		switch header.Name {
		case "ftyp":
			hasFileType = header.Size >= 16 && header.Size%4 == 0
		case "mdat":
			if header.Size > uint64(header.Hdrlen) {
				payloads = append(payloads, audioMP4Range{uint64(offset) + uint64(header.Hdrlen), uint64(offset) + header.Size})
			}
		case "moof":
			if header.Size > maxAudioMP4MovieBytes {
				return fmt.Errorf("%w: invalid audio/mp4 fragment size", ErrInvalidChatMessages)
			}
			fragments = append(fragments, audioMP4Range{uint64(offset), uint64(offset) + header.Size})
		case "moov":
			if movie != nil || header.Size > maxAudioMP4MovieBytes {
				return fmt.Errorf("%w: invalid audio/mp4 movie metadata size or count", ErrInvalidChatMessages)
			}
			box, err := mp4.DecodeMoov(header, uint64(offset), reader)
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
	tracks := make(map[uint32]*audioMP4Track, len(movie.Traks))
	for _, track := range movie.Traks {
		media := track.Mdia
		if track.Tkhd == nil || track.Tkhd.TrackID == 0 || tracks[track.Tkhd.TrackID] != nil ||
			media == nil || media.Hdlr == nil || media.Minf == nil || media.Minf.Stbl == nil || media.Minf.Stbl.Stsd == nil {
			return fmt.Errorf("%w: invalid audio/mp4 track metadata", ErrInvalidChatMessages)
		}
		if media.Hdlr.HandlerType == "vide" {
			return fmt.Errorf("%w: audio/mp4 contains a video track", ErrInvalidChatMessages)
		}
		if media.Hdlr.HandlerType != "soun" {
			return fmt.Errorf("%w: audio/mp4 requires audio-only tracks", ErrInvalidChatMessages)
		}
		table := media.Minf.Stbl
		descriptions := table.Stsd
		if descriptions.SampleCount == 0 {
			return fmt.Errorf("%w: invalid audio/mp4 track without a sample description", ErrInvalidChatMessages)
		}
		for _, entry := range descriptions.Children {
			if !isAACSampleEntry(entry) {
				return fmt.Errorf("%w: unsupported audio/mp4 codec: expected AAC", ErrInvalidChatMessages)
			}
		}
		if !payloads.validTable(table) {
			return fmt.Errorf("%w: invalid audio/mp4 sample table", ErrInvalidChatMessages)
		}
		tracks[track.Tkhd.TrackID] = &audioMP4Track{descriptions: descriptions.SampleCount, hasSamples: len(table.Stsc.Entries) > 0}
	}
	for _, fragment := range fragments {
		reader := io.NewSectionReader(source, int64(fragment.start), int64(fragment.end-fragment.start))
		box, err := mp4.DecodeBox(fragment.start, reader)
		moof, ok := box.(*mp4.MoofBox)
		if err != nil || !ok || !payloads.validFragment(moof, movie.Mvex, tracks) {
			return fmt.Errorf("%w: invalid audio/mp4 sample fragment", ErrInvalidChatMessages)
		}
	}
	for _, track := range tracks {
		if !track.hasSamples {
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
func audioMP4SampleSizes(table *mp4.StblBox) *audioMP4Sizes {
	var sizes *audioMP4Sizes
	if box := table.Stsz; box != nil {
		sizes = &audioMP4Sizes{
			count: box.SampleNumber, uniform: box.SampleUniformSize,
			at: func(i uint32) uint32 { return box.SampleSize[i] },
		}
	}
	for _, child := range table.Children {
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

func (payloads audioMP4Payloads) validTable(table *mp4.StblBox) bool {
	sizes := audioMP4SampleSizes(table)
	if sizes == nil || table.Stsc == nil || table.Stts == nil || (table.Stco == nil) == (table.Co64 == nil) {
		return false
	}
	var timed uint64
	for _, count := range table.Stts.SampleCount {
		timed += uint64(count)
	}
	if timed != uint64(sizes.count) {
		return false
	}
	if table.Co64 != nil {
		return validAudioMP4Chunks(payloads, table, sizes, table.Co64.ChunkOffset)
	}
	return validAudioMP4Chunks(payloads, table, sizes, table.Stco.ChunkOffset)
}

// stsc describes runs of consecutive chunks using one-based chunk numbers.
// Empty initial tables are valid when fragments supply the track's samples.
func validAudioMP4Chunks[T uint32 | uint64](payloads audioMP4Payloads, table *mp4.StblBox, sizes *audioMP4Sizes, offsets []T) bool {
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
			if entry.SamplesPerChunk > sizes.count-consumed {
				return false
			}
			next := consumed + entry.SamplesPerChunk
			size := uint64(sizes.uniform) * uint64(entry.SamplesPerChunk)
			if sizes.uniform == 0 {
				for i := consumed; i < next; i++ {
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

func (payloads audioMP4Payloads) validFragment(fragment *mp4.MoofBox, defaults *mp4.MvexBox, tracks map[uint32]*audioMP4Track) bool {
	if defaults == nil || fragment.Mfhd == nil || len(fragment.Trafs) == 0 {
		return false
	}
	// Without an explicit base, the first traf starts at moof and each
	// subsequent traf follows the preceding track fragment's data.
	offset := fragment.StartPos
	for _, part := range fragment.Trafs {
		header := part.Tfhd
		if header == nil || tracks[header.TrackID] == nil || (len(part.Truns) == 0 && !header.DurationIsEmpty()) {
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
		for _, run := range part.Truns {
			if run.HasDataOffset() {
				// A negative result falls outside every payload after conversion.
				offset = uint64(int64(base) + int64(run.DataOffset))
			}
			run.AddSampleDefaultValues(header, trex)
			var size uint64
			for _, sample := range run.Samples {
				if sample.Size == 0 {
					return false
				}
				size += uint64(sample.Size)
			}
			if size == 0 || header.DurationIsEmpty() || !payloads.contains(offset, size) {
				return false
			}
			track.hasSamples = true
			offset += size
		}
	}
	return true
}
