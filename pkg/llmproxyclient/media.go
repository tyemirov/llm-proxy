package llmproxyclient

import (
	"encoding/base64"
	"fmt"
	"mime"
	"regexp"
	"strings"
)

const (
	messageAttachmentTypeAudio = "audio"
	messageAttachmentTypeImage = "image"
)

// MessageAttachment carries media for validation by the API.
type MessageAttachment interface {
	clientMessageAttachment() messageAttachment
}

type messageAttachment struct {
	attachmentType string
	mimeType       string
	data           []byte
	assetID        string
}

var assetIdentifierPattern = regexp.MustCompile(`^ast_[0-9a-f]{32}$`)

func (attachment messageAttachment) clientMessageAttachment() messageAttachment {
	return messageAttachment{
		attachmentType: attachment.attachmentType,
		mimeType:       attachment.mimeType,
		data:           append([]byte(nil), attachment.data...),
		assetID:        attachment.assetID,
	}
}

// ImageAttachmentInput is unvalidated image input supplied to NewImageAttachment.
type ImageAttachmentInput struct {
	MIMEType string
	Data     []byte
}

// AudioAttachmentInput is unvalidated audio input supplied to NewAudioAttachment.
type AudioAttachmentInput struct {
	MIMEType string
	Data     []byte
}

// ImageAssetAttachmentInput is an existing tenant image asset supplied to NewImageAssetAttachment.
type ImageAssetAttachmentInput struct {
	AssetID  string
	MIMEType string
}

// AudioAssetAttachmentInput is an existing tenant audio asset supplied to NewAudioAssetAttachment.
type AudioAssetAttachmentInput struct {
	AssetID  string
	MIMEType string
}

// NewImageAttachment copies an inline image for a message.
func NewImageAttachment(input ImageAttachmentInput) (MessageAttachment, error) {
	return newMessageAttachment(messageAttachmentTypeImage, input.MIMEType, input.Data)
}

// NewAudioAttachment copies inline audio for a message.
func NewAudioAttachment(input AudioAttachmentInput) (MessageAttachment, error) {
	return newMessageAttachment(messageAttachmentTypeAudio, input.MIMEType, input.Data)
}

// NewImageAssetAttachment references a tenant image asset.
func NewImageAssetAttachment(input ImageAssetAttachmentInput) (MessageAttachment, error) {
	return newAssetMessageAttachment(messageAttachmentTypeImage, input.MIMEType, input.AssetID)
}

// NewAudioAssetAttachment references a tenant audio asset.
func NewAudioAssetAttachment(input AudioAssetAttachmentInput) (MessageAttachment, error) {
	return newAssetMessageAttachment(messageAttachmentTypeAudio, input.MIMEType, input.AssetID)
}

// Check MIME syntax only. The API decides which formats it supports.
func validMediaTypeValue(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	return err == nil && strings.Contains(mediaType, "/") && !strings.ContainsAny(value, "\r\n\x00")
}

func normalizedMediaType(value string) (string, error) {
	if !validMediaTypeValue(value) {
		return "", fmt.Errorf("%w: invalid media MIME type", ErrInvalidClientRequest)
	}
	return strings.ToLower(strings.TrimSpace(value)), nil
}

func newAssetMessageAttachment(attachmentType string, mimeType string, assetID string) (MessageAttachment, error) {
	normalized, err := normalizedMediaType(mimeType)
	if err != nil {
		return nil, err
	}
	if !assetIdentifierPattern.MatchString(assetID) {
		return nil, fmt.Errorf("%w: invalid asset_id", ErrInvalidClientRequest)
	}
	return messageAttachment{attachmentType: attachmentType, mimeType: normalized, assetID: assetID}, nil
}

func newMessageAttachment(attachmentType string, mimeType string, data []byte) (MessageAttachment, error) {
	normalized, err := normalizedMediaType(mimeType)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: %s attachment data is empty", ErrInvalidClientRequest, attachmentType)
	}
	copiedData := append([]byte(nil), data...)
	return messageAttachment{
		attachmentType: attachmentType,
		mimeType:       normalized,
		data:           copiedData,
	}, nil
}

func messageAttachmentPayload(attachments []messageAttachment) []map[string]string {
	payload := make([]map[string]string, 0, len(attachments))
	for _, attachment := range attachments {
		payloadAttachment := map[string]string{
			"type":      attachment.attachmentType,
			"mime_type": attachment.mimeType,
		}
		if attachment.assetID == "" {
			payloadAttachment["data"] = base64.StdEncoding.EncodeToString(attachment.data)
		} else {
			payloadAttachment["asset_id"] = attachment.assetID
		}
		payload = append(payload, payloadAttachment)
	}
	return payload
}
