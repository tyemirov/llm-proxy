// Package llmproxysdk defines the application operations shared by the LLM Proxy SDKs.
package llmproxysdk

import (
	_ "embed"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Operation identifies an OpenAPI application operation.
type Operation string

// Parameter describes a declared transport field.
type Parameter struct {
	Name     string
	Required bool
	Schema   struct{ Pattern, Type string }
}

// BodyBinding describes the body media types accepted by an operation.
type BodyBinding struct {
	Required     bool
	ContentTypes []string
	Content      struct {
		JSON struct {
			Ref string `json:"$ref"`
		} `json:"application/json"`
	}
}

// ValidateJSON checks a decoded request against the operation's named JSON schema.
func (body BodyBinding) ValidateJSON(value any) error {
	name, found := strings.CutPrefix(body.Content.JSON.Ref, "#/components/schemas/")
	if !found || name == "" {
		return errors.New("operation has no named JSON request schema")
	}
	return validateNamedSchemaValue(name, value)
}

// ResponseBinding describes a documented response.
type ResponseBinding struct {
	ContentTypes []string
	Headers      []string
}

// Binding describes the HTTP interface of an application operation.
type Binding struct {
	Method          string
	Path            string
	Authentication  string
	PathParameters  []Parameter
	QueryParameters []Parameter
	RequestHeaders  []Parameter
	Request         *BodyBinding
	Responses       map[string]ResponseBinding
}

// ResponseFor selects the declared response status or its documented default.
func (binding Binding) ResponseFor(status int) (ResponseBinding, bool) {
	response, found := binding.Responses[strconv.Itoa(status)]
	if !found {
		response, found = binding.Responses["default"]
	}
	return response, found
}

type profile struct {
	Application struct {
		Prefix string
	}
	Operations map[Operation]Binding
}

//go:embed profile.json
var profileJSON []byte

// ContractJSON returns the generated OpenAPI operation and schema profile.
func ContractJSON() json.RawMessage {
	return slices.Clone(profileJSON)
}

var loadProfile = sync.OnceValues(func() (profile, error) {
	var value profile
	err := json.Unmarshal(profileJSON, &value)
	return value, err
})

// ApplicationPrefix returns the resource mount used by the mobile application binding.
func ApplicationPrefix() (string, error) {
	value, err := loadProfile()
	return value.Application.Prefix, err
}

// Operations returns a copy of the generated operation bindings.
func Operations() (map[Operation]Binding, error) {
	value, err := loadProfile()
	if err != nil {
		return nil, err
	}
	operations := maps.Clone(value.Operations)
	for operation, binding := range operations {
		binding.PathParameters = slices.Clone(binding.PathParameters)
		binding.QueryParameters = slices.Clone(binding.QueryParameters)
		binding.RequestHeaders = slices.Clone(binding.RequestHeaders)
		if binding.Request != nil {
			body := *binding.Request
			body.ContentTypes = slices.Clone(body.ContentTypes)
			binding.Request = &body
		}
		binding.Responses = maps.Clone(binding.Responses)
		for status, response := range binding.Responses {
			response.Headers = slices.Clone(response.Headers)
			response.ContentTypes = slices.Clone(response.ContentTypes)
			binding.Responses[status] = response
		}
		operations[operation] = binding
	}
	return operations, nil
}
