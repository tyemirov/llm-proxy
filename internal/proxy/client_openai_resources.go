package proxy

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// clientModelOperationParameter names the GET /v1/models query parameter that
// filters discovery records to one operation.
const clientModelOperationParameter = "operation"

// clientModelOperations lists the operations that GET /v1/models can filter.
var clientModelOperations = []string{ModelOperationText, ModelOperationDictation, ModelOperationTypedDecision}

// clientModelOperationFilter returns the requested operation, or an empty
// string when the query is empty. The boolean is false after it writes a 400.
func clientModelOperationFilter(c *gin.Context) (string, bool) {
	if c.Request.URL.RawQuery == "" {
		return "", true
	}
	query, parseError := url.ParseQuery(c.Request.URL.RawQuery)
	values, present := query[clientModelOperationParameter]
	if parseError != nil || len(query) != 1 || !present {
		writeOpenAIError(c, http.StatusBadRequest, "unsupported_parameter", "Only the operation query parameter is supported.")
		return "", false
	}
	if len(values) != 1 || !slices.Contains(clientModelOperations, values[0]) {
		writeOpenAIParameterError(c, http.StatusBadRequest, "invalid_value", clientModelOperationParameter, "Use one operation: text, dictation, or typed_decision.")
		return "", false
	}
	return values[0], true
}

type openAIModelRecord struct {
	ID           string                  `json:"id"`
	Object       string                  `json:"object"`
	Created      int64                   `json:"created"`
	OwnedBy      string                  `json:"owned_by"`
	TextOffering *PublicProviderOffering `json:"llm_proxy_text_offering,omitempty"`
}

func openAIModelsHandler(catalog *ProviderCatalog, providers *providerRegistry) gin.HandlerFunc {
	owners := map[string]string{}
	textOfferings := map[string]PublicProviderOffering{}
	for _, offering := range catalog.modelCatalog.Offerings {
		if slices.Contains(offering.Operations, ModelOperationText) {
			textOfferings[providerOfferingIdentifier(offering.Provider, offering.Model)] = publicProviderOffering(offering)
		}
	}
	for _, model := range catalog.runtimeSchema.Models {
		owners[model.ID] = model.Publisher
	}
	return func(c *gin.Context) {
		if c.Request.ContentLength != 0 || len(c.Request.TransferEncoding) > 0 {
			writeOpenAIError(c, 400, "unsupported_parameter", "A model discovery body is unsupported.")
			return
		}
		operationFilter, valid := clientModelOperationFilter(c)
		if !valid {
			return
		}
		requestTenant := authenticatedTenantFromContext(c)
		registry := providers.forTenant(requestTenant)
		records := []openAIModelRecord{}
		for _, provider := range catalog.runtimeSchema.Providers {
			settings := requestTenant.providerSettings[providerID(provider.ID)]
			if settings.hostedGrantID != "" && settings.hostedGrantState != hostedGrantActive {
				continue
			}
			for _, offering := range provider.Offerings {
				supported := false
				var textOffering *PublicProviderOffering
				for _, operation := range offering.Operations {
					if operationFilter != "" && operation != operationFilter {
						continue
					}
					if settings.hostedGrantID != "" && !hostedGrantOffersModel(settings.hostedOfferings, offering.Model, operation) {
						continue
					}
					switch operation {
					case ModelOperationTypedDecision:
						definition := registry.definitions[providerID(provider.ID)]
						model := definition.typedDecisionModels[offering.Model]
						resolved, found := definition.resolvedTransport(model.transportIdentifier)
						supported = supported || (found && resolved.credentialFor(endpointKindText) != "")
					case ModelOperationText:
						_, _, err := registry.resolveTextRequest(provider.ID, offering.Model, "", "", false)
						supported = supported || err == nil
						if err == nil {
							projection := textOfferings[providerOfferingIdentifier(provider.ID, offering.Model)]
							textOffering = &projection
						}
					case ModelOperationDictation:
						_, _, err := registry.resolveDictationRequest(provider.ID, offering.Model, "", "")
						supported = supported || err == nil
					}
				}
				if supported {
					identifier := provider.ID + "/" + offering.Model
					for _, operation := range offering.Operations {
						if operation == ModelOperationTypedDecision {
							identifier = offering.Model
						}
					}
					records = append(records, openAIModelRecord{ID: identifier, Object: "model", Created: offering.Created, OwnedBy: owners[offering.Model], TextOffering: textOffering})
				}
			}
		}
		sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
		c.JSON(http.StatusOK, gin.H{"object": "list", "data": records})
	}
}
func openAITranscriptionHandler(maxBytes int64, providers *providerRegistry, coordinator *providerRouter, store *managedTenantStore, logger *zap.SugaredLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		tenant := authenticatedTenantFromContext(c)
		reject := func(status int, message string) {
			writeOpenAIError(c, status, "invalid_request", message)
			recordManagedUsageValidationFailure(store, logger, c, tenant, usageEndpointDictation, start)
		}
		if c.Request.URL.RawQuery != "" {
			reject(400, "Query parameters are unsupported.")
			return
		}
		if c.ContentType() != "multipart/form-data" {
			reject(415, "Use multipart/form-data.")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes+dictationMultipartOverheadBytes)
		if err := c.Request.ParseMultipartForm(maxBytes); err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				reject(413, "Audio exceeds its limit.")
			} else {
				reject(400, "Invalid audio form.")
			}
			return
		}
		defer c.Request.MultipartForm.RemoveAll()
		form := c.Request.MultipartForm
		for key, values := range form.Value {
			if (key != "model" && key != "response_format") || len(values) != 1 {
				reject(400, "Unsupported form fields.")
				return
			}
		}
		if len(form.File) != 1 || len(form.File["file"]) != 1 || len(form.Value["model"]) != 1 {
			reject(400, "One file and model are required.")
			return
		}
		if format := c.Request.FormValue("response_format"); format != "" && format != "json" {
			reject(400, "Only JSON transcription is supported.")
			return
		}
		provider, model, err := exactClientModel(c.Request.FormValue("model"))
		if err != nil {
			reject(400, "Use provider/model.")
			return
		}
		resolved, resolvedModel, err := newModelValidator(providers.forTenant(tenant)).ResolveDictation(provider, model, "", "")
		if err != nil || resolved.identifier.string() != provider || resolvedModel.string() != model {
			reject(400, "Invalid or unavailable transcription route.")
			return
		}
		bindRequestTelemetryRoute(c, resolved, resolvedModel)
		file, header, err := c.Request.FormFile("file")
		if err != nil {
			reject(400, "Invalid audio file.")
			return
		}
		defer file.Close()
		if header.Size == 0 || header.Size > maxBytes {
			reject(413, "Invalid audio size.")
			return
		}
		request := dictationRequestParameters{provider: resolved, model: resolvedModel, fileName: header.Filename, audioReader: contextReader{contextValue: c.Request.Context(), reader: file}}
		submitDictationRequest(c, coordinator, request, tenant, store, logger, start)
	}
}
