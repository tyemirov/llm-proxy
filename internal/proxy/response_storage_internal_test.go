package proxy

import "testing"

func TestResponsesStorageOverrideFollowsProviderScope(t *testing.T) {
	model := textModelDefinition{wireContract: textWireContractXAIResponses, executionLifecycle: textExecutionLifecycleSynchronousCompletion}
	store := false
	if override, err := model.responseStorageOverride(&store); override != nil || err != nil {
		t.Fatal("a provider-neutral opt-out changed the xAI route")
	}
	store = true
	if _, err := model.responseStorageOverride(&store); err != errUnsupportedResponseStorage {
		t.Fatal("enabled storage was accepted where the provider has no storage control")
	}
}
