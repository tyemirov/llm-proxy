package main

import (
	"strings"
	"testing"
)

func TestRootCommandRejectsInvalidMediaOperationConfiguration(testingInstance *testing.T) {
	for _, testCase := range []struct {
		name          string
		serverYAML    string
		expectedError string
	}{
		{name: "removed workers", serverYAML: "  media_operation_workers: 2\n", expectedError: "media_operation_workers"},
		{name: "zero Dictator workers", serverYAML: "  dictator_media_operation_workers: 0\n", expectedError: "server.dictator_media_operation_workers must be positive"},
		{name: "removed capacity", serverYAML: "  media_operation_capacity: 32\n", expectedError: "media_operation_capacity"},
		{name: "removed tenant capacity", serverYAML: "  tenant_media_operation_capacity: 4\n", expectedError: "tenant_media_operation_capacity"},
		{name: "zero lifetime", serverYAML: "  media_operation_lifetime_seconds: 0\n", expectedError: "server.media_operation_lifetime_seconds must be positive"},
		{name: "zero claim", serverYAML: "  media_operation_claim_seconds: 0\n", expectedError: "server.media_operation_claim_seconds must be positive"},
		{name: "zero claim renewal", serverYAML: "  media_operation_claim_renewal_seconds: 0\n", expectedError: "server.media_operation_claim_renewal_seconds must be positive"},
	} {
		testingInstance.Run(testCase.name, func(testingInstance *testing.T) {
			configPath := writeTestConfig(testingInstance, testingInstance.TempDir(), "\nserver:\n"+testCase.serverYAML+completeLiteralRuntimeYAML())
			withServeProxy(testingInstance, failingServeProxy(testingInstance))
			executionError := executeRootCommand(testingInstance, "--config", configPath)
			if executionError == nil || !strings.Contains(executionError.Error(), testCase.expectedError) {
				testingInstance.Fatalf("error=%v want contains %q", executionError, testCase.expectedError)
			}
		})
	}
}
