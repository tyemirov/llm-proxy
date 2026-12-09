package proxy_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
)

func TestOpenAPIContractApplicationSDKProfile(t *testing.T) {
	root := filepath.Join("..", "..")
	schemaPath := filepath.Join(root, openapitest.CanonicalDocumentPath)
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read OpenAPI schema: %v", err)
	}
	contract, err := openapitest.Load(schemaPath)
	if err != nil {
		t.Fatalf("load OpenAPI schema: %v", err)
	}
	document, err := contract.Operations()
	if err != nil {
		t.Fatalf("read OpenAPI operations: %v", err)
	}
	var classified struct {
		Paths      map[string]map[string]yaml.Node `yaml:"paths"`
		Components struct {
			Schemas struct {
				MediaOperationRequest struct {
					OneOf []struct {
						Reference string `yaml:"$ref"`
					} `yaml:"oneOf"`
				} `yaml:"MediaOperationRequest"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(schema, &classified); err != nil {
		t.Fatalf("read SDK operation classifications: %v", err)
	}
	expected := make(map[string]openapitest.OperationKey)
	for _, operation := range document {
		node := classified.Paths[operation.Path][strings.ToLower(operation.Method)]
		var classification struct {
			ID       string `yaml:"operationId"`
			Audience string `yaml:"x-llm-proxy-sdk-audience"`
		}
		if err := node.Decode(&classification); err != nil {
			t.Fatalf("read classification for %s %s: %v", operation.Method, operation.Path, err)
		}
		switch classification.Audience {
		case "application":
			if _, duplicate := expected[classification.ID]; duplicate || classification.ID == "" {
				t.Fatalf("invalid application SDK operation ID %q", classification.ID)
			}
			expected[classification.ID] = operation
		case "management", "mcp", "runtime":
		default:
			t.Fatalf("invalid SDK audience %q for %s %s", classification.Audience, operation.Method, operation.Path)
		}
	}
	var profile struct {
		Operations    map[string]openapitest.OperationKey `json:"operations"`
		MediaVariants []string                            `json:"mediaVariants"`
		SourceDigest  string                              `json:"sha256"`
		Application   struct {
			Prefix        string `json:"prefix"`
			Authorization string `json:"authorization"`
		} `json:"application"`
	}
	if err := json.Unmarshal(llmproxysdk.ContractJSON(), &profile); err != nil {
		t.Fatalf("decode generated SDK profile: %v", err)
	}
	digest := sha256.Sum256(schema)
	if profile.SourceDigest != hex.EncodeToString(digest[:]) {
		t.Fatal("SDK profile has a stale OpenAPI source digest")
	}
	if len(expected) != 32 || !reflect.DeepEqual(profile.Operations, expected) {
		t.Fatalf("SDK profile does not exactly cover the 32 classified operations: got %d want %d", len(profile.Operations), len(expected))
	}
	var variants []string
	for _, variant := range classified.Components.Schemas.MediaOperationRequest.OneOf {
		variants = append(variants, strings.TrimPrefix(variant.Reference, "#/components/schemas/"))
	}
	sort.Strings(variants)
	if len(variants) != 17 || !reflect.DeepEqual(profile.MediaVariants, variants) {
		t.Fatalf("SDK profile does not exactly cover the declared media variants: got %q want %q", profile.MediaVariants, variants)
	}
	if profile.Application.Prefix != "/api/llm" || profile.Application.Authorization != "bearer" {
		t.Fatalf("unexpected application binding %+v", profile.Application)
	}
}
