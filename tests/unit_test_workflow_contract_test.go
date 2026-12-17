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
	unitTestWorkflowPassJob      = "unit-tests"
	unitTestWorkflowCoverageJob  = "unit-coverage"
	unitTestWorkflowPassCommand  = "make go-test-pass GO_TEST_PASS=${{ matrix.pass }}"
	unitTestWorkflowGateCommand  = "make go-test-coverage"
	unitTestWorkflowGateIf       = "${{ !cancelled() }}"
	unitTestWorkflowSDKCommand   = "make prepare-sdk-python"
	unitTestWorkflowCheckout     = "actions/checkout@"
	unitTestWorkflowSetupGo      = "actions/setup-go@"
	unitTestWorkflowUpload       = "actions/upload-artifact@"
	unitTestWorkflowDownload     = "actions/download-artifact@"
	unitTestWorkflowProfiles     = "coverage-profiles"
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
	Needs           string                 `yaml:"needs"`
	Strategy        unitTestWorkflowMatrix `yaml:"strategy"`
	ContinueOnError bool                   `yaml:"continue-on-error"`
	Permissions     any                    `yaml:"permissions"`
	Steps           []unitTestWorkflowStep `yaml:"steps"`
}

type unitTestWorkflowMatrix struct {
	FailFast *bool               `yaml:"fail-fast"`
	Matrix   map[string][]string `yaml:"matrix"`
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

// TestOperationalUnitTestWorkflowRunsUnitSuiteForPullRequests keeps GitHub Actions on the Go unit suite and its 100% coverage gate.
// All other checks belong to make ci, which make deploy runs.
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

	if len(workflow.Jobs) != 2 {
		testingInstance.Fatalf("unit test workflow must declare only the %s and %s jobs, got %d jobs", unitTestWorkflowPassJob, unitTestWorkflowCoverageJob, len(workflow.Jobs))
	}

	passJob := workflow.Jobs[unitTestWorkflowPassJob]
	passSteps := requireUnitTestWorkflowJob(testingInstance, unitTestWorkflowPassJob, passJob, []string{unitTestWorkflowSDKCommand, unitTestWorkflowPassCommand})
	if passJob.If != "" || passJob.Needs != "" {
		testingInstance.Fatalf("unit test passes must always run and start at once, got if %q and needs %q", passJob.If, passJob.Needs)
	}
	if passJob.Strategy.FailFast == nil || *passJob.Strategy.FailFast {
		testingInstance.Fatal("one failed unit test pass must not cancel the other passes")
	}
	listedPasses := strings.Fields(runOperationalCommand(testingInstance, repositoryRoot, nil, filepath.Join(repositoryRoot, operationalScriptsDirectory, "check_coverage.sh"), "list"))
	if len(passJob.Strategy.Matrix) != 1 || !slices.Equal(passJob.Strategy.Matrix["pass"], listedPasses) {
		testingInstance.Fatalf("unit test workflow passes %v differ from make go-test passes %v", passJob.Strategy.Matrix, listedPasses)
	}
	if passSteps[unitTestWorkflowCheckout].With["fetch-depth"] != "0" {
		testingInstance.Fatal("unit test passes must fetch release tags for Python package metadata")
	}
	upload := passSteps[unitTestWorkflowUpload].With
	if upload["name"] != "go-coverage-${{ matrix.pass }}" || upload["path"] != unitTestWorkflowProfiles || upload["if-no-files-found"] != "error" {
		testingInstance.Fatalf("each unit test pass must upload its own coverage profile, got %v", upload)
	}

	coverageJob := workflow.Jobs[unitTestWorkflowCoverageJob]
	coverageSteps := requireUnitTestWorkflowJob(testingInstance, unitTestWorkflowCoverageJob, coverageJob, []string{unitTestWorkflowGateCommand})
	if coverageJob.Needs != unitTestWorkflowPassJob || coverageJob.If != unitTestWorkflowGateIf {
		testingInstance.Fatalf("the coverage gate must report a result after every pass, also when a pass fails, got needs %q and if %q", coverageJob.Needs, coverageJob.If)
	}
	download := coverageSteps[unitTestWorkflowDownload].With
	if download["pattern"] != "go-coverage-*" || download["path"] != unitTestWorkflowProfiles || download["merge-multiple"] != "true" {
		testingInstance.Fatalf("the coverage gate must read the profile of every pass, got %v", download)
	}
}

// requireUnitTestWorkflowJob checks the rules that all jobs share and returns the action steps by action prefix.
func requireUnitTestWorkflowJob(testingInstance *testing.T, jobName string, job unitTestWorkflowJob, expectedCommands []string) map[string]unitTestWorkflowStep {
	testingInstance.Helper()
	if job.ContinueOnError || job.Permissions != nil {
		testingInstance.Fatalf("job %s must not ignore failures or widen permissions", jobName)
	}
	var commands []string
	actionSteps := map[string]unitTestWorkflowStep{}
	for _, step := range job.Steps {
		if step.If != "" || step.ContinueOnError {
			testingInstance.Fatalf("job %s must not skip or ignore a failed step", jobName)
		}
		if step.Run != "" {
			commands = append(commands, step.Run)
			continue
		}
		action, _, _ := strings.Cut(step.Uses, "@")
		actionSteps[action+"@"] = step
	}
	if !slices.Equal(commands, expectedCommands) {
		testingInstance.Fatalf("job %s must run only %v, got %v", jobName, expectedCommands, commands)
	}
	setupGo := actionSteps[unitTestWorkflowSetupGo].With
	if _, declaresVersion := setupGo["go-version"]; declaresVersion || setupGo["go-version-file"] != "go.mod" {
		testingInstance.Fatalf("job %s must select the canonical go.mod toolchain, got %v", jobName, setupGo)
	}
	return actionSteps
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
