package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	processLogServerConfig = "LLM_PROXY_TEST_PROCESS_LOG_CONFIG"
	processLogServerLimit  = 20 * time.Second
)

// fullLogPipe returns a pipe that accepts no bytes until the test reads from it.
func fullLogPipe(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close(); _ = writer.Close() })
	for _, size := range []int{512, 1} {
		filler := bytes.Repeat([]byte("\n"), size)
		for err = nil; err == nil; _, err = writer.Write(filler) {
			if deadlineError := writer.SetWriteDeadline(time.Now().Add(200 * time.Millisecond)); deadlineError != nil {
				t.Fatal(deadlineError)
			}
		}
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("fill log pipe: %v", err)
		}
	}
	return reader, writer
}

// processLogServer is this test binary, started as the server in a child process.
type processLogServer struct {
	command *exec.Cmd
	origin  string
	exited  chan error
}

func startProcessLogServer(t *testing.T, port int, output io.Writer) *processLogServer {
	t.Helper()
	directory := t.TempDir()
	configPath := writeTestConfig(t, directory, fmt.Sprintf("\nserver:\n  port: %d\n  log_level: info\n", port)+
		strings.ReplaceAll(completeLiteralRuntimeYAML(), "/tmp/llm-proxy-test.sqlite", filepath.Join(directory, "management.sqlite")))
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(executable, "-test.run=^TestProcessLogServer$")
	command.Dir = directory
	command.Env = append(os.Environ(), processLogServerConfig+"="+configPath)
	command.Stdout, command.Stderr = output, output
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	server := &processLogServer{command: command, origin: fmt.Sprintf("http://127.0.0.1:%d", port), exited: make(chan error, 1)}
	go func() { server.exited <- command.Wait() }()
	t.Cleanup(func() { _ = command.Process.Kill() })
	return server
}

func (server *processLogServer) read(path string) (int, string, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(server.origin + path)
	if err != nil {
		return 0, "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	return response.StatusCode, string(body), err
}

func (server *processLogServer) waitFor(t *testing.T, path string, status int, body string) {
	t.Helper()
	deadline := time.Now().Add(processLogServerLimit)
	for {
		actual, content, err := server.read(path)
		if err == nil && actual == status && strings.Contains(content, body) {
			return
		}
		select {
		case exit := <-server.exited:
			t.Fatalf("server exited before %s returned %d: %v", path, status, exit)
		case <-time.After(20 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s returned status=%d body=%.200s error=%v, want %d %s", path, actual, content, err, status, body)
		}
	}
}

func (server *processLogServer) waitForExit(t *testing.T, code int) {
	t.Helper()
	select {
	case <-server.exited:
	case <-time.After(processLogServerLimit):
		t.Fatal("server did not exit")
	}
	if actual := server.command.ProcessState.ExitCode(); actual != code {
		t.Fatalf("server exit code=%d (%s), want %d", actual, server.command.ProcessState, code)
	}
}

func availablePort(t *testing.T) int {
	t.Helper()
	reservation, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	if err := reservation.Close(); err != nil {
		t.Fatal(err)
	}
	return reservation.Addr().(*net.TCPAddr).Port
}

func TestProcessLogServer(t *testing.T) {
	if configPath := os.Getenv(processLogServerConfig); configPath != "" {
		rootCmd.SetArgs([]string{"--config", configPath})
		Execute()
		os.Exit(0)
	}
	t.Run("serves requests with a blocked log and recovers", func(t *testing.T) {
		t.Parallel()
		logReader, logWriter := fullLogPipe(t)
		server := startProcessLogServer(t, availablePort(t), logWriter)
		server.waitFor(t, "/api/public/capabilities", http.StatusOK, "providers")
		server.waitFor(t, "/healthz", http.StatusServiceUnavailable, `"log_output"`)
		server.waitFor(t, "/not-a-route", http.StatusNotFound, "")
		content := make(chan string, 1)
		go func() {
			data, _ := io.ReadAll(logReader)
			content <- string(data)
		}()
		server.waitFor(t, "/healthz", http.StatusOK, `"ok"`)
		if err := server.command.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		server.waitForExit(t, 0)
		if err := logWriter.Close(); err != nil {
			t.Fatal(err)
		}
		if recorded := <-content; !strings.Contains(recorded, logEventStarting) || !strings.Contains(recorded, "/api/public/capabilities") {
			t.Fatalf("log lost the entries of the blocked period: %.600s", recorded)
		}
	})
	t.Run("stops with a blocked log", func(t *testing.T) {
		t.Parallel()
		_, logWriter := fullLogPipe(t)
		server := startProcessLogServer(t, availablePort(t), logWriter)
		server.waitFor(t, "/healthz", http.StatusServiceUnavailable, `"log_output"`)
		if err := server.command.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		server.waitForExit(t, 0)
	})
	t.Run("exits after a serve error with a blocked log", func(t *testing.T) {
		t.Parallel()
		occupied, err := net.Listen("tcp", ":0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = occupied.Close() })
		_, logWriter := fullLogPipe(t)
		startProcessLogServer(t, occupied.Addr().(*net.TCPAddr).Port, logWriter).waitForExit(t, 1)
	})
	t.Run("records a serve error in the log", func(t *testing.T) {
		t.Parallel()
		occupied, err := net.Listen("tcp", ":0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = occupied.Close() })
		var output bytes.Buffer
		startProcessLogServer(t, occupied.Addr().(*net.TCPAddr).Port, &output).waitForExit(t, 1)
		if recorded := output.String(); !strings.Contains(recorded, `"msg":"`+logEventStopped+`"`) ||
			!strings.Contains(recorded, "listen for proxy requests") || strings.Contains(recorded, "Usage:") {
			t.Fatalf("serve error log=%s", recorded)
		}
	})
}
