package proxy

import (
	"testing"
)

func TestAssignmentManagedRoutingDefaults(t *testing.T) {
	registry := newProviderRegistry(Configuration{ProviderCatalog: internalCanonicalProviderCatalog()})
	readyOpenAI := managedProviderSettings{connectionID: "connection-openai", connectionValues: map[string]string{"api_key": "sk-ready"}, textModel: DefaultModel}
	readyDictator := managedProviderSettings{connectionID: "connection-dictator", connectionValues: map[string]string{"grpc_address": "dictator.test:443", "grpc_auth_token": "token", "grpc_tls": "true"}}
	savedDefaults := TenantDefaults{
		Provider: ProviderNameAnthropic, Model: "claude-sonnet-4-6", ReasoningEffort: "low",
		TranscriptionProvider: ProviderNameGemini, TranscriptionModel: "gemini-3.5-transcribe",
		SpeechProvider: "elevenlabs", SpeechModel: "eleven_multilingual_v2",
		SystemPrompt: "Saved prompt",
	}
	hostedOpenAI := func(offerings ...hostedGrantOffering) managedProviderSettings {
		return managedProviderSettings{hostedGrantID: "grant-openai", hostedGrantState: hostedGrantActive, hostedOfferings: offerings, textModel: DefaultModel}
	}
	for _, scenario := range []struct {
		name     string
		provider string
		settings managedProviderSettings
		current  TenantDefaults
		want     TenantDefaults
	}{
		{
			name: "ready connection sets unset text and transcription", provider: ProviderNameOpenAI, settings: readyOpenAI,
			current: TenantDefaults{SystemPrompt: "Kept prompt"},
			want:    TenantDefaults{Provider: ProviderNameOpenAI, Model: DefaultModel, TranscriptionProvider: ProviderNameOpenAI, TranscriptionModel: DefaultTranscriptionModel, SystemPrompt: "Kept prompt"},
		},
		{
			name: "saved defaults stay unchanged", provider: ProviderNameOpenAI, settings: readyOpenAI,
			current: savedDefaults, want: savedDefaults,
		},
		{
			name: "provider profile text model overrides the catalog default", provider: ProviderNameOpenAI,
			settings: managedProviderSettings{connectionValues: map[string]string{"api_key": "sk-ready"}, textModel: "gpt-6-astra"},
			want:     TenantDefaults{Provider: ProviderNameOpenAI, Model: "gpt-6-astra", TranscriptionProvider: ProviderNameOpenAI, TranscriptionModel: DefaultTranscriptionModel},
		},
		{
			name: "provider without text sets transcription and speech", provider: ProviderNameDictator, settings: readyDictator,
			want: TenantDefaults{TranscriptionProvider: ProviderNameDictator, TranscriptionModel: "whisper-base", SpeechProvider: ProviderNameDictator, SpeechModel: "silero-ru"},
		},
		{
			name: "provider without transcription or speech sets only text", provider: ProviderNameAnthropic,
			settings: managedProviderSettings{connectionValues: map[string]string{"api_key": "sk-ant"}, textModel: "claude-sonnet-4-6"},
			want:     TenantDefaults{Provider: ProviderNameAnthropic, Model: "claude-sonnet-4-6"},
		},
		{
			name: "connection without required credentials sets nothing", provider: ProviderNameOpenAI,
			settings: managedProviderSettings{connectionID: "connection-empty", textModel: DefaultModel},
			current:  TenantDefaults{SystemPrompt: "Kept prompt"}, want: TenantDefaults{SystemPrompt: "Kept prompt"},
		},
		{
			name: "grant with the text and dictation operations sets both", provider: ProviderNameOpenAI,
			settings: hostedOpenAI(hostedGrantOffering{Model: DefaultModel, Operations: []string{ModelOperationText}}, hostedGrantOffering{Model: DefaultTranscriptionModel, Operations: []string{ModelOperationDictation}}),
			want:     TenantDefaults{Provider: ProviderNameOpenAI, Model: DefaultModel, TranscriptionProvider: ProviderNameOpenAI, TranscriptionModel: DefaultTranscriptionModel},
		},
		{
			name: "grant without the profile text model skips text", provider: ProviderNameOpenAI,
			settings: hostedOpenAI(hostedGrantOffering{Model: "gpt-6-astra", Operations: []string{ModelOperationText}}, hostedGrantOffering{Model: DefaultTranscriptionModel, Operations: []string{ModelOperationDictation}}),
			want:     TenantDefaults{TranscriptionProvider: ProviderNameOpenAI, TranscriptionModel: DefaultTranscriptionModel},
		},
		{
			name: "grant without the matching operation skips the domain", provider: ProviderNameOpenAI,
			settings: hostedOpenAI(hostedGrantOffering{Model: DefaultModel, Operations: []string{ModelOperationText}}, hostedGrantOffering{Model: DefaultTranscriptionModel, Operations: []string{ModelOperationText}}),
			want:     TenantDefaults{Provider: ProviderNameOpenAI, Model: DefaultModel},
		},
		{
			name: "inactive grant sets nothing", provider: ProviderNameOpenAI,
			settings: managedProviderSettings{hostedGrantID: "grant-suspended", hostedGrantState: hostedGrantSuspended, hostedOfferings: []hostedGrantOffering{{Model: DefaultModel, Operations: []string{ModelOperationText}}}, textModel: DefaultModel},
			want:     TenantDefaults{},
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			defaults, err := assignmentManagedRoutingDefaults(registry, providerID(scenario.provider), scenario.settings, scenario.current)
			if err != nil {
				t.Fatal(err)
			}
			if defaults.value() != scenario.want {
				t.Fatalf("defaults=%+v want=%+v", defaults.value(), scenario.want)
			}
		})
	}
}
