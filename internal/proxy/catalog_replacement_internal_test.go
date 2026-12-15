package proxy

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestCatalogReplacementDocument(t *testing.T) {
	document, err := yaml.Marshal(internalCanonicalProviderCatalog().Schema())
	if err != nil {
		t.Fatal(err)
	}
	document = append(document, []byte(`
model_replacements:
  - {provider: openai, operation: text, source_model: removed-test-model, target_model: gpt-6.2-astra}
`)...)
	catalog, err := ParseProviderCatalog(document)
	if err != nil {
		t.Fatal(err)
	}
	registry := newProviderRegistry(Configuration{ProviderCatalog: catalog})
	if _, _, err := registry.resolveTextModel("openai", "removed-test-model", "", "", false); err == nil {
		t.Fatal("retired caller selection resolved")
	}
	if target, changed := managedTextCutoverTarget(registry, "openai", "removed-test-model"); !changed || target != "gpt-6.2-astra" {
		t.Fatalf("saved selection maps to %q, changed=%v", target, changed)
	}
}
