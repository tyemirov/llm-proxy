package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/tyemirov/llm-proxy/internal/constants"
)

const (
	messageMediaTypeAudio messageMediaType = "audio"
	messageMediaTypeImage messageMediaType = "image"
)

const (
	messageAudioMIMEM4A  = "audio/m4a"
	messageAudioMIMEMP4  = "audio/mp4"
	messageAudioMIMEMPEG = "audio/mpeg"
	messageAudioMIMEWAV  = "audio/wav"
	messageImageMIMEJPEG = "image/jpeg"
	messageImageMIMEPNG  = "image/png"
	messageImageMIMEWebP = "image/webp"
)

type messageMediaType string

type chatMessageAttachmentPayload struct {
	Type     string  `json:"type"`
	MIMEType string  `json:"mime_type"`
	Data     *string `json:"data,omitempty"`
	AssetID  *string `json:"asset_id,omitempty"`
}

type messageMedia struct {
	mediaType     messageMediaType
	mimeType      string
	contentSHA256 string
	sizeBytes     int64
	data          []byte
	asset         *tenantAssetReader
}

type textRouteMessageMediaContract struct {
	mimeTypes                map[messageMediaType]map[string]struct{}
	attachmentLimitTransport string
}

var geminiInteractionsMessageMediaContract = textRouteMessageMediaContract{
	attachmentLimitTransport: CatalogMediaTransportFile,
	mimeTypes: map[messageMediaType]map[string]struct{}{
		messageMediaTypeAudio: {
			messageAudioMIMEM4A:  {},
			messageAudioMIMEMP4:  {},
			messageAudioMIMEMPEG: {},
			messageAudioMIMEWAV:  {},
		},
		messageMediaTypeImage: {
			messageImageMIMEJPEG: {},
			messageImageMIMEPNG:  {},
			messageImageMIMEWebP: {},
		},
	},
}

var textRouteMessageMediaContracts = map[textRouteCapabilities]textRouteMessageMediaContract{
	{wireContract: textWireContract(CatalogProtocolSystemOne), executionLifecycle: textExecutionLifecycleSynchronousCompletion}: {
		attachmentLimitTransport: CatalogMediaTransportInline,
		mimeTypes:                map[messageMediaType]map[string]struct{}{messageMediaTypeImage: {messageImageMIMEPNG: {}, messageImageMIMEJPEG: {}}},
	},
	vertexGenerateContentRouteCapabilities: {
		attachmentLimitTransport: CatalogMediaTransportInline,
		mimeTypes: map[messageMediaType]map[string]struct{}{
			messageMediaTypeAudio: {messageAudioMIMEM4A: {}, messageAudioMIMEMPEG: {}, messageAudioMIMEWAV: {}},
			messageMediaTypeImage: {messageImageMIMEJPEG: {}, messageImageMIMEPNG: {}, messageImageMIMEWebP: {}},
		},
	},
	openAIResponsesPollableRouteCapabilities: {
		attachmentLimitTransport: CatalogMediaTransportInline,
		mimeTypes: map[messageMediaType]map[string]struct{}{
			messageMediaTypeImage: {
				messageImageMIMEJPEG: {},
				messageImageMIMEPNG:  {},
				messageImageMIMEWebP: {},
			},
		},
	},
	xaiResponsesSynchronousRouteCapabilities: {
		attachmentLimitTransport: CatalogMediaTransportInline,
		mimeTypes: map[messageMediaType]map[string]struct{}{
			messageMediaTypeImage: {
				messageImageMIMEJPEG: {},
				messageImageMIMEPNG:  {},
			},
		},
	},
	dashScopeResponsesSynchronousRouteCapabilities: {
		attachmentLimitTransport: CatalogMediaTransportInline,
		mimeTypes: map[messageMediaType]map[string]struct{}{
			messageMediaTypeImage: {
				messageImageMIMEJPEG: {},
				messageImageMIMEPNG:  {},
				messageImageMIMEWebP: {},
			},
		},
	},
	openAIChatCompletionsSynchronousRouteCapabilities: {
		attachmentLimitTransport: CatalogMediaTransportInline,
		mimeTypes: map[messageMediaType]map[string]struct{}{
			messageMediaTypeImage: {
				messageImageMIMEJPEG: {},
				messageImageMIMEPNG:  {},
				messageImageMIMEWebP: {},
			},
		},
	},
	geminiInteractionsPollableRouteCapabilities:    geminiInteractionsMessageMediaContract,
	geminiInteractionsSynchronousRouteCapabilities: geminiInteractionsMessageMediaContract,
	anthropicMessagesSynchronousRouteCapabilities: {
		attachmentLimitTransport: CatalogMediaTransportInline,
		mimeTypes: map[messageMediaType]map[string]struct{}{
			messageMediaTypeImage: {
				messageImageMIMEJPEG: {},
				messageImageMIMEPNG:  {},
				messageImageMIMEWebP: {},
			},
		},
	},
}

// Fold only bare ASCII types. Parameter values can be case-sensitive.
func canonicalMediaDeclaration(value string) string {
	for _, character := range value {
		if character == ';' || character > unicode.MaxASCII {
			return value
		}
	}
	return strings.ToLower(value)
}

func newMessageMedia(ctx context.Context, payload chatMessageAttachmentPayload, requestTenant tenant, assetStore *tenantAssetStore) (messageMedia, error) {
	mediaType := messageMediaType(payload.Type)
	if !supportedMessageMediaTypeMIME(mediaType, payload.MIMEType) {
		if mediaType != messageMediaTypeImage && mediaType != messageMediaTypeAudio {
			return messageMedia{}, fmt.Errorf("%w: unsupported attachment type=%q", ErrInvalidChatMessages, payload.Type)
		}
		return messageMedia{}, fmt.Errorf("%w: unsupported %s MIME type=%q", ErrInvalidChatMessages, mediaType, payload.MIMEType)
	}
	if (payload.Data == nil) == (payload.AssetID == nil) {
		return messageMedia{}, fmt.Errorf("%w: attachment requires exactly one of data or asset_id", ErrInvalidChatMessages)
	}
	if payload.Data != nil {
		data, dataError := decodeMessageMedia(*payload.Data)
		if dataError != nil {
			return messageMedia{}, dataError
		}
		return inlineMessageMedia(mediaType, payload.MIMEType, data), nil
	}
	assetID := strings.TrimSpace(*payload.AssetID)
	if assetID != *payload.AssetID {
		return messageMedia{}, fmt.Errorf("%w: asset_id is not canonical", ErrInvalidChatMessages)
	}
	asset, assetError := assetStore.resolve(ctx, requestTenant, assetID, payload.MIMEType)
	if assetError != nil {
		return messageMedia{}, assetError
	}
	if asset.metadata.HiggsOrigin != nil {
		if err := asset.Close(); err != nil {
			return messageMedia{}, errAssetStore
		}
		return messageMedia{}, errAssetNotFound
	}
	return messageMedia{mediaType: mediaType, mimeType: payload.MIMEType, contentSHA256: asset.metadata.ContentSHA256, sizeBytes: asset.metadata.SizeBytes, asset: asset}, nil
}

func inlineMessageMedia(mediaType messageMediaType, mimeType string, data []byte) messageMedia {
	digest := sha256.Sum256(data)
	return messageMedia{mediaType: mediaType, mimeType: mimeType, contentSHA256: hex.EncodeToString(digest[:]), sizeBytes: int64(len(data)), data: data}
}

func supportedMessageMediaTypeMIME(mediaType messageMediaType, mimeType string) bool {
	switch mediaType {
	case messageMediaTypeImage:
		return mimeType == messageImageMIMEJPEG || mimeType == messageImageMIMEPNG || mimeType == messageImageMIMEWebP
	case messageMediaTypeAudio:
		return mimeType == messageAudioMIMEM4A || mimeType == messageAudioMIMEMP4 || mimeType == messageAudioMIMEMPEG || mimeType == messageAudioMIMEWAV
	default:
		return false
	}
}

func supportedMessageMediaMIME(mimeType string) bool {
	return supportedMessageMediaTypeMIME(messageMediaTypeImage, mimeType) || supportedMessageMediaTypeMIME(messageMediaTypeAudio, mimeType)
}

func (media *messageMedia) readerAt() io.ReaderAt {
	if media.asset != nil {
		return media.asset.file
	}
	return bytes.NewReader(media.data)
}

func (media *messageMedia) reader() (io.Reader, error) {
	if media.asset == nil {
		return bytes.NewReader(media.data), nil
	}
	if _, seekError := media.asset.file.Seek(0, io.SeekStart); seekError != nil {
		return nil, fmt.Errorf("%w: open attachment", errAssetStore)
	}
	return media.asset.file, nil
}

func (media *messageMedia) close() error {
	if media.asset == nil {
		return nil
	}
	return media.asset.Close()
}

func (messages chatMessages) closeMedia() {
	for messageIndex := range messages {
		for attachmentIndex := range messages[messageIndex].attachments {
			_ = messages[messageIndex].attachments[attachmentIndex].close()
		}
	}
}

func (media *messageMedia) bytes() ([]byte, error) {
	if media.asset == nil {
		return media.data, nil
	}
	reader, readerError := media.reader()
	if readerError != nil {
		return nil, readerError
	}
	data, readError := io.ReadAll(io.LimitReader(reader, media.sizeBytes+1))
	if readError != nil || int64(len(data)) != media.sizeBytes {
		return nil, fmt.Errorf("%w: read attachment", errAssetStore)
	}
	return data, nil
}

func decodeMessageMedia(rawData string) ([]byte, error) {
	if rawData == constants.EmptyString {
		return nil, fmt.Errorf("%w: attachment data is empty", ErrInvalidChatMessages)
	}
	// Strict padded decoding accepts only canonical text except line breaks, which the decoder skips.
	decodedData, decodeError := base64.StdEncoding.Strict().DecodeString(rawData)
	if decodeError != nil || len(decodedData) == 0 || strings.ContainsAny(rawData, "\r\n") {
		return nil, fmt.Errorf("%w: attachment data is not canonical base64", ErrInvalidChatMessages)
	}
	return decodedData, nil
}

func textRouteSupportsMessageMedia(routeCapabilities textRouteCapabilities, mediaInput messageMediaType) bool {
	_, supported := textRouteMessageMediaContracts[routeCapabilities].mimeTypes[mediaInput]
	return supported
}

func textRouteSupportsMessageMediaMIME(routeCapabilities textRouteCapabilities, mediaInput messageMediaType, mimeType string) bool {
	_, supported := textRouteMessageMediaContracts[routeCapabilities].mimeTypes[mediaInput][mimeType]
	return supported
}

func textRouteMessageMediaLimitTransport(routeCapabilities textRouteCapabilities) string {
	return textRouteMessageMediaContracts[routeCapabilities].attachmentLimitTransport
}

func validateMessageMediaForResolvedTextRoute(ctx context.Context, provider providerDefinition, model textModelDefinition, messages chatMessages) error {
	routeCapabilities := textRouteCapabilities{wireContract: model.wireContract, executionLifecycle: model.executionLifecycle}
	for _, message := range messages {
		for _, attachment := range message.attachments {
			if !model.supportsMediaInput(attachment.mediaType) || !textRouteSupportsMessageMediaMIME(routeCapabilities, attachment.mediaType, attachment.mimeType) || (attachment.mediaType == messageMediaTypeImage && len(model.imageMIMETypes) > 0 && !slices.Contains(model.imageMIMETypes, attachment.mimeType)) {
				return fmt.Errorf(
					"%w: provider=%s model=%s capability=media_input type=%s mime_type=%s",
					ErrUnsupportedCapability,
					provider.identifier.string(),
					model.string(),
					attachment.mediaType,
					attachment.mimeType,
				)
			}
			if err := validateImageDimensions(model, attachment); err != nil {
				return err
			}
			if attachment.mimeType == messageAudioMIMEMP4 {
				if err := validateAudioMP4(ctx, attachment.readerAt(), attachment.sizeBytes); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateInlineMessageMediaBeforeSerialization(model textModelDefinition, messages chatMessages) error {
	if messages.mediaCount() == 0 {
		return nil
	}
	if inlineRequestBytes, bounded := boundedCatalogMediaLimit(model.mediaLimits, CatalogMediaLimitIDInlineRequestBytes, messageMediaTypeImage); bounded && messages.base64MediaBytes() > inlineRequestBytes {
		return ErrProviderMediaLimit
	}
	for _, mediaType := range []messageMediaType{messageMediaTypeImage, messageMediaTypeAudio} {
		countLimitID := CatalogMediaLimitIDImageCount
		inlineLimitID := CatalogMediaLimitIDImageInlineBytes
		if mediaType == messageMediaTypeAudio {
			countLimitID = CatalogMediaLimitIDAudioCount
			inlineLimitID = CatalogMediaLimitIDAudioInlineBytes
		}
		if countLimit, bounded := boundedCatalogMediaLimit(model.mediaLimits, countLimitID, mediaType); bounded && messages.mediaTypeCount(mediaType) > countLimit {
			return ErrProviderMediaLimit
		}
		inlineLimit, bounded := boundedCatalogMediaLimit(model.mediaLimits, inlineLimitID, mediaType)
		if !bounded {
			continue
		}
		for _, message := range messages {
			for _, attachment := range message.attachments {
				attachmentBytes := attachment.sizeBytes
				if configuredLimit, found := catalogMediaLimit(model.mediaLimits, inlineLimitID, mediaType); found {
					switch configuredLimit.Scope {
					case CatalogMediaLimitScopeAttachmentEncodedBytes:
						attachmentBytes = ((attachment.sizeBytes + 2) / 3) * 4
					case CatalogMediaLimitScopeAttachmentDataURIBytes:
						attachmentBytes = ((attachment.sizeBytes+2)/3)*4 + int64(len("data:"+attachment.mimeType+";base64,"))
					}
				}
				if attachment.mediaType == mediaType && attachmentBytes > inlineLimit {
					return ErrProviderMediaLimit
				}
			}
		}
	}
	return nil
}

func validateInlineMessageMediaRequestLimit(model textModelDefinition, messages chatMessages, payloadBytes []byte) error {
	if messages.mediaCount() == 0 {
		return nil
	}
	if inlineRequestBytes, bounded := boundedCatalogMediaLimit(model.mediaLimits, CatalogMediaLimitIDInlineRequestBytes, messageMediaTypeImage); bounded && int64(len(payloadBytes)) > inlineRequestBytes {
		return ErrProviderMediaLimit
	}
	return nil
}
