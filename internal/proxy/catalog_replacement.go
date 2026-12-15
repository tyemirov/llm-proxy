package proxy

import (
	"fmt"
	"slices"
)

// ProviderCatalogModelReplacement is one immutable retirement in providers.yml.
// Only saved selections follow this edge. Requests always require a current ID.
type ProviderCatalogModelReplacement struct {
	Provider    string `yaml:"provider"`
	Operation   string `yaml:"operation"`
	SourceModel string `yaml:"source_model"`
	TargetModel string `yaml:"target_model"`
}

type replacementKey struct {
	provider, operation, model string
}

// Saved selectors use the same spelling rules as normal route resolution.
// Catalog declarations, receipts and usage retain their exact identifiers.
func storedReplacementKey(provider, operation, model string) replacementKey {
	return replacementKey{newProviderID(provider).string(), operation, textCutoverSourceKey(model)}.stored()
}

// Several audio capabilities share a single persisted transcription selection.
func (key replacementKey) stored() replacementKey {
	if offeringHasTranscriptionOperation(ProviderCatalogOffering{Operations: []string{key.operation}}) {
		key.operation = ModelOperationDictation
	}
	return key
}

type catalogReplacements struct {
	direct   map[replacementKey]string
	terminal map[replacementKey]string
}

func (replacements catalogReplacements) target(provider, operation, source string) (string, bool) {
	if target, found := replacements.terminal[replacementKey{provider, operation, source}.stored()]; found {
		return target, true
	}
	return source, false
}

// Resolve each edge within its exact provider and operation. Keep the original
// edges for receipts, including intermediate releases skipped by this database.
func compileCatalogReplacements(runtime ProviderCatalogSchema, catalog ModelCatalog) (catalogReplacements, error) {
	if len(runtime.ModelReplacements) == 0 {
		return catalogReplacements{}, nil
	}
	active := make(map[replacementKey]bool)
	selected := make(map[replacementKey]bool)
	for _, offering := range catalog.Offerings {
		for _, operation := range offering.Operations {
			key := replacementKey{offering.Provider, operation, offering.Model}
			active[key] = true
			selected[key.stored()] = true
		}
	}
	replacements := catalogReplacements{direct: make(map[replacementKey]string), terminal: make(map[replacementKey]string)}
	for index, entry := range runtime.ModelReplacements {
		field := fmt.Sprintf("model_replacements[%d]", index)
		for _, identifier := range []struct{ name, value string }{
			{"provider", entry.Provider}, {"operation", entry.Operation}, {"source_model", entry.SourceModel}, {"target_model", entry.TargetModel},
		} {
			if _, err := canonicalCatalogIdentifier(identifier.value, field+"."+identifier.name); err != nil {
				return catalogReplacements{}, err
			}
		}
		key := replacementKey{entry.Provider, entry.Operation, entry.SourceModel}
		if selected[key.stored()] {
			return catalogReplacements{}, fmt.Errorf("%w: field=%s reason=active_source model=%s", ErrInvalidModelCatalog, field, entry.SourceModel)
		}
		if _, duplicate := replacements.direct[key]; duplicate {
			return catalogReplacements{}, fmt.Errorf("%w: field=%s reason=duplicate_source model=%s", ErrInvalidModelCatalog, field, entry.SourceModel)
		}
		replacements.direct[key] = entry.TargetModel
	}
	for index, entry := range runtime.ModelReplacements {
		key := replacementKey{entry.Provider, entry.Operation, entry.SourceModel}
		terminal := key
		for hops := 0; !active[terminal]; hops++ {
			next, found := replacements.direct[terminal]
			if !found {
				return catalogReplacements{}, fmt.Errorf("%w: field=model_replacements[%d] provider=%s operation=%s model=%s reason=dangling_reference", ErrInvalidModelCatalog, index, key.provider, key.operation, terminal.model)
			}
			if hops >= len(replacements.direct) {
				return catalogReplacements{}, fmt.Errorf("%w: field=model_replacements[%d] reason=cycle model=%s", ErrInvalidModelCatalog, index, key.model)
			}
			terminal.model = next
		}
		if previous, found := replacements.terminal[key.stored()]; found && previous != terminal.model {
			return catalogReplacements{}, fmt.Errorf("%w: field=model_replacements[%d] reason=ambiguous_selection model=%s", ErrInvalidModelCatalog, index, key.model)
		}
		replacements.terminal[key.stored()] = terminal.model
	}
	// Older schema transitions must still work after their original targets
	// retire. Project only the runtime copy and retain the persisted document.
	for index := range runtime.ModelMigrations {
		migration := &runtime.ModelMigrations[index]
		if migration.TargetModel == migration.SourceModel {
			// Keep the original self-reference visible to migration validation.
			continue
		}
		migration.TargetModel, _ = replacements.target(migration.Provider, migration.Operation, migration.TargetModel)
		// A predecessor-only source can return to service and later retire
		// again if both histories lead to the same selection. A marked text
		// cutover rejects any later use of its source during startup.
		target, overlap := replacements.target(migration.Provider, migration.Operation, migration.SourceModel)
		if !overlap {
			continue
		}
		marked := slices.ContainsFunc(managedTextCutovers[:], func(cutover managedTextCutover) bool {
			return cutover.version == migration.ManagedSchemaVersion
		})
		if marked || target != migration.TargetModel {
			return catalogReplacements{}, fmt.Errorf("%w: field=model_migrations[%d] reason=duplicate_source model=%s", ErrInvalidModelCatalog, index, migration.SourceModel)
		}
	}
	return replacements, nil
}

func (replacements catalogReplacements) preservesUsage(record managedUsageEventRecord) bool {
	for key := range replacements.direct {
		if key.provider != record.ProviderID || key.model != record.ModelID {
			continue
		}
		switch record.Endpoint {
		case usageEndpointText, usageEndpointV2, usageEndpointMCP:
			if key.operation == ModelOperationText {
				return true
			}
		case usageEndpointSystemOne:
			if key.operation == ModelOperationTypedDecision {
				return true
			}
		case usageEndpointDictation:
			if key.stored().operation == ModelOperationDictation {
				return true
			}
		case usageEndpointMedia:
			if key.operation != ModelOperationText && key.operation != ModelOperationTypedDecision {
				return true
			}
		}
	}
	return false
}
