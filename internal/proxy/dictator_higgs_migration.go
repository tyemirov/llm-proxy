package proxy

import (
	"encoding/json"
	"fmt"

	dictator "github.com/tyemirov/llm-proxy/internal/dictatorspeech"
	"gorm.io/gorm"
)

const (
	retiredDictatorQwen3Model = "qwen3-tts"
	// Dictator reserved this engine value when it removed Qwen3.
	retiredDictatorQwen3Engine = dictator.SynthesisEngine(1)
)

// retiresDictatorQwen3 identifies the replacement that moves the extracted
// voices to Higgs TTS 3.
func retiresDictatorQwen3(receipt managedModelReplacementRecord) bool {
	return receipt.Provider == ProviderNameDictator && receipt.Operation == ModelOperationSpeechGeneration && receipt.SourceModel == retiredDictatorQwen3Model
}

// migrateDictatorHiggsVoices changes the private engine of each extracted voice.
// The voice identifier, the reference artifact and the transcript do not change.
// The replacement receipt in the same transaction prevents a second run.
func migrateDictatorHiggsVoices(db *gorm.DB) error {
	if !db.Migrator().HasTable(&mediaVoiceRecord{}) {
		return nil
	}
	var voices []mediaVoiceRecord
	if err := db.Select("VoiceID", "ProviderVoiceReference").Where(&mediaVoiceRecord{Provider: ProviderNameDictator, Mode: MediaVoiceModeExtracted}).Find(&voices).Error; err != nil {
		return fmt.Errorf("%w: read extracted Dictator voices: %w", errManagedTenantSchemaMigration, err)
	}
	for _, voice := range voices {
		var reference dictatorVoiceReference
		if err := decodeExactDictatorJSON([]byte(voice.ProviderVoiceReference), &reference); err != nil {
			return fmt.Errorf("%w: decode extracted Dictator voice=%s: %w", errManagedTenantSchemaMigration, voice.VoiceID, err)
		}
		if reference.Engine != retiredDictatorQwen3Engine {
			return fmt.Errorf("%w: reason=unexpected_voice_engine voice=%s engine=%d", errManagedTenantSchemaMigration, voice.VoiceID, reference.Engine)
		}
		reference.Engine = dictator.SynthesisEngine_SYNTHESIS_ENGINE_HIGGS_TTS3
		migrated, _ := json.Marshal(reference)
		if err := db.Model(&mediaVoiceRecord{}).Where(&mediaVoiceRecord{VoiceID: voice.VoiceID}).UpdateColumn("ProviderVoiceReference", string(migrated)).Error; err != nil {
			return fmt.Errorf("%w: replace engine of extracted Dictator voice=%s: %w", errManagedTenantSchemaMigration, voice.VoiceID, err)
		}
	}
	return nil
}
