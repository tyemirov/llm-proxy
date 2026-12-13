package tests_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const (
	unitTestWorkflowRelativePath = ".github/workflows/unit-tests.yml"
	unitTestWorkflowDefaultRef   = "master"
	unitTestWorkflowCommand      = "make test"
	unitTestWorkflowSDKCommand   = "make prepare-sdk-python"
	unitTestWorkflowCheckout     = "actions/checkout@"
	unitTestWorkflowSetupGo      = "actions/setup-go@"
)

type unitTestWorkflowStep struct {
	Uses            string            `yaml:"uses"`
	Run             string            `yaml:"run"`
	If              string            `yaml:"if"`
	ContinueOnError bool              `yaml:"continue-on-error"`
	With            map[string]string `yaml:"with"`
}

type unitTestWorkflowJob struct {
	If              string                 `yaml:"if"`
	ContinueOnError bool                   `yaml:"continue-on-error"`
	Permissions     any                    `yaml:"permissions"`
	Steps           []unitTestWorkflowStep `yaml:"steps"`
}

type unitTestWorkflowDocument struct {
	On          map[string]map[string]any      `yaml:"on"`
	Permissions map[string]string              `yaml:"permissions"`
	Jobs        map[string]unitTestWorkflowJob `yaml:"jobs"`
}

func readUnitTestWorkflow(testingInstance *testing.T, repositoryRoot string) []byte {
	testingInstance.Helper()
	workflowBytes, readError := os.ReadFile(filepath.Join(repositoryRoot, filepath.FromSlash(unitTestWorkflowRelativePath)))
	if readError != nil {
		testingInstance.Fatalf("read unit test workflow: %v", readError)
	}
	return workflowBytes
}

// TestOperationalUnitTestWorkflowRunsUnitSuiteForPullRequests keeps GitHub Actions on the full unit suite.
// The final make ci gate stays local, and make deploy owns release, publication, and deployment.
func TestOperationalUnitTestWorkflowRunsUnitSuiteForPullRequests(testingInstance *testing.T) {
	repositoryRoot := operationalRepositoryRoot(testingInstance)
	var workflowFiles []string
	for _, pattern := range []string{"*.yml", "*.yaml"} {
		matches, globError := filepath.Glob(filepath.Join(repositoryRoot, ".github", "workflows", pattern))
		if globError != nil {
			testingInstance.Fatalf("list workflow files: %v", globError)
		}
		workflowFiles = append(workflowFiles, matches...)
	}
	if expected := []string{filepath.Join(repositoryRoot, filepath.FromSlash(unitTestWorkflowRelativePath))}; !slices.Equal(workflowFiles, expected) {
		testingInstance.Fatalf("expected only the unit test workflow %v, got %v", expected, workflowFiles)
	}

	var workflow unitTestWorkflowDocument
	if decodeError := yaml.Unmarshal(readUnitTestWorkflow(testingInstance, repositoryRoot), &workflow); decodeError != nil {
		testingInstance.Fatalf("decode unit test workflow: %v", decodeError)
	}
	if len(workflow.On) != 2 {
		testingInstance.Fatalf("unit test workflow must run only for pull requests and pushes, got %v", workflow.On)
	}
	pullRequest, pullRequestExists := workflow.On["pull_request"]
	if !pullRequestExists || len(pullRequest) != 0 {
		testingInstance.Fatalf("unit test workflow must run for every pull request without filters, got %v", pullRequest)
	}
	push := workflow.On["push"]
	if len(push) != 1 || !slices.Equal(stringList(testingInstance, push["branches"]), []string{unitTestWorkflowDefaultRef}) {
		testingInstance.Fatalf("unit test workflow must run for every push to %s, got %v", unitTestWorkflowDefaultRef, push)
	}
	if len(workflow.Permissions) != 1 || workflow.Permissions["contents"] != "read" {
		testingInstance.Fatalf("unit test workflow must grant only contents: read, got %v", workflow.Permissions)
	}

	if len(workflow.Jobs) != 1 {
		testingInstance.Fatalf("unit test workflow must declare one job, got %d", len(workflow.Jobs))
	}
	for jobName, job := range workflow.Jobs {
		if job.If != "" || job.ContinueOnError || job.Permissions != nil {
			testingInstance.Fatalf("unit test job %s must not skip, ignore failures, or widen permissions", jobName)
		}
		var commands []string
		fetchesTags := false
		setsUpGoFromModule := false
		for _, step := range job.Steps {
			if step.If != "" || step.ContinueOnError {
				testingInstance.Fatalf("unit test job %s must not skip or ignore a failed step", jobName)
			}
			if step.Run != "" {
				commands = append(commands, step.Run)
			}
			if strings.HasPrefix(step.Uses, unitTestWorkflowCheckout) && step.With["fetch-depth"] == "0" {
				fetchesTags = true
			}
			if strings.HasPrefix(step.Uses, unitTestWorkflowSetupGo) {
				if _, declaresVersion := step.With["go-version"]; declaresVersion {
					testingInstance.Fatalf("unit test job %s declares a second Go version", jobName)
				}
				setsUpGoFromModule = step.With["go-version-file"] == "go.mod"
			}
		}
		if expected := []string{unitTestWorkflowSDKCommand, unitTestWorkflowCommand}; !slices.Equal(commands, expected) {
			testingInstance.Fatalf("unit test job %s must run only %v, got %v", jobName, expected, commands)
		}
		if !fetchesTags {
			testingInstance.Fatalf("unit test job %s must fetch release tags for Python package metadata", jobName)
		}
		if !setsUpGoFromModule {
			testingInstance.Fatalf("unit test job %s must select the canonical go.mod toolchain", jobName)
		}
	}
}

func stringList(testingInstance *testing.T, value any) []string {
	testingInstance.Helper()
	items, isList := value.([]any)
	if !isList {
		testingInstance.Fatalf("expected a string list, got %#v", value)
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		text, isString := item.(string)
		if !isString {
			testingInstance.Fatalf("expected a string list item, got %#v", item)
		}
		result = append(result, text)
	}
	return result
}
