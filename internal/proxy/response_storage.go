package proxy

import "errors"

const defaultOpenAIResponseStorage = true

var errInvalidResponseStorage = errors.New("store must be specified once as true or false")
var errUnsupportedResponseStorage = errors.New("store=true is supported only for OpenAI Responses text routes")

func parseResponseStorage(values []string) (*bool, error) {
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
		return nil, errInvalidResponseStorage
	}
	store := values[0] == "true"
	return &store, nil
}

func (model textModelDefinition) supportsResponseStorage() bool {
	return model.wireContract == textWireContractOpenAIResponses && model.executionLifecycle == textExecutionLifecyclePollableResource
}

func (model textModelDefinition) responseStorageOverride(store *bool) (*bool, error) {
	if model.supportsResponseStorage() {
		return store, nil
	}
	if store != nil && *store {
		return nil, errUnsupportedResponseStorage
	}
	return nil, nil
}

func (provider providerDefinition) supportsResponseStorage() bool {
	for _, model := range provider.textModels {
		if model.supportsResponseStorage() {
			return true
		}
	}
	return false
}

func (request chatRequestParameters) openAIResponseStorage() bool {
	if request.storeResponses != nil {
		return *request.storeResponses
	}
	if request.provider.storeResponses != nil {
		return *request.provider.storeResponses
	}
	return defaultOpenAIResponseStorage
}
