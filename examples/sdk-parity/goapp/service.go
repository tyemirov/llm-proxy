// Package goapp shows how a backend injects the official SDK from its application configuration.
package goapp

import (
	"context"
	"fmt"

	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
)

// Configuration is the llm_proxy section of the host application's config.yml.
type Configuration struct {
	BaseURL               string `yaml:"base_url"`
	Secret                string `yaml:"secret"`
	Provider              string `yaml:"provider"`
	Model                 string `yaml:"model"`
	ReasoningEffort       string `yaml:"reasoning_effort"`
	RequestTimeoutSeconds int    `yaml:"request_timeout_seconds"`
}

// TextService owns one application-configured client and its default route and budget.
type TextService struct {
	client llmproxyclient.Client
	config Configuration
}

// New validates the host configuration at startup and constructs the injected SDK client.
func New(config Configuration, transport llmproxyclient.HTTPDoer) (TextService, error) {
	if config.RequestTimeoutSeconds < 1 {
		return TextService{}, fmt.Errorf("llm_proxy request_timeout_seconds must be positive")
	}
	clientConfig, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{
		BaseURL: config.BaseURL, Secret: config.Secret, Provider: config.Provider,
	})
	if err != nil {
		return TextService{}, err
	}
	client, err := llmproxyclient.NewClient(clientConfig, transport)
	if err != nil {
		return TextService{}, err
	}
	config.Secret = ""
	return TextService{client: client, config: config}, nil
}

// Complete runs a native text request and returns its authoritative metadata.
func (service TextService) Complete(ctx context.Context, prompt string) (llmproxyclient.CompletionResult, error) {
	request := llmproxyclient.MessagesRequestInput{
		Messages: []llmproxyclient.MessageInput{{Role: "user", Content: prompt}}, Model: service.config.Model,
		RequestTimeoutSeconds: &service.config.RequestTimeoutSeconds,
	}
	if service.config.ReasoningEffort != "" {
		request.ReasoningEffort = &service.config.ReasoningEffort
	}
	validated, err := llmproxyclient.NewMessagesRequest(request)
	if err != nil {
		return llmproxyclient.CompletionResult{}, err
	}
	return service.client.PostMessagesCompletion(ctx, validated)
}
