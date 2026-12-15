package proxy

import "github.com/tyemirov/llm-proxy/internal/testfixtures/catalogdata"

// These identities are fixed inputs for protocol and migration tests. The
// service selects the current defaults from each configured operation.
const (
	DefaultProvider                       = ProviderNameOpenAI
	DefaultTranscriptionProvider          = ProviderNameOpenAI
	ModelNameJev1140                      = "jev-1.14.0"
	ModelNameDictatorWhisperTiny          = "whisper-tiny"
	ModelNameDictatorWhisperBase          = "whisper-base"
	ModelNameDictatorWhisperSmall         = "whisper-small"
	ModelNameDictatorWhisperMedium        = "whisper-medium"
	ModelNameDictatorWhisperLargeV3       = "whisper-large-v3"
	ModelNameDeepSeekFlash                = "deepseek-flash"
	ModelNameDeepSeekV4Pro                = "deepseek-v4-pro"
	ModelNameDashScopeQwenPlus            = "qwen-plus"
	ModelNameDashScopeQwen37Max           = "qwen3.7-max"
	ModelNameDashScopeQwen37Plus          = catalogdata.ModelNameDashScopeQwen37Plus
	ModelNameDashScopeQwen36Flash         = "qwen3.6-flash"
	ModelNameMoonshotKimiK26              = "kimi-k2.6"
	ModelNameMoonshotKimiK3               = catalogdata.ModelNameMoonshotKimiK3
	ModelNameMoonshotKimiK27Code          = "kimi-k2.7-code"
	ModelNameMoonshotKimiK27CodeHighSpeed = "kimi-k2.7-code-highspeed"
	ModelNameMiniMaxM3                    = "minimax-m3"
	ModelNameMiniMaxM27                   = catalogdata.ModelNameMiniMaxM27
	ModelNameMiniMaxM27HighSpeed          = "minimax-m2.7-highspeed"
	ModelNameMiniMaxM25                   = "minimax-m2.5"
	ModelNameMiniMaxM25HighSpeed          = "minimax-m2.5-highspeed"
	ModelNameMiniMaxM21                   = "minimax-m2.1"
	ModelNameMiniMaxM21HighSpeed          = "minimax-m2.1-highspeed"
	ModelNameMiniMaxM2                    = "minimax-m2"
	ModelNameSiliconFlowDeepSeek          = "deepseek-reasoner"
	ModelNameZAIGLM                       = "glm-5.1"
	ModelNameGemini36Flash                = catalogdata.ModelNameGemini36Flash
	ModelNameGemini38Flash                = "gemini-3.8-flash"
	ModelNameClaudeOpus48                 = "claude-opus-4-8"
	ModelNameClaudeSonnet46               = "claude-sonnet-4-6"
	ModelNameMuseSpark11                  = catalogdata.ModelNameMuseSpark11
	ModelNameMuseSpark12                  = "muse-spark-1.2"
	ModelNameGrok43                       = "grok-4.3"
	ModelNameGrok45                       = "grok-4.5"
	DefaultModel                          = catalogdata.DefaultModel
	DefaultTranscriptionModel             = catalogdata.DefaultTranscriptionModel
	ModelNameGPT4oMini                    = "gpt-4o-mini"
	ModelNameGPT4o                        = "gpt-4o"
	ModelNameGPT41                        = "gpt-4.1"
	ModelNameGPT5Mini                     = "gpt-5-mini"
	ModelNameGPT5                         = "gpt-5"
	ModelNameGPT55                        = "gpt-5.5"
	ModelNameGPT55Pro                     = "gpt-5.5-pro"
	ModelNameGPT56                        = catalogdata.ModelNameGPT56
)

// DefaultTenantDefaults returns the fixed defaults used by protocol tests.
func DefaultTenantDefaults() TenantDefaults {
	return TenantDefaults{
		Provider:              DefaultProvider,
		Model:                 DefaultModel,
		TranscriptionProvider: DefaultTranscriptionProvider,
		TranscriptionModel:    DefaultTranscriptionModel,
	}
}
