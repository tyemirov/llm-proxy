package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tyemirov/llm-proxy/internal/proxy"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc/grpclog"
	gormlogger "gorm.io/gorm/logger"
)

const (
	logEventEntriesLost     = "log entries lost"
	logFieldEntries         = "entries"
	processLogQueuedBytes   = 8 << 20
	processLogFlushDeadline = time.Second
	processLogSampleTick    = time.Second
	processLogSampleCount   = 100
	databaseSlowThreshold   = 200 * time.Millisecond
	databaseLogPrefix       = "\r\n"
)

var errProcessLogBlocked = errors.New("log destination accepts no entries")

// processLogEntry is one queued write. A line is one log entry. Without a line, it reports lost entries.
type processLogEntry struct {
	line    []byte
	entries int
	settled chan struct{}
}

// processLogOutput separates request work from the log destination.
// Write never waits. One goroutine writes the queue in order while it holds entries.
type processLogOutput struct {
	destination io.Writer
	reportLost  func(entries int) error

	mutex       sync.Mutex
	queue       []*processLogEntry
	queuedBytes int
	lost        int
	failure     error
}

// Write queues one entry. It counts the entry as lost when the queue is full.
func (output *processLogOutput) Write(line []byte) (int, error) {
	output.mutex.Lock()
	defer output.mutex.Unlock()
	if len(output.queue) > 0 && output.queuedBytes+len(line) > processLogQueuedBytes {
		output.lost++
		return len(line), nil
	}
	entry := &processLogEntry{line: bytes.Clone(line), entries: 1, settled: make(chan struct{})}
	output.queue = append(output.queue, entry)
	output.queuedBytes += len(line)
	if len(output.queue) == 1 {
		go output.drain(entry)
	}
	return len(line), nil
}

// Sync waits a limited time for the entries that are in the queue. It returns
// an error when the destination is blocked or refused the last write.
func (output *processLogOutput) Sync() error {
	output.mutex.Lock()
	if len(output.queue) == 0 {
		defer output.mutex.Unlock()
		return output.failure
	}
	newest := output.queue[len(output.queue)-1]
	output.mutex.Unlock()
	select {
	case <-newest.settled:
	case <-time.After(processLogFlushDeadline):
		return errProcessLogBlocked
	}
	output.mutex.Lock()
	defer output.mutex.Unlock()
	return output.failure
}

func (output *processLogOutput) drain(entry *processLogEntry) {
	for entry != nil {
		var err error
		if entry.line == nil {
			err = output.reportLost(entry.entries)
		} else {
			_, err = output.destination.Write(entry.line)
		}
		entry = output.settle(entry, err)
	}
}

// settle records the result of the first queued write and returns the next one.
// It queues the lost count after the last entry that the destination accepted.
func (output *processLogOutput) settle(entry *processLogEntry, err error) *processLogEntry {
	output.mutex.Lock()
	defer output.mutex.Unlock()
	output.queue[0] = nil
	output.queue = output.queue[1:]
	output.queuedBytes -= len(entry.line)
	output.failure = nil
	if err != nil {
		output.lost += entry.entries
		output.failure = fmt.Errorf("write process log: %w", err)
	}
	if len(output.queue) == 0 && output.lost > 0 && err == nil {
		// The report settles the last entry, so Sync also waits for the lost count.
		report := &processLogEntry{entries: output.lost, settled: entry.settled}
		output.queue, output.lost = []*processLogEntry{report}, 0
		return report
	}
	close(entry.settled)
	if len(output.queue) == 0 {
		return nil
	}
	return output.queue[0]
}

// openProcessLog returns the process logger and sends library logs to the same output.
func openProcessLog(destination io.Writer, logLevel string) *zap.Logger {
	encoder := zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
	level := zap.InfoLevel
	options := []zap.Option{zap.AddCaller(), zap.AddStacktrace(zap.ErrorLevel), zap.WrapCore(func(core zapcore.Core) zapcore.Core {
		return zapcore.NewSamplerWithOptions(core, processLogSampleTick, processLogSampleCount, processLogSampleCount)
	})}
	if strings.ToLower(logLevel) == proxy.LogLevelDebug {
		encoder = zapcore.NewConsoleEncoder(zap.NewDevelopmentEncoderConfig())
		level = zap.DebugLevel
		options = []zap.Option{zap.AddCaller(), zap.AddStacktrace(zap.WarnLevel), zap.Development()}
	}
	direct := zapcore.NewCore(encoder, zapcore.AddSync(destination), level)
	output := &processLogOutput{destination: destination, reportLost: func(entries int) error {
		return direct.Write(zapcore.Entry{Level: zap.WarnLevel, Time: time.Now(), Message: logEventEntriesLost}, []zapcore.Field{zap.Int(logFieldEntries, entries)})
	}}
	routeLibraryLogs(output)
	return zap.New(zapcore.NewCore(encoder, output, level), append(options, zap.ErrorOutput(output))...)
}

// routeLibraryLogs replaces the direct standard output and standard error writers of the libraries.
func routeLibraryLogs(output io.Writer) {
	log.SetOutput(output)
	gin.DefaultWriter, gin.DefaultErrorWriter = output, output
	grpclog.SetLoggerV2(grpclog.NewLoggerV2(io.Discard, io.Discard, output))
	gormlogger.Default = gormlogger.New(log.New(output, databaseLogPrefix, log.LstdFlags), gormlogger.Config{
		SlowThreshold: databaseSlowThreshold, LogLevel: gormlogger.Warn, Colorful: true,
	})
}
