package sdkconformance_test

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyemirov/llm-proxy/internal/openapitest"
	"github.com/tyemirov/llm-proxy/pkg/llmproxysdk"
)

type fixtureBody struct {
	JSON      json.RawMessage `json:"json"`
	Text      *string         `json:"text"`
	Base64    *string         `json:"base64"`
	Multipart []fixturePart   `json:"multipart"`
}

type fixturePart struct {
	Name        string  `json:"name"`
	Filename    string  `json:"filename"`
	ContentType string  `json:"contentType"`
	Text        *string `json:"text"`
	Base64      *string `json:"base64"`
}

type fixtureExchange struct {
	Path        map[string]string `json:"path"`
	Query       map[string]string `json:"query"`
	Headers     map[string]string `json:"headers"`
	ContentType string            `json:"contentType"`
	Status      int               `json:"status"`
	Body        fixtureBody       `json:"body"`
}

func TestSDKFixturesMatchCanonicalContract(t *testing.T) {
	contract, err := openapitest.Load(filepath.Join("..", "..", "docs", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var profile struct {
		Operations map[string]struct {
			Method         string `json:"method"`
			Path           string `json:"path"`
			Authentication string `json:"authentication"`
		} `json:"operations"`
		Schemas map[string]any `json:"schemas"`
	}
	if err := json.Unmarshal(llmproxysdk.ContractJSON(), &profile); err != nil {
		t.Fatal(err)
	}
	fixtureBytes, err := os.ReadFile("fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Cases []struct {
			ID          string          `json:"id"`
			OperationID string          `json:"operationId"`
			Variant     string          `json:"variant"`
			Request     fixtureExchange `json:"request"`
			Response    fixtureExchange `json:"response"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(fixtureBytes, &document); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range document.Cases {
		t.Run(fixture.ID, func(t *testing.T) {
			operation, exists := profile.Operations[fixture.OperationID]
			if !exists {
				t.Fatalf("unknown operation %s", fixture.OperationID)
			}
			path := operation.Path
			for name, value := range fixture.Request.Path {
				path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(value))
			}
			query := url.Values{}
			for name, value := range fixture.Request.Query {
				query.Set(name, value)
			}
			requestBytes, contentType := fixtureBodyBytes(t, fixture.Request.Body, fixture.Request.ContentType)
			request := httptest.NewRequest(operation.Method, path+"?"+query.Encode(), bytes.NewReader(requestBytes))
			if contentType != "" {
				request.Header.Set("Content-Type", contentType)
			}
			for name, value := range fixture.Request.Headers {
				request.Header.Set(name, value)
			}
			if operation.Authentication == "bearer" {
				request.Header.Set("Authorization", "Bearer sdk-fixture-tenant-key")
			}
			schemaBody := requestBytes
			if request.Header.Get("Content-Encoding") == "gzip" {
				reader, err := gzip.NewReader(bytes.NewReader(requestBytes))
				if err != nil {
					t.Fatal(err)
				}
				schemaBody, err = io.ReadAll(reader)
				if err != nil {
					t.Fatal(err)
				}
				if err := reader.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if err := contract.ValidateRequest(operation.Path, operation.Method, request, schemaBody); err != nil {
				t.Errorf("fixture request: %v", err)
			}
			if fixture.Variant != "" {
				compiler := jsonschema.NewCompiler()
				resource := map[string]any{
					"$ref":       "#/components/schemas/" + fixture.Variant,
					"components": map[string]any{"schemas": profile.Schemas},
				}
				if err := compiler.AddResource("urn:llm-proxy:sdk-fixture", resource); err != nil {
					t.Fatal(err)
				}
				variantSchema, err := compiler.Compile("urn:llm-proxy:sdk-fixture")
				if err != nil {
					t.Fatal(err)
				}
				var value any
				decoder := json.NewDecoder(bytes.NewReader(requestBytes))
				decoder.UseNumber()
				if err := decoder.Decode(&value); err != nil {
					t.Fatal(err)
				}
				if err := variantSchema.Validate(value); err != nil {
					t.Errorf("fixture variant %s: %v", fixture.Variant, err)
				}
			}
			responseHeaders := http.Header{}
			for name, value := range fixture.Response.Headers {
				responseHeaders.Set(name, value)
			}
			responseBytes, _ := fixtureBodyBytes(t, fixture.Response.Body, responseHeaders.Get("Content-Type"))
			if err := contract.ValidateResponse(operation.Path, operation.Method, fixture.Response.Status, responseHeaders, responseBytes); err != nil {
				t.Errorf("fixture response: %v", err)
			}
		})
	}
}

func fixtureBodyBytes(t *testing.T, body fixtureBody, contentType string) ([]byte, string) {
	t.Helper()
	if body.JSON != nil {
		return body.JSON, contentType
	}
	if body.Text != nil {
		return []byte(*body.Text), contentType
	}
	if body.Base64 != nil {
		decoded, err := base64.StdEncoding.DecodeString(*body.Base64)
		if err != nil {
			t.Fatal(err)
		}
		return decoded, contentType
	}
	if body.Multipart != nil {
		var buffer bytes.Buffer
		writer := multipart.NewWriter(&buffer)
		for _, part := range body.Multipart {
			header := textproto.MIMEHeader{}
			disposition := `form-data; name="` + part.Name + `"`
			if part.Filename != "" {
				disposition += `; filename="` + part.Filename + `"`
			}
			header.Set("Content-Disposition", disposition)
			if part.ContentType != "" {
				header.Set("Content-Type", part.ContentType)
			}
			output, err := writer.CreatePart(header)
			if err != nil {
				t.Fatal(err)
			}
			payload, _ := fixtureBodyBytes(t, fixtureBody{Text: part.Text, Base64: part.Base64}, part.ContentType)
			if _, err := output.Write(payload); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		return buffer.Bytes(), writer.FormDataContentType()
	}
	return nil, contentType
}
