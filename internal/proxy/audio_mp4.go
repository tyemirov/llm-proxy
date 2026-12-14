package proxy

import (
	"bytes"
	"fmt"
	"io"

	"github.com/Eyevinn/mp4ff/aac"
	"github.com/Eyevinn/mp4ff/mp4"
)

// Bound the metadata decoder independently of the size of the recording.
const maxAudioMP4MovieBytes = 32 << 20

func validateAudioMP4(attachment messageMedia) error {
	var source io.ReaderAt = bytes.NewReader(attachment.data)
	if attachment.asset != nil {
		source = attachment.asset.file
	}

	// Read only the movie metadata. The media data can precede the movie box
	// and can be much larger than the inline request limit.
	var movie *mp4.MoovBox
	var hasFileType, hasMedia bool
	for offset := int64(0); offset < attachment.sizeBytes; {
		remaining := attachment.sizeBytes - offset
		reader := io.NewSectionReader(source, offset, remaining)
		header, err := mp4.DecodeHeader(reader)
		if err != nil || header.Size > uint64(remaining) {
			return fmt.Errorf("%w: invalid audio/mp4 box at offset %d", ErrInvalidChatMessages, offset)
		}
		switch header.Name {
		case "ftyp":
			hasFileType = header.Size >= 16 && header.Size%4 == 0
		case "mdat":
			hasMedia = hasMedia || header.Size > uint64(header.Hdrlen)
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
	if !hasFileType || !hasMedia || movie == nil || len(movie.Traks) == 0 {
		return fmt.Errorf("%w: invalid audio/mp4 recording: missing file type, media or tracks", ErrInvalidChatMessages)
	}
	for _, track := range movie.Traks {
		media := track.Mdia
		if media == nil || media.Hdlr == nil || media.Minf == nil || media.Minf.Stbl == nil || media.Minf.Stbl.Stsd == nil {
			return fmt.Errorf("%w: invalid audio/mp4 track metadata", ErrInvalidChatMessages)
		}
		if media.Hdlr.HandlerType == "vide" {
			return fmt.Errorf("%w: audio/mp4 contains a video track", ErrInvalidChatMessages)
		}
		if media.Hdlr.HandlerType != "soun" {
			return fmt.Errorf("%w: audio/mp4 requires audio-only tracks", ErrInvalidChatMessages)
		}
		descriptions := media.Minf.Stbl.Stsd
		if descriptions.SampleCount == 0 {
			return fmt.Errorf("%w: invalid audio/mp4 track without a sample description", ErrInvalidChatMessages)
		}
		for _, entry := range descriptions.Children {
			if !isAACSampleEntry(entry) {
				return fmt.Errorf("%w: unsupported audio/mp4 codec: expected AAC", ErrInvalidChatMessages)
			}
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
