package llmproxyapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var errIntentConflict = errors.New("idempotency key identifies another application request")

type requestBinding struct {
	ID         string `gorm:"primaryKey"`
	Intent     string
	Operation  string
	Outcome    string
	ResourceID string
}

type resourceBinding struct {
	Scope string `gorm:"primaryKey"`
	Kind  string `gorm:"primaryKey"`
	ID    string `gorm:"primaryKey"`
	Mode  string
}

// Store owns durable request and resource bindings in the application's database.
type Store struct{ database *gorm.DB }

// NewStore initializes the adapter models through the application's ORM connection.
func NewStore(database *gorm.DB) (*Store, error) {
	if database == nil {
		return nil, errors.New("missing application binding database")
	}
	if err := database.AutoMigrate(&requestBinding{}, &resourceBinding{}); err != nil {
		return nil, fmt.Errorf("initialize SDK application bindings: %w", err)
	}
	return &Store{database: database}, nil
}

func scopedKey(scope string, purpose string, value string) string {
	encoded, _ := json.Marshal([]string{scope, purpose, value})
	digest := sha256.Sum256(encoded)
	return "sdk-" + hex.EncodeToString(digest[:])
}

func (store *Store) reserve(ctx context.Context, id, operation, intent string) (requestBinding, bool, error) {
	row := requestBinding{ID: id, Operation: operation, Intent: intent, Outcome: "started"}
	var existing requestBinding
	var created bool
	err := store.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		insert := transaction.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		if insert.Error != nil {
			return insert.Error
		}
		created = insert.RowsAffected == 1
		if created {
			existing = row
			return nil
		}
		if err := transaction.Where(&requestBinding{ID: id}).Take(&existing).Error; err != nil {
			return err
		}
		if existing.Intent != intent || existing.Operation != operation {
			return errIntentConflict
		}
		return nil
	})
	return existing, created, err
}

func (store *Store) hasRequest(ctx context.Context, id string) (bool, error) {
	var binding requestBinding
	err := store.database.WithContext(ctx).Where(&requestBinding{ID: id}).Take(&binding).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (store *Store) resource(ctx context.Context, scope string, reference Reference) (resourceBinding, bool, error) {
	var binding resourceBinding
	err := store.database.WithContext(ctx).Where(&resourceBinding{Scope: scope, Kind: reference.Kind, ID: reference.ID}).Take(&binding).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return binding, false, nil
	}
	return binding, err == nil, err
}

func (store *Store) finish(ctx context.Context, scope string, attempt string, outcome string, resources []resourceBinding) error {
	return store.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		for _, resource := range resources {
			resource.Scope = scope
			if err := transaction.Clauses(clause.OnConflict{DoNothing: true}).Create(&resource).Error; err != nil {
				return err
			}
		}
		if attempt == "" {
			return nil
		}
		update := requestBinding{Outcome: outcome}
		for _, resource := range resources {
			if resource.Kind == "operation" {
				update.ResourceID = resource.ID
				break
			}
		}
		filter := requestBinding{ID: attempt}
		if outcome == "uncertain" {
			filter.Outcome = "started"
		}
		return transaction.Model(&requestBinding{}).Where(&filter).Updates(&update).Error
	})
}
