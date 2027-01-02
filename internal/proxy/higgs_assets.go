package proxy

import (
	"errors"
	"strings"

	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"gorm.io/gorm"
)

// The private sidecar outlives operation references. Client-uploaded assets
// never take their provenance from user-supplied content or metadata.
type higgsAssetOrigin struct {
	Withheld     bool   `json:"withheld,omitempty"`
	Provider     string `json:"provider"`
	ConnectionID string `json:"connection_id"`
}

func (access higgsEvaluation) assetOrigin(record mediaOperationRecord) *higgsAssetOrigin {
	if origin, exists := access.retained[record.OperationID]; exists {
		return &origin
	}
	if !access.protects(record) {
		return nil
	}
	connection, _, _ := strings.Cut(record.CredentialReference, ":v")
	return &higgsAssetOrigin{Provider: record.Provider, ConnectionID: connection}
}

func (access higgsEvaluation) canReadAsset(identity tenant, origin *higgsAssetOrigin, hosted bool) bool {
	if origin == nil {
		return true
	}
	settings := identity.providerSettings[providerID(origin.Provider)]
	if origin.Withheld || origin.Provider == "" || origin.ConnectionID == "" || !access.allowed(identity.identifier.string(), hosted || settings.hostedGrantID != "") {
		return false
	}
	// The authenticated request checks its current assignment. Internal adapter
	// reads carry only the admitted tenant ID and must recheck the startup grant.
	if identity.providerSettings == nil && identity.userID == "" {
		return true
	}
	return settings.connectionID == origin.ConnectionID
}

// Only the owner's original self-managed Dictator connection may analyze
// protected audio. These two operations return text and timing data.
func (origin higgsAssetOrigin) allowsAnalysis(record mediaOperationRecord) bool {
	if origin.Withheld || origin.Provider != record.Provider || origin.ConnectionID == "" ||
		!strings.HasPrefix(record.CredentialReference, origin.ConnectionID+":v") ||
		!strings.HasPrefix(record.ExecutionBinding, CatalogProtocolDictatorSpeechV1+":") {
		return false
	}
	return record.Capability == llmproxycontract.MediaCapabilityAudioTranscribe ||
		record.Capability == llmproxycontract.MediaCapabilityAudioAlign
}

func (access higgsEvaluation) acceptsInput(record mediaOperationRecord, origin *higgsAssetOrigin, hosted bool) bool {
	return origin == nil || (access.allowed(record.TenantID, hosted) && origin.allowsAnalysis(record))
}

// Workers and expiration start after this pass. Each iteration either discovers
// a protected operation, tightens an existing restriction, or terminates. An
// input sidecar remains authoritative after the parent operation expires.
func (store *mediaOperationStore) protectRetainedHiggsOutputs(assets *tenantAssetStore) error {
	store.higgs.retained = make(map[string]higgsAssetOrigin)
	for {
		var records []mediaOperationRecord
		changed := false
		err := store.database.Select([]string{"operation_id", "parent_operation_id", "tenant_id", "provider", "model", "capability", "execution_binding", "credential_reference", "higgs_analysis"}).
			FindInBatches(&records, 128, func(db *gorm.DB, _ int) error {
				origins, err := store.higgs.classifyRetainedInputs(db, assets, records)
				if err != nil || len(origins) == 0 {
					return err
				}
				changed = true
				return assets.stampRetainedOutputs(db, origins)
			}).Error
		if err != nil || !changed {
			return err
		}
	}
}

type protectedMediaOutput struct {
	tenantID string
	origin   higgsAssetOrigin
}

func (access higgsEvaluation) classifyRetainedInputs(db *gorm.DB, assets *tenantAssetStore, records []mediaOperationRecord) (map[string]protectedMediaOutput, error) {
	ids := make([]string, 0, len(records))
	byID := make(map[string]mediaOperationRecord, len(records))
	for _, record := range records {
		if access.retained[record.OperationID].Withheld {
			continue
		}
		ids = append(ids, record.OperationID)
		byID[record.OperationID] = record
	}
	if len(ids) == 0 {
		return nil, nil
	}
	var refs []mediaOperationAssetReferenceRecord
	if err := db.Where(map[string]any{"operation_id": ids, "role": "input"}).Find(&refs).Error; err != nil {
		return nil, err
	}
	affected := make(map[string]protectedMediaOutput)
	register := func(op mediaOperationRecord, origin higgsAssetOrigin) {
		current, exists := access.retained[op.OperationID]
		if exists && (current.Withheld || current == origin) {
			return
		}
		if exists {
			origin.Withheld = true
		}
		access.retained[op.OperationID] = origin
		affected[op.OperationID] = protectedMediaOutput{op.TenantID, origin}
	}
	for _, record := range records {
		if origin := access.assetOrigin(record); origin != nil {
			register(record, *origin)
		}
		if parent, found := access.retained[record.ParentOperationID]; found {
			parent.Withheld = true
			register(record, parent)
		}
	}
	for _, ref := range refs {
		op := byID[ref.OperationID]
		if ref.TenantID != op.TenantID || !assetIdentifierPattern.MatchString(ref.AssetID) {
			return nil, errAssetStore
		}
		metadata, err := assets.readMetadata(ref.AssetID)
		if errors.Is(err, errAssetNotFound) {
			continue
		}
		if err != nil || metadata.TenantID != ref.TenantID {
			return nil, errAssetStore
		}
		if metadata.HiggsOrigin != nil {
			origin := *metadata.HiggsOrigin
			origin.Withheld = !origin.allowsAnalysis(op)
			register(op, origin)
		}
	}
	return affected, nil
}

func (assets *tenantAssetStore) stampRetainedOutputs(db *gorm.DB, changes map[string]protectedMediaOutput) error {
	ids := make([]string, 0, len(changes))
	for id := range changes {
		ids = append(ids, id)
	}
	var outputs []mediaOperationAssetReferenceRecord
	if err := db.Where(map[string]any{"operation_id": ids, "role": "output"}).Find(&outputs).Error; err != nil {
		return err
	}
	var partials []mediaOperationPartialReferenceRecord
	if err := db.Where(map[string]any{"operation_id": ids}).Find(&partials).Error; err != nil {
		return err
	}
	for _, ref := range outputs {
		if err := assets.protectRetainedHiggsOutput(changes[ref.OperationID], ref.TenantID, ref.AssetID); err != nil {
			return err
		}
	}
	for _, ref := range partials {
		if err := assets.protectRetainedHiggsOutput(changes[ref.OperationID], ref.TenantID, ref.AssetID); err != nil {
			return err
		}
	}
	return nil
}

func (assets *tenantAssetStore) protectRetainedHiggsOutput(output protectedMediaOutput, owner, id string) error {
	if output.tenantID != owner || !assetIdentifierPattern.MatchString(id) {
		return errAssetStore
	}
	metadata, err := assets.readMetadata(id)
	if errors.Is(err, errAssetNotFound) {
		return nil
	}
	if err != nil || metadata.TenantID != owner {
		return errAssetStore
	}
	if current := metadata.HiggsOrigin; current != nil {
		if current.Withheld || *current == output.origin {
			return nil
		}
		if !output.origin.Withheld {
			return errAssetStore
		}
	}
	metadata.HiggsOrigin = &output.origin
	return assets.writeMetadata(metadata)
}
