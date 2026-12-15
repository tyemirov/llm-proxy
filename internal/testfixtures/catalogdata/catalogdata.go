// Package catalogdata locates the independent protocol and shipped YAML inputs
// for both internal and external proxy tests. It has no dependency on proxy.
package catalogdata

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const (
	// ProtocolProviders and ProtocolConfig describe the fixed protocol examples.
	ProtocolProviders = "tests/testdata/protocol/providers.yml"
	ProtocolConfig    = "tests/testdata/protocol/config.yml"
	// ShippedProviders and ShippedConfig are the inputs installed with the service.
	ShippedProviders = "configs/providers.yml"
	ShippedConfig    = "configs/config.yml"
)

// These model IDs belong to fixed wire examples shared by several test packages.
const (
	DefaultModel                 = "gpt-6.2-sol"
	DefaultTranscriptionModel    = "gpt-transcribe"
	ModelNameDashScopeQwen37Plus = "qwen3.7-plus"
	ModelNameGemini36Flash       = "gemini-3.6-flash"
	ModelNameGPT56               = "gpt-5.6"
	ModelNameMiniMaxM27          = "minimax-m2.7"
	ModelNameMoonshotKimiK3      = "kimi-k3"
	ModelNameMuseSpark11         = "muse-spark-1.1"
)

// Read returns a fresh copy of a repository YAML input.
func Read(path string) ([]byte, error) {
	_, source, _, _ := runtime.Caller(0)
	return os.ReadFile(filepath.Join(filepath.Dir(source), "..", "..", "..", path))
}

// YAML loads a test input or fails the calling test.
func YAML(t testing.TB, path string) []byte {
	t.Helper()
	document, err := Read(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return document
}
