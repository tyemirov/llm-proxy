package proxy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
)

const (
	hostedFundsReconciliationInterval = time.Second
	reconciliationPassFunds           = "funds"
	reconciliationPassPayments        = "payments"
	reconciliationPassCheckouts       = "checkouts"
)

// errApplicationStopping is the cancellation cause of work that this process
// interrupts. It separates a server stop from a caller that leaves.
var errApplicationStopping = errors.New("application_stopping")

type proxyApplication struct {
	router     *gin.Engine
	mcpIngress *mcpIngressHandler
	database   managedTenantDatabase
	address    string
	now        func() time.Time
	logger     *zap.SugaredLogger
	hosted     *hostedTextRequests
	payments   *paddlePaymentRuntime
	media      *mediaOperationService
	responses  *structuredRequestStore
	closeStore func() error
	closeOnce  sync.Once
	closeError error
}

func (application *proxyApplication) close() error {
	application.closeOnce.Do(func() {
		if application.responses != nil {
			application.responses.workers.stop()
		}
		if application.media != nil {
			application.media.stop()
		}
		application.closeError = application.closeStore()
	})
	return application.closeError
}

// startBackground starts the work that must not delay HTTP.
func (application *proxyApplication) startBackground() {
	if application.media != nil {
		application.media.start()
	}
	if application.responses != nil {
		application.responses.startMaintenance(application.logger)
	}
}

// Serve runs HTTP and financial reconciliation under one process lifecycle.
func Serve(configuration Configuration, structuredLogger *zap.SugaredLogger) error {
	application, err := buildProxyApplication(configuration, structuredLogger, newManagedTenantStore)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", application.address)
	if err != nil {
		return errors.Join(fmt.Errorf("listen for proxy requests: %w", err), application.close())
	}
	return application.serve(ctx, listener)
}

func (application *proxyApplication) serve(ctx context.Context, listener net.Listener) (serveError error) {
	defer func() { serveError = errors.Join(serveError, application.close()) }()
	var mcpListener net.Listener
	if application.mcpIngress != nil {
		binding, err := application.mcpIngress.resolveBinding(ctx)
		if err != nil {
			return errors.Join(err, listener.Close())
		}
		mcpListener, err = net.Listen("tcp", binding.address.String())
		if err != nil {
			return errors.Join(fmt.Errorf("listen for private MCP ingress: %w", err), listener.Close())
		}
		application.mcpIngress.trustedProxyNetwork = binding.trustedProxyNetwork
	}
	application.startBackground()
	group, running := errgroup.WithContext(ctx)
	serveHTTP(group, running, listener, application.router, "proxy")
	if mcpListener != nil {
		serveHTTP(group, running, mcpListener, application.mcpIngress, "private MCP ingress")
	}
	application.startReconciliation(group, running, reconciliationPassFunds, application.reconcileFunds)
	if application.payments != nil {
		application.startReconciliation(group, running, reconciliationPassPayments, application.payments.processor.reconcile)
		if application.payments.checkout != nil {
			application.startReconciliation(group, running, reconciliationPassCheckouts, application.payments.checkout.reconcile)
		}
	}
	return group.Wait()
}

func serveHTTP(group *errgroup.Group, running context.Context, listener net.Listener, handler http.Handler, name string) {
	// Requests keep this cause when the process stops. The parent only carries values.
	requests, stopRequests := context.WithCancelCause(context.WithoutCancel(running))
	server := &http.Server{Handler: handler, BaseContext: func(net.Listener) context.Context { return requests }}
	group.Go(func() error {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve %s requests: %w", name, err)
		}
		return nil
	})
	group.Go(func() error {
		<-running.Done()
		stopRequests(errApplicationStopping)
		shutdown, cancel := context.WithTimeout(context.Background(), journalPersistenceTimeout)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return errors.Join(fmt.Errorf("stop %s requests: %w", name, err), server.Close())
		}
		return nil
	})
}

// startReconciliation keeps HTTP available when a financial record fails.
// Admission still fails when its own financial transaction fails.
func (application *proxyApplication) startReconciliation(group *errgroup.Group, running context.Context, name string, pass func(context.Context) error) {
	group.Go(func() error {
		ticker := time.NewTicker(hostedFundsReconciliationInterval)
		defer ticker.Stop()
		repeatReconciliation(running, &reconciliationReporter{logger: application.logger, pass: name}, application.now, ticker.C, pass)
		return nil
	})
}

// reconcileFunds closes interrupted executions before it settles their funds.
func (application *proxyApplication) reconcileFunds(ctx context.Context) error {
	var executions error
	if application.hosted != nil {
		executions = application.hosted.recoverExecutions(ctx)
	}
	return errors.Join(executions, application.database.reconcileHostedFunds(ctx, application.now().UTC()))
}
