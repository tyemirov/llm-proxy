package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"google.golang.org/grpc/grpclog"
	gormlogger "gorm.io/gorm/logger"
)

// logDestination holds each write until the test releases it, and then returns the next planned error.
type logDestination struct {
	released chan struct{}
	failures []error
	content  bytes.Buffer
}

func (destination *logDestination) Write(batch []byte) (int, error) {
	<-destination.released
	if len(destination.failures) > 0 {
		failure := destination.failures[0]
		destination.failures = destination.failures[1:]
		if failure != nil {
			return 0, failure
		}
	}
	return destination.content.Write(batch)
}

func newLogDestination(failures ...error) *logDestination {
	return &logDestination{released: make(chan struct{}), failures: failures}
}

type recordedLogEntry struct {
	Level   string `json:"level"`
	Message string `json:"msg"`
	Entries int    `json:"entries"`
}

func (destination *logDestination) entries(t *testing.T) []recordedLogEntry {
	t.Helper()
	var entries []recordedLogEntry
	decoder := json.NewDecoder(bytes.NewReader(destination.content.Bytes()))
	for {
		var entry recordedLogEntry
		err := decoder.Decode(&entry)
		if errors.Is(err, io.EOF) {
			return entries
		}
		if err != nil {
			t.Fatalf("decode process log: %v", err)
		}
		entries = append(entries, entry)
	}
}

func restoreLibraryLogs(t *testing.T) {
	t.Helper()
	ginOutput, ginErrors, standard, database := gin.DefaultWriter, gin.DefaultErrorWriter, log.Writer(), gormlogger.Default
	t.Cleanup(func() {
		gin.DefaultWriter, gin.DefaultErrorWriter, gormlogger.Default = ginOutput, ginErrors, database
		log.SetOutput(standard)
		grpclog.SetLoggerV2(grpclog.NewLoggerV2(io.Discard, io.Discard, os.Stderr))
	})
}

func TestProcessLogNeverWaitsForABlockedDestination(t *testing.T) {
	restoreLibraryLogs(t)
	synctest.Test(t, func(t *testing.T) {
		destination := newLogDestination()
		logger := openProcessLog(destination, proxy.LogLevelInfo)
		if err := logger.Sync(); err != nil {
			t.Fatalf("idle log output failed: %v", err)
		}
		started := time.Now()
		messages := []string{"first", "second", "third"}
		for _, message := range messages {
			logger.Info(message)
		}
		if waited := time.Since(started); waited != 0 {
			t.Fatalf("log calls waited %s for a blocked destination", waited)
		}
		if err := logger.Sync(); !errors.Is(err, errProcessLogBlocked) {
			t.Fatalf("blocked destination error=%v", err)
		}
		if waited := time.Since(started); waited != processLogFlushDeadline {
			t.Fatalf("blocked check waited %s, want %s", waited, processLogFlushDeadline)
		}
		close(destination.released)
		if err := logger.Sync(); err != nil {
			t.Fatalf("released destination failed: %v", err)
		}
		entries := destination.entries(t)
		if len(entries) != len(messages) {
			t.Fatalf("written entries=%+v", entries)
		}
		for index, message := range messages {
			if entries[index].Message != message || entries[index].Level != "info" {
				t.Fatalf("entry %d=%+v, want %q", index, entries[index], message)
			}
		}
	})
}

func TestProcessLogReportsEntriesLostToAFullQueue(t *testing.T) {
	restoreLibraryLogs(t)
	synctest.Test(t, func(t *testing.T) {
		destination := newLogDestination()
		logger := openProcessLog(destination, proxy.LogLevelInfo)
		const written = 12
		message := strings.Repeat("x", processLogQueuedBytes/8)
		for range written {
			logger.Info(message)
		}
		close(destination.released)
		if err := logger.Sync(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		entries := destination.entries(t)
		report := entries[len(entries)-1]
		kept := len(entries) - 1
		if report.Message != logEventEntriesLost || report.Level != "warn" || report.Entries == 0 || kept+report.Entries != written {
			t.Fatalf("kept=%d lost report level=%q entries=%d, want a total of %d", kept, report.Level, report.Entries, written)
		}
		if kept*len(message) > processLogQueuedBytes {
			t.Fatalf("queue kept %d entries of %d bytes above its limit of %d", kept, len(message), processLogQueuedBytes)
		}
		destination.released = make(chan struct{})
		logger.Info("after recovery")
		logger.Info(message)
		close(destination.released)
		if err := logger.Sync(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		entries = destination.entries(t)[kept+1:]
		if len(entries) != 2 || entries[0].Message != "after recovery" || entries[1].Message != message {
			t.Fatalf("entry count after recovery=%d, want 2", len(entries))
		}
	})
}

func TestProcessLogKeepsOneEntryAboveTheQueueLimit(t *testing.T) {
	restoreLibraryLogs(t)
	synctest.Test(t, func(t *testing.T) {
		destination := newLogDestination()
		close(destination.released)
		logger := openProcessLog(destination, proxy.LogLevelInfo)
		message := strings.Repeat("x", processLogQueuedBytes+1)
		logger.Info(message)
		if err := logger.Sync(); err != nil {
			t.Fatal(err)
		}
		if entries := destination.entries(t); len(entries) != 1 || entries[0].Message != message {
			t.Fatalf("large entry count=%d", len(entries))
		}
	})
}

// slowDestination needs a fixed time for each write.
type slowDestination struct{ delay time.Duration }

func (destination slowDestination) Write(line []byte) (int, error) {
	time.Sleep(destination.delay)
	return len(line), nil
}

func TestProcessLogSyncWaitsForEachQueuedEntry(t *testing.T) {
	restoreLibraryLogs(t)
	synctest.Test(t, func(t *testing.T) {
		const delay, written = 100 * time.Millisecond, 5
		logger := openProcessLog(slowDestination{delay}, proxy.LogLevelInfo)
		started := time.Now()
		for range written {
			logger.Info("queued")
		}
		if err := logger.Sync(); err != nil {
			t.Fatal(err)
		}
		if waited := time.Since(started); waited != written*delay {
			t.Fatalf("Sync waited %s for %d entries, want %s", waited, written, written*delay)
		}
	})
}

func TestProcessLogAcceptsContinuousEntriesFromASlowDestination(t *testing.T) {
	restoreLibraryLogs(t)
	synctest.Test(t, func(t *testing.T) {
		logger := openProcessLog(slowDestination{5 * time.Millisecond}, proxy.LogLevelDebug)
		stop := make(chan struct{})
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			for {
				select {
				case <-stop:
					return
				case <-time.After(4 * time.Millisecond):
					logger.Debug("continuous")
				}
			}
		}()
		time.Sleep(time.Second)
		started := time.Now()
		if err := logger.Sync(); err != nil {
			t.Fatalf("progressing destination failed after %s: %v", time.Since(started), err)
		}
		close(stop)
		<-stopped
		time.Sleep(10 * processLogFlushDeadline)
	})
}

func TestProcessLogReportsARefusedDestinationUntilItRecovers(t *testing.T) {
	restoreLibraryLogs(t)
	synctest.Test(t, func(t *testing.T) {
		refused := errors.New("no space left on device")
		// The first entry, and later the first lost report, are refused.
		destination := newLogDestination(refused, nil, refused)
		close(destination.released)
		logger := openProcessLog(destination, proxy.LogLevelInfo)
		logger.Info("refused")
		if err := logger.Sync(); !errors.Is(err, refused) {
			t.Fatalf("refused entry error=%v", err)
		}
		logger.Info("accepted before the report")
		synctest.Wait()
		if err := logger.Sync(); !errors.Is(err, refused) {
			t.Fatalf("refused report error=%v", err)
		}
		logger.Info("recovered")
		if err := logger.Sync(); err != nil {
			t.Fatalf("recovered destination failed: %v", err)
		}
		synctest.Wait()
		entries := destination.entries(t)
		if len(entries) != 3 || entries[0].Message != "accepted before the report" || entries[1].Message != "recovered" ||
			entries[2].Message != logEventEntriesLost || entries[2].Entries != 1 {
			t.Fatalf("recovered log=%+v", entries)
		}
	})
}

// slowLogDestination records each entry after a fixed delay.
type slowLogDestination struct {
	*logDestination
	delay time.Duration
}

func (destination slowLogDestination) Write(line []byte) (int, error) {
	time.Sleep(destination.delay)
	return destination.logDestination.Write(line)
}

func TestProcessLogSyncWaitsForTheLostReport(t *testing.T) {
	restoreLibraryLogs(t)
	synctest.Test(t, func(t *testing.T) {
		destination := newLogDestination(errors.New("no space left on device"))
		close(destination.released)
		logger := openProcessLog(slowLogDestination{destination, 100 * time.Millisecond}, proxy.LogLevelInfo)
		logger.Info("refused")
		logger.Info("last entry before the stop")
		if err := logger.Sync(); err != nil {
			t.Fatal(err)
		}
		entries := destination.entries(t)
		if len(entries) != 2 || entries[0].Message != "last entry before the stop" ||
			entries[1].Message != logEventEntriesLost || entries[1].Entries != 1 {
			t.Fatalf("log at the stop=%+v", entries)
		}
		synctest.Wait()
	})
}

func TestProcessLogLevelSelectsTheFormat(t *testing.T) {
	for _, scenario := range []struct {
		name, level string
		debug       bool
	}{
		{"production", proxy.LogLevelInfo, false},
		{"development", strings.ToUpper(proxy.LogLevelDebug), true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			restoreLibraryLogs(t)
			synctest.Test(t, func(t *testing.T) {
				destination := newLogDestination()
				close(destination.released)
				logger := openProcessLog(destination, scenario.level)
				logger.Debug("debug detail")
				logger.Info("startup")
				if err := logger.Sync(); err != nil {
					t.Fatal(err)
				}
				content := destination.content.String()
				if strings.Contains(content, "debug detail") != scenario.debug || !strings.Contains(content, "startup") ||
					!strings.Contains(content, "process_log_test.go") || strings.HasPrefix(content, "{") == scenario.debug {
					t.Fatalf("log content=%q", content)
				}
			})
		})
	}
}

func TestProcessLogReceivesLibraryLogs(t *testing.T) {
	restoreLibraryLogs(t)
	synctest.Test(t, func(t *testing.T) {
		destination := newLogDestination()
		logger := openProcessLog(destination, proxy.LogLevelInfo)
		log.Print("standard library entry")
		_, _ = io.WriteString(gin.DefaultWriter, "router entry\n")
		_, _ = io.WriteString(gin.DefaultErrorWriter, "router recovery entry\n")
		grpclog.Error("transport entry")
		gormlogger.Default.Error(context.Background(), "database entry")
		close(destination.released)
		if err := logger.Sync(); err != nil {
			t.Fatal(err)
		}
		for _, expected := range []string{"standard library entry", "router entry", "router recovery entry", "transport entry", "database entry"} {
			if !strings.Contains(destination.content.String(), expected) {
				t.Errorf("process log omits %q", expected)
			}
		}
	})
}
