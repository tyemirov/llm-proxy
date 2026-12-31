package llmproxyclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
)

const mediaResourceMaximumBytes = 8 * 1024 * 1024

var mediaOperationIdentifierPattern = regexp.MustCompile(`^mop_[0-9a-f]{32}$`)

var mediaVoiceIdentifierPattern = regexp.MustCompile(`^voi_[0-9a-f]{32}$`)

// MediaOperationInput is one complete media-generation intent.
type MediaOperationInput struct {
	Capability string          `json:"capability"`
	Provider   string          `json:"provider"`
	Model      string          `json:"model,omitempty"`
	Input      json.RawMessage `json:"input"`
	Controls   json.RawMessage `json:"controls"`
}

// MediaOperation describes one durable tenant-owned generation.
type MediaOperation struct {
	OperationID         string                        `json:"operation_id"`
	PreviousOperationID string                        `json:"previous_operation_id,omitempty"`
	Capability          string                        `json:"capability"`
	Provider            string                        `json:"provider"`
	Model               string                        `json:"model,omitempty"`
	CatalogRevision     string                        `json:"catalog_revision"`
	State               string                        `json:"state"`
	CancellationState   string                        `json:"cancellation_state"`
	Outputs             []MediaOperationOutput        `json:"outputs"`
	PartialOutputs      []MediaOperationPartialOutput `json:"partial_outputs,omitempty"`
	Error               *MediaOperationError          `json:"error,omitempty"`
	Cost                MediaOperationCost            `json:"cost"`
	AcceptedAt          time.Time                     `json:"accepted_at"`
	UpdatedAt           time.Time                     `json:"updated_at"`
	DeadlineAt          time.Time                     `json:"deadline_at"`
}

// MediaOperationOutput identifies one ordered result asset.
type MediaOperationOutput struct {
	AssetID   string `json:"asset_id"`
	MIMEType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
	Ordinal   int    `json:"ordinal"`
}

// MediaOperationPartialOutput identifies a preview available before completion.
type MediaOperationPartialOutput struct {
	AssetID        string `json:"asset_id"`
	MIMEType       string `json:"mime_type"`
	SizeBytes      int64  `json:"size_bytes"`
	OutputOrdinal  int    `json:"output_ordinal"`
	PartialOrdinal int    `json:"partial_ordinal"`
}

// MediaOperationError is caller-safe terminal error evidence.
// ModerationCategories names the blocked content when the provider reports it.
type MediaOperationError struct {
	Code                 string   `json:"code"`
	ModerationCategories []string `json:"moderation_categories,omitempty"`
}

// MediaOperationCost reports exact evidence or an explicit unavailable reason.
type MediaOperationCost struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// MediaCapabilities lists tenant-available durable routes.
type MediaCapabilities struct {
	Services        []MediaCapabilityService            `json:"services"`
	CatalogRevision string                              `json:"catalog_revision"`
	Routes          []MediaCapabilityRoute              `json:"routes"`
	Resources       []llmproxycontract.ProviderResource `json:"resources"`
}

// MediaCapabilityService is one tenant-available service without model selection.
type MediaCapabilityService struct {
	Capability string            `json:"capability"`
	Provider   string            `json:"provider"`
	Controls   []json.RawMessage `json:"controls"`
	Limits     []json.RawMessage `json:"limits"`
}

// MediaCapabilityRoute is one tenant-available capability, provider, and model route.
type MediaCapabilityRoute struct {
	Capability string            `json:"capability"`
	Provider   string            `json:"provider"`
	Model      string            `json:"model"`
	Controls   []json.RawMessage `json:"controls"`
	Limits     []json.RawMessage `json:"limits"`
}

// MediaVoice is one tenant-owned public synthesis voice. CompatibleModels names
// the speech models that the tenant can use with a Dictator voice. It is nil for
// other providers.
type MediaVoice struct {
	llmproxycontract.MediaVoiceMetadata
	VoiceID           string   `json:"voice_id"`
	Provider          string   `json:"provider"`
	Mode              string   `json:"mode"`
	Language          *string  `json:"language"`
	DisplayName       string   `json:"display_name"`
	Default           bool     `json:"default"`
	SampleRates       []int    `json:"sample_rates"`
	DefaultSampleRate *int     `json:"default_sample_rate"`
	CompatibleModels  []string `json:"compatible_models,omitzero"`
}

// MediaVoiceQuery selects one provider voice page.
type MediaVoiceQuery = llmproxycontract.MediaVoiceQuery

// MediaVoicePage preserves the provider page and its opaque continuation cursor.
type MediaVoicePage struct {
	Voices     []MediaVoice `json:"voices"`
	HasMore    bool         `json:"has_more"`
	TotalCount *int         `json:"total_count"`
	NextCursor *string      `json:"next_cursor"`
}

// CreateMediaOperation validates and accepts one durable media operation.
func (client Client) CreateMediaOperation(contextValue context.Context, idempotencyKey string, input MediaOperationInput) (MediaOperation, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" || strings.TrimSpace(input.Capability) == "" || strings.TrimSpace(input.Provider) == "" || (input.Model != "" && strings.TrimSpace(input.Model) == "") || !validJSONObject(input.Input) || !validJSONObject(input.Controls) {
		return MediaOperation{}, fmt.Errorf("%w: invalid media operation", ErrInvalidClientRequest)
	}
	body, _ := json.Marshal(input)
	requestURL := client.config.mediaResourceURL(llmproxycontract.MediaOperationsPath)
	request := (&http.Request{Method: http.MethodPost, URL: &requestURL, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}).WithContext(contextValue)
	request.Header.Set(headerContentType, "application/json")
	request.Header.Set(headerAccept, "application/json")
	request.Header.Set("Authorization", "Bearer "+client.config.secret)
	request.Header.Set(llmproxycontract.HeaderIdempotencyKey, idempotencyKey)
	return client.doMediaOperation(request, http.StatusAccepted, http.StatusOK)
}

// GetMediaOperation reads one tenant-owned durable operation.
func (client Client) GetMediaOperation(contextValue context.Context, operationID string) (MediaOperation, error) {
	if !strings.HasPrefix(operationID, "mop_") {
		return MediaOperation{}, fmt.Errorf("%w: invalid media operation identifier", ErrInvalidClientRequest)
	}
	requestURL := client.config.mediaResourceURL(llmproxycontract.MediaOperationsPath + "/" + operationID)
	request := (&http.Request{Method: http.MethodGet, URL: &requestURL, Header: http.Header{}}).WithContext(contextValue)
	request.Header.Set(headerAccept, "application/json")
	request.Header.Set("Authorization", "Bearer "+client.config.secret)
	return client.doMediaOperation(request, http.StatusOK)
}

// CancelMediaOperation explicitly requests cancellation and returns the observed outcome.
func (client Client) CancelMediaOperation(contextValue context.Context, operationID string) (MediaOperation, error) {
	if !strings.HasPrefix(operationID, "mop_") {
		return MediaOperation{}, fmt.Errorf("%w: invalid media operation identifier", ErrInvalidClientRequest)
	}
	requestURL := client.config.mediaResourceURL(llmproxycontract.MediaOperationsPath + "/" + operationID + "/cancellation")
	request := (&http.Request{Method: http.MethodPut, URL: &requestURL, Header: http.Header{}}).WithContext(contextValue)
	request.Header.Set(headerAccept, "application/json")
	request.Header.Set("Authorization", "Bearer "+client.config.secret)
	return client.doMediaOperation(request, http.StatusOK)
}

// WaitMediaOperation polls status without changing cancellation authority.
func (client Client) WaitMediaOperation(contextValue context.Context, operationID string, interval time.Duration) (MediaOperation, error) {
	if interval <= 0 {
		return MediaOperation{}, fmt.Errorf("%w: invalid media operation poll interval", ErrInvalidClientRequest)
	}
	var current MediaOperation
	for {
		operation, operationError := client.GetMediaOperation(contextValue, operationID)
		if operationError != nil {
			if contextValue.Err() != nil {
				return current, contextValue.Err()
			}
			return MediaOperation{}, operationError
		}
		current = operation
		if mediaOperationTerminal(operation.State) {
			return operation, nil
		}
		timer := time.NewTimer(interval)
		select {
		case <-contextValue.Done():
			timer.Stop()
			return current, contextValue.Err()
		case <-timer.C:
		}
	}
}

// GetMediaCapabilities reads routes available to the authenticated tenant.
func (client Client) GetMediaCapabilities(contextValue context.Context) (MediaCapabilities, error) {
	requestURL := client.config.mediaResourceURL(llmproxycontract.MediaCapabilitiesPath)
	request := (&http.Request{Method: http.MethodGet, URL: &requestURL, Header: http.Header{}}).WithContext(contextValue)
	request.Header.Set(headerAccept, "application/json")
	request.Header.Set("Authorization", "Bearer "+client.config.secret)
	responseBody, responseError := client.doMediaResource(request, http.StatusOK)
	if responseError != nil {
		return MediaCapabilities{}, responseError
	}
	var capabilities MediaCapabilities
	if decodeError := decodeExactJSON(responseBody, &capabilities); decodeError != nil || capabilities.CatalogRevision == "" || capabilities.Routes == nil || !validMediaCapabilityRoutes(capabilities.Routes) || capabilities.Resources == nil || !validProviderResources(capabilities.Resources) || capabilities.Services == nil || !validMediaCapabilityServices(capabilities.Services) {
		return MediaCapabilities{}, fmt.Errorf("%w: invalid media capabilities response", ErrClientHTTPFailure)
	}
	return capabilities, nil
}

func validMediaCapabilityServices(services []MediaCapabilityService) bool {
	seen := map[string]bool{}
	for _, route := range services {
		key := route.Provider + "|" + route.Capability
		if route.Provider == "" || !validModelFreeCapability(route.Capability) || route.Controls == nil || route.Limits == nil || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

func validModelFreeCapability(capability string) bool {
	switch capability {
	case llmproxycontract.MediaCapabilityAudioAlign, llmproxycontract.MediaCapabilityAudioDictionaryCreate,
		llmproxycontract.MediaCapabilityVideoLipSync, llmproxycontract.MediaCapabilityVideoTranslate,
		llmproxycontract.MediaCapabilityAvatarCreate, llmproxycontract.MediaCapabilityAvatarVideoGenerate:
		return true
	default:
		return false
	}
}

func validProviderResources(resources []llmproxycontract.ProviderResource) bool {
	seen := map[llmproxycontract.ProviderResource]bool{}
	for _, resource := range resources {
		if resource.Provider == "" || !llmproxycontract.ValidProviderResourceKind(resource.Kind) || seen[resource] {
			return false
		}
		seen[resource] = true
	}
	return true
}

// GetMediaVoices discovers and returns tenant-owned voices for one provider.
func (client Client) GetMediaVoices(contextValue context.Context, query MediaVoiceQuery) (MediaVoicePage, error) {
	values, err := query.Values()
	if err != nil {
		return MediaVoicePage{}, fmt.Errorf("%w: invalid media voice query", ErrInvalidClientRequest)
	}
	requestURL := client.config.mediaResourceURL(llmproxycontract.MediaVoicesPath)
	requestURL.RawQuery = values.Encode()
	request := (&http.Request{Method: http.MethodGet, URL: &requestURL, Header: http.Header{}}).WithContext(contextValue)
	request.Header.Set(headerAccept, "application/json")
	request.Header.Set("Authorization", "Bearer "+client.config.secret)
	body, err := client.doMediaResource(request, http.StatusOK)
	if err != nil {
		return MediaVoicePage{}, err
	}
	var page MediaVoicePage
	var fields map[string]json.RawMessage
	if decodeExactJSON(body, &page) != nil || json.Unmarshal(body, &fields) != nil || len(fields) != 4 || string(fields["has_more"]) == "null" || page.Voices == nil || !validMediaVoices(page.Voices) || page.TotalCount != nil && *page.TotalCount < 0 || page.HasMore != (page.NextCursor != nil) || page.NextCursor != nil && strings.TrimSpace(*page.NextCursor) == "" {
		return MediaVoicePage{}, fmt.Errorf("%w: invalid media voice collection", ErrClientHTTPFailure)
	}
	seen := map[string]bool{}
	for _, voice := range page.Voices {
		if voice.Provider != query.Provider || seen[voice.VoiceID] {
			return MediaVoicePage{}, fmt.Errorf("%w: invalid media voice collection", ErrClientHTTPFailure)
		}
		seen[voice.VoiceID] = true
	}
	return page, nil
}

// GetMediaVoice reads one tenant-owned voice without provider discovery.
func (client Client) GetMediaVoice(contextValue context.Context, voiceID string) (MediaVoice, error) {
	if !mediaVoiceIdentifierPattern.MatchString(voiceID) {
		return MediaVoice{}, fmt.Errorf("%w: invalid media voice identifier", ErrInvalidClientRequest)
	}
	requestURL := client.config.mediaResourceURL(llmproxycontract.MediaVoicesPath + "/" + voiceID)
	request := (&http.Request{Method: http.MethodGet, URL: &requestURL, Header: http.Header{}}).WithContext(contextValue)
	request.Header.Set(headerAccept, "application/json")
	request.Header.Set("Authorization", "Bearer "+client.config.secret)
	responseBody, responseError := client.doMediaResource(request, http.StatusOK)
	if responseError != nil {
		return MediaVoice{}, responseError
	}
	var voice MediaVoice
	if decodeError := decodeExactJSON(responseBody, &voice); decodeError != nil || !validMediaVoice(voice) {
		return MediaVoice{}, fmt.Errorf("%w: invalid media voice response", ErrClientHTTPFailure)
	}
	return voice, nil
}

func validMediaVoices(voices []MediaVoice) bool {
	for _, voice := range voices {
		if !validMediaVoice(voice) {
			return false
		}
	}
	return true
}

func validMediaVoice(voice MediaVoice) bool {
	if !mediaVoiceIdentifierPattern.MatchString(voice.VoiceID) || voice.Provider == "" || (voice.Mode != "preset" && voice.Mode != "extracted") || (voice.Language != nil && strings.TrimSpace(*voice.Language) == "") || voice.DisplayName == "" || voice.SampleRates == nil || (len(voice.SampleRates) == 0) != (voice.DefaultSampleRate == nil) || voice.Labels == nil || voice.HighQualityBaseModelIDs == nil || voice.VerifiedLanguages == nil {
		return false
	}
	if !validMediaVoicePreview(voice.Preview, voice.VoiceID, 0) {
		return false
	}
	for _, model := range slices.Concat(voice.HighQualityBaseModelIDs, voice.CompatibleModels) {
		if strings.TrimSpace(model) == "" {
			return false
		}
	}
	for index, language := range voice.VerifiedLanguages {
		if strings.TrimSpace(language.Language) == "" || strings.TrimSpace(language.ModelID) == "" || !validMediaVoicePreview(language.Preview, voice.VoiceID, index+1) {
			return false
		}
	}
	seen := make(map[int]struct{}, len(voice.SampleRates))
	defaultFound := voice.DefaultSampleRate == nil
	for _, sampleRate := range voice.SampleRates {
		if sampleRate <= 0 {
			return false
		}
		if _, duplicate := seen[sampleRate]; duplicate {
			return false
		}
		seen[sampleRate] = struct{}{}
		defaultFound = defaultFound || voice.DefaultSampleRate != nil && sampleRate == *voice.DefaultSampleRate
	}
	return defaultFound
}

func validMediaCapabilityRoutes(routes []MediaCapabilityRoute) bool {
	for _, route := range routes {
		if route.Capability == "" || route.Provider == "" || route.Model == "" || route.Controls == nil || route.Limits == nil {
			return false
		}
	}
	return true
}

// GetAsset reads tenant-owned asset metadata.
func (client Client) GetAsset(contextValue context.Context, assetID string) (Asset, error) {
	requestURL, identifierError := client.config.assetResourceURL(assetID, "")
	if identifierError != nil {
		return Asset{}, identifierError
	}
	request := (&http.Request{Method: http.MethodGet, URL: &requestURL, Header: http.Header{}}).WithContext(contextValue)
	request.Header.Set(headerAccept, "application/json")
	request.Header.Set("Authorization", "Bearer "+client.config.secret)
	responseBody, responseError := client.doMediaResource(request, http.StatusOK)
	if responseError != nil {
		return Asset{}, responseError
	}
	var asset Asset
	if decodeError := decodeExactJSON(responseBody, &asset); decodeError != nil || !validAsset(asset) {
		return Asset{}, fmt.Errorf("%w: invalid asset response", ErrClientHTTPFailure)
	}
	return asset, nil
}

// DownloadAsset reads exact authenticated bytes and checks the advertised byte count.
func (client Client) DownloadAsset(contextValue context.Context, asset Asset) ([]byte, error) {
	if !validAsset(asset) {
		return nil, fmt.Errorf("%w: invalid asset", ErrInvalidClientRequest)
	}
	requestURL, _ := client.config.assetResourceURL(asset.AssetID, "/content")
	request := (&http.Request{Method: http.MethodGet, URL: &requestURL, Header: http.Header{}}).WithContext(contextValue)
	request.Header.Set("Authorization", "Bearer "+client.config.secret)
	response, requestError := client.httpClient.Do(request)
	if requestError != nil || response == nil || response.Body == nil {
		return nil, fmt.Errorf("%w: download asset", ErrClientHTTPFailure)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 64*1024+1))
		return nil, newHTTPFailure(response.StatusCode, body, response.Header)
	}
	data, readError := io.ReadAll(io.LimitReader(response.Body, asset.SizeBytes+1))
	if readError != nil || int64(len(data)) != asset.SizeBytes || response.Header.Get("Content-Type") != asset.MIMEType {
		return nil, fmt.Errorf("%w: invalid asset content", ErrClientHTTPFailure)
	}
	return data, nil
}

// DeleteAsset deletes one unreferenced tenant asset.
func (client Client) DeleteAsset(contextValue context.Context, assetID string) error {
	requestURL, identifierError := client.config.assetResourceURL(assetID, "")
	if identifierError != nil {
		return identifierError
	}
	request := (&http.Request{Method: http.MethodDelete, URL: &requestURL, Header: http.Header{}}).WithContext(contextValue)
	request.Header.Set("Authorization", "Bearer "+client.config.secret)
	_, responseError := client.doMediaResource(request, http.StatusNoContent)
	return responseError
}

func (client Client) doMediaOperation(request *http.Request, statuses ...int) (MediaOperation, error) {
	responseBody, responseError := client.doMediaResource(request, statuses...)
	if responseError != nil {
		return MediaOperation{}, responseError
	}
	var wire struct {
		MediaOperation
		Model json.RawMessage `json:"model"`
	}
	if err := decodeExactJSON(responseBody, &wire); err != nil {
		return MediaOperation{}, fmt.Errorf("%w: invalid media operation response", ErrClientHTTPFailure)
	}
	operation := wire.MediaOperation
	if len(wire.Model) > 0 && (json.Unmarshal(wire.Model, &operation.Model) != nil || strings.TrimSpace(operation.Model) == "") {
		return MediaOperation{}, fmt.Errorf("%w: invalid media operation model", ErrClientHTTPFailure)
	}
	if !validMediaOperation(operation) {
		return MediaOperation{}, fmt.Errorf("%w: invalid media operation response", ErrClientHTTPFailure)
	}
	return operation, nil
}

func (client Client) doMediaResource(request *http.Request, statuses ...int) ([]byte, error) {
	response, requestError := client.httpClient.Do(request)
	if requestError != nil || response == nil || response.Body == nil {
		return nil, fmt.Errorf("%w: media resource request", ErrClientHTTPFailure)
	}
	defer response.Body.Close()
	body, readError := io.ReadAll(io.LimitReader(response.Body, mediaResourceMaximumBytes+1))
	if readError != nil || len(body) > mediaResourceMaximumBytes {
		return nil, fmt.Errorf("%w: read media resource response", ErrClientHTTPFailure)
	}
	for _, status := range statuses {
		if response.StatusCode == status {
			return body, nil
		}
	}
	return nil, newHTTPFailure(response.StatusCode, body, response.Header)
}

func (config Config) mediaResourceURL(resourcePath string) url.URL {
	requestURL := *config.baseURL
	trimmedPath := strings.TrimRight(strings.TrimSpace(requestURL.Path), "/")
	trimmedPath = strings.TrimSuffix(trimmedPath, "/v2")
	requestURL.Path = trimmedPath + resourcePath
	requestURL.RawQuery = ""
	requestURL.Fragment = ""
	return requestURL
}

func (config Config) assetResourceURL(assetID string, suffix string) (url.URL, error) {
	if !assetIdentifierPattern.MatchString(assetID) {
		return url.URL{}, fmt.Errorf("%w: invalid asset identifier", ErrInvalidClientRequest)
	}
	return config.mediaResourceURL(llmproxycontract.AssetPath + "/" + assetID + suffix), nil
}

func validJSONObject(value json.RawMessage) bool {
	decoder := json.NewDecoder(bytes.NewReader(value))
	var object map[string]any
	return decoder.Decode(&object) == nil && object != nil && decoder.Decode(&struct{}{}) == io.EOF
}

func decodeExactJSON(body []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decodeError := decoder.Decode(destination); decodeError != nil {
		return decodeError
	}
	if trailingError := decoder.Decode(&struct{}{}); trailingError != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	return nil
}

func validMediaOperation(operation MediaOperation) bool {
	if operation.PreviousOperationID != "" && !mediaOperationIdentifierPattern.MatchString(operation.PreviousOperationID) {
		return false
	}
	if !strings.HasPrefix(operation.OperationID, "mop_") || operation.Capability == "" || operation.Provider == "" || operation.CatalogRevision == "" || operation.AcceptedAt.IsZero() || operation.UpdatedAt.Before(operation.AcceptedAt) || !operation.DeadlineAt.After(operation.AcceptedAt) || operation.Outputs == nil {
		return false
	}
	for index, partial := range operation.PartialOutputs {
		if !assetIdentifierPattern.MatchString(partial.AssetID) || strings.TrimSpace(partial.MIMEType) == "" || partial.SizeBytes <= 0 || partial.OutputOrdinal < 0 || partial.PartialOrdinal < 0 {
			return false
		}
		if index > 0 {
			previous := operation.PartialOutputs[index-1]
			if partial.OutputOrdinal < previous.OutputOrdinal || (partial.OutputOrdinal == previous.OutputOrdinal && partial.PartialOrdinal <= previous.PartialOrdinal) {
				return false
			}
		}
	}
	switch operation.State {
	case llmproxycontract.MediaOperationStateQueued, llmproxycontract.MediaOperationStateRunning, llmproxycontract.MediaOperationStateSucceeded, llmproxycontract.MediaOperationStateFailed, llmproxycontract.MediaOperationStateCancelled, llmproxycontract.MediaOperationStateUncertain:
		return true
	default:
		return false
	}
}

func mediaOperationTerminal(state string) bool {
	switch state {
	case llmproxycontract.MediaOperationStateSucceeded, llmproxycontract.MediaOperationStateFailed, llmproxycontract.MediaOperationStateCancelled, llmproxycontract.MediaOperationStateUncertain:
		return true
	default:
		return false
	}
}

func validAsset(asset Asset) bool {
	return assetIdentifierPattern.MatchString(asset.AssetID) && strings.TrimSpace(asset.MIMEType) != "" && asset.SizeBytes > 0 && asset.State == "available" && !asset.CreatedAt.IsZero() && asset.ExpiresAt.After(asset.CreatedAt)
}

func validMediaVoicePreview(preview *string, voiceID string, index int) bool {
	return preview == nil || *preview == llmproxycontract.MediaVoicesPath+"/"+voiceID+"/previews/"+strconv.Itoa(index)
}
