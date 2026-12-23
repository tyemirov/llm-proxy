package proxy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"
)

const (
	structuredRequestScanInterval = 24 * time.Hour
	// structuredRequestStageLifetime exceeds the time of any record publication.
	structuredRequestStageLifetime = time.Hour
	logEventStructuredScanFailed   = "saved structured response check failed"
)

// startMaintenance checks the saved records in the background until the workers stop.
func (store *structuredRequestStore) startMaintenance(logger *zap.SugaredLogger) {
	store.workers.run(func(ctx context.Context) {
		ticker := time.NewTicker(structuredRequestScanInterval)
		defer ticker.Stop()
		store.maintain(ctx, logger, ticker.C)
	})
}

// maintain runs one scan immediately and one scan per tick. Requests apply the
// same changes to the records that they use, so a scan owns no request state.
func (store *structuredRequestStore) maintain(ctx context.Context, logger *zap.SugaredLogger, ticks <-chan time.Time) {
	for {
		if err := store.scan(ctx); err != nil {
			logger.Errorw(logEventStructuredScanFailed, "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticks:
		}
	}
}

// scan applies the due change to each saved record. A failed file keeps its
// content and does not stop the other files.
func (store *structuredRequestStore) scan(ctx context.Context) error {
	var failures reconciliationFailures
	failures.add(structuredRequestWalkDir(store.root, func(path string, entry fs.DirEntry, walkError error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		if walkError == nil && !entry.IsDir() {
			walkError = store.scanFile(path, entry)
		}
		// The first request creates the root, and a request can remove a file.
		if walkError != nil && !errors.Is(walkError, fs.ErrNotExist) {
			failures.add(fmt.Errorf("check saved structured response %s: %w", path, walkError))
		}
		return nil
	}))
	return failures.join()
}

func (store *structuredRequestStore) scanFile(path string, entry fs.DirEntry) error {
	tenantDirectory := filepath.Dir(path)
	tenantDigest := filepath.Base(tenantDirectory)
	if !entry.Type().IsRegular() || filepath.Dir(tenantDirectory) != store.root || !digestPattern.MatchString(tenantDigest) {
		return errStructuredRequestUnexpectedFile
	}
	if structuredRequestTempPattern.MatchString(entry.Name()) {
		return removeInterruptedStage(path, entry)
	}
	keyDigest, saved := strings.CutSuffix(entry.Name(), structuredRequestFileExtension)
	if !saved || !digestPattern.MatchString(keyDigest) {
		return errStructuredRequestUnexpectedFile
	}
	unlock := store.lockRecord(tenantDigest, keyDigest)
	defer unlock()
	_, err := store.currentRecord(path)
	return err
}

// removeInterruptedStage keeps a file that a worker can still publish.
func removeInterruptedStage(path string, entry fs.DirEntry) error {
	information, err := entry.Info()
	if err != nil {
		return fmt.Errorf("inspect staged structured request: %w", err)
	}
	if time.Since(information.ModTime()) < structuredRequestStageLifetime {
		return nil
	}
	return structuredRequestRemove(path)
}
