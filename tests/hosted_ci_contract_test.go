package tests_test

import (
	"gopkg.in/yaml.v3"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func assertHostedCIWorkflow(testingInstance *testing.T, repositoryRoot string, document []byte) {
	testingInstance.Helper()
	type workflowStep struct {
		Run             string
		If              string
		ContinueOnError bool `yaml:"continue-on-error"`
		Env             map[string]string
	}
	type workflowJob struct {
		Needs           []string
		RunsOn          string `yaml:"runs-on"`
		If              string
		TimeoutMinutes  int  `yaml:"timeout-minutes"`
		ContinueOnError bool `yaml:"continue-on-error"`
		Steps           []workflowStep
	}
	var workflow struct {
		Jobs map[string]workflowJob
	}
	if err := yaml.Unmarshal(document, &workflow); err != nil {
		testingInstance.Fatalf("decode hosted CI workflow: %v", err)
	}
	if len(workflow.Jobs) != 6 {
		testingInstance.Fatal("hosted CI must have independent server, frontend, iOS and Android jobs plus the required test check")
	}
	for _, name := range []string{"backend", "backend-checks", "frontend"} {
		job, exists := workflow.Jobs[name]
		expectedDeadline := 10
		if name == "backend" {
			expectedDeadline = 60
		}
		if !exists || len(job.Needs) != 0 || job.If != "" || job.ContinueOnError || job.TimeoutMinutes != expectedDeadline {
			testingInstance.Fatalf("hosted %s job must run independently with its %d-minute deadline", name, expectedDeadline)
		}
		qualificationSteps := 0
		for _, step := range job.Steps {
			if step.If != "" || step.ContinueOnError {
				testingInstance.Fatalf("hosted %s qualification must not skip or ignore a failed step", name)
			}
			if step.Run == "make ci-"+name+" PLAYWRIGHT_INSTALL_FLAGS=" {
				qualificationSteps++
			}
			if strings.Contains(step.Run, "timeout ") || strings.Contains(step.Run, "go install ") {
				testingInstance.Fatalf("hosted %s job duplicates Make-owned tooling or adds a shell deadline", name)
			}
		}
		if qualificationSteps != 1 {
			testingInstance.Fatalf("hosted %s job must run its public Make target exactly once", name)
		}
	}
	for _, native := range []struct{ job, runner, target string }{
		{"sdk-ios", "macos-", "test-sdk-conformance-ios"},
		{"sdk-android", "ubuntu-", "test-sdk-conformance-android"},
	} {
		job, exists := workflow.Jobs[native.job]
		if !exists || !strings.HasPrefix(job.RunsOn, native.runner) || len(job.Needs) != 0 || job.If != "" || job.ContinueOnError {
			testingInstance.Fatalf("hosted %s must run an independent native conformance job", native.job)
		}
		qualificationSteps := 0
		for _, step := range job.Steps {
			if step.If != "" || step.ContinueOnError {
				testingInstance.Fatalf("hosted %s qualification must not skip or ignore a failed step", native.job)
			}
			if step.Run == "make "+native.target {
				qualificationSteps++
			}
		}
		if qualificationSteps != 1 {
			testingInstance.Fatalf("hosted %s must run %s once", native.job, native.target)
		}
	}

	makefile, err := os.ReadFile(filepath.Join(repositoryRoot, "Makefile"))
	if err != nil {
		testingInstance.Fatal(err)
	}
	runner, err := os.ReadFile(filepath.Join(repositoryRoot, "scripts", "run_ci.sh"))
	if err != nil {
		testingInstance.Fatal(err)
	}
	stageBlock := regexp.MustCompile(`(?s)STAGE_TARGETS=\(\n(.*?)\n\)`).FindSubmatch(runner)
	if stageBlock == nil {
		testingInstance.Fatal("canonical local CI stage list is absent")
	}
	canonicalTargets := make(map[string]bool)
	installedStages := 0
	for _, line := range strings.Split(string(stageBlock[1]), "\n") {
		target := strings.Trim(line, " \t\"")
		if target == "test-installed-gateway" {
			installedStages++
			continue
		}
		canonicalTargets[target] = true
	}
	if installedStages != 1 {
		testingInstance.Fatal("local and lifecycle CI must require exactly one installed Gateway stage")
	}
	hostedTargets := make(map[string]bool)
	for _, name := range []string{"backend", "backend-checks", "frontend"} {
		match := regexp.MustCompile(`(?m)^ci-` + name + `: ([^\n]+)$`).FindSubmatch(makefile)
		if match == nil {
			testingInstance.Fatalf("public ci-%s target is absent", name)
		}
		if name == "backend" && string(match[1]) != "go-test" {
			testingInstance.Fatal("hosted coverage must start independently from all other backend gates")
		}
		for _, target := range strings.Fields(string(match[1])) {
			if !canonicalTargets[target] || hostedTargets[target] {
				testingInstance.Fatalf("hosted CI has unknown or repeated gate %s", target)
			}
			hostedTargets[target] = true
		}
	}
	if len(hostedTargets) != len(canonicalTargets) {
		testingInstance.Fatal("hosted jobs omit canonical local CI gates")
	}

	aggregate, exists := workflow.Jobs["test"]
	if !exists || strings.Join(aggregate.Needs, ",") != "backend,backend-checks,frontend,sdk-ios,sdk-android" || aggregate.If != "${{ always() }}" || aggregate.ContinueOnError || aggregate.TimeoutMinutes != 1 || len(aggregate.Steps) != 1 {
		testingInstance.Fatal("required test check must evaluate all completed job results even after failure or cancellation")
	}
	step := aggregate.Steps[0]
	if step.If != "" || step.ContinueOnError {
		testingInstance.Fatal("required test check does not consume the exact qualification results")
	}
	results := map[string]string{
		"BACKEND_RESULT": "backend", "BACKEND_CHECKS_RESULT": "backend-checks", "FRONTEND_RESULT": "frontend",
		"IOS_SDK_RESULT": "sdk-ios", "ANDROID_SDK_RESULT": "sdk-android",
	}
	for variable, job := range results {
		if step.Env[variable] != "${{ needs."+job+".result }}" {
			testingInstance.Fatalf("required test check omits the exact %s result", job)
		}
	}
	assertAggregate := func(variable, result string, expectedSuccess bool) {
		command := exec.Command("bash", "-e", "-c", step.Run)
		command.Env = os.Environ()
		for name := range results {
			value := "success"
			if name == variable {
				value = result
			}
			command.Env = append(command.Env, name+"="+value)
		}
		output, commandError := command.CombinedOutput()
		if (commandError == nil) != expectedSuccess {
			testingInstance.Fatalf("required test result is wrong for %s=%q: %v\n%s", variable, result, commandError, output)
		}
	}
	assertAggregate("", "", true)
	for variable := range results {
		for _, result := range []string{"failure", "cancelled", "skipped", ""} {
			assertAggregate(variable, result, false)
		}
	}
}
