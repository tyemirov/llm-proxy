package proxy

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	driver "github.com/glebarez/go-sqlite"
	"gorm.io/gorm"
)

const (
	managedWriterQueueName = "managed_writer_queue"
	// sqliteBusyCode is the SQLITE_BUSY primary result code.
	sqliteBusyCode = 5
)

// managedWriterQueue admits the transactions of one process in arrival order.
// SQLite has one writer and no fair wait, so later writers can starve a waiter.
type managedWriterQueue struct {
	gorm.ConnPool
	pool    *sql.DB
	resolve func() (*sql.DB, error)
	// A blocked channel send waits in arrival order.
	turn chan struct{}
}

type managedWriterTransaction struct {
	*sql.Tx
	release func()
}

// Name implements gorm.Plugin.
func (*managedWriterQueue) Name() string { return managedWriterQueueName }

// Initialize implements gorm.Plugin.
func (queue *managedWriterQueue) Initialize(database *gorm.DB) error {
	pool, err := database.DB()
	if err != nil {
		return fmt.Errorf("resolve managed writer pool: %w", err)
	}
	queue.ConnPool, queue.pool, queue.turn = database.ConnPool, pool, make(chan struct{}, 1)
	queue.resolve = func() (*sql.DB, error) { return pool, nil }
	if connector, ok := database.ConnPool.(gorm.GetDBConnector); ok {
		queue.resolve = connector.GetDBConn
	}
	database.ConnPool, database.Statement.ConnPool = queue, queue
	return nil
}

// GetDBConn implements gorm.GetDBConnector.
func (queue *managedWriterQueue) GetDBConn() (*sql.DB, error) { return queue.resolve() }

// BeginTx implements gorm.ConnPoolBeginner. Read-only transactions do not wait.
func (queue *managedWriterQueue) BeginTx(ctx context.Context, options *sql.TxOptions) (gorm.ConnPool, error) {
	release := func() {}
	if options == nil || !options.ReadOnly {
		select {
		case queue.turn <- struct{}{}:
			release = sync.OnceFunc(func() { <-queue.turn })
		case <-ctx.Done():
			return nil, fmt.Errorf("wait for the database writer: %w", ctx.Err())
		}
	}
	transaction, err := queue.pool.BeginTx(ctx, options)
	if err != nil {
		release()
		return nil, err
	}
	return &managedWriterTransaction{Tx: transaction, release: release}, nil
}

func (transaction *managedWriterTransaction) Commit() error {
	defer transaction.release()
	return transaction.Tx.Commit()
}

func (transaction *managedWriterTransaction) Rollback() error {
	defer transaction.release()
	return transaction.Tx.Rollback()
}

// persistDuringContention repeats an idempotent write while another process
// holds the writer. SQLite waits before each busy result; the context ends it.
func persistDuringContention(ctx context.Context, persist func() error) error {
	for {
		err := persist()
		var failure *driver.Error
		if !errors.As(err, &failure) || failure.Code() != sqliteBusyCode || ctx.Err() != nil {
			return err
		}
	}
}
