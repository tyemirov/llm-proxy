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

const hostedFundsReconciliationInterval = time.Second

type proxyApplication struct {
	router     *gin.Engine
	mcpIngress *mcpIngressHandler
	database   managedTenantDatabase
	address    string
	now        func() time.Time
	payments   *paddlePaymentRuntime
	media      *mediaOperationService
	structured *structuredRequestWorkers
	closeStore func() error
	closeOnce  sync.Once
	closeError error
}

func (application *proxyApplication) close() error {
	application.closeOnce.Do(func() {
		if application.structured != nil {
			application.structured.stop()
		}
		if application.media != nil {
			application.media.stop()
		}
		application.closeError = application.closeStore()
	})
	return application.closeError
}

func (application *proxyApplication) startMedia() {
	if application.media != nil {
		application.media.start()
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
	if err := application.database.reconcileHostedFunds(ctx, application.now().UTC()); err != nil {
		return errors.Join(fmt.Errorf("initialize funds reconciliation: %w", err), listener.Close())
	}
	if application.payments != nil {
		if err := application.payments.reconcile(ctx); err != nil {
			return errors.Join(fmt.Errorf("initialize payment reconciliation: %w", err), listener.Close())
		}
	}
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
	application.startMedia()
	group, running := errgroup.WithContext(ctx)
	serveHTTP(group, running, listener, application.router, "proxy")
	if mcpListener != nil {
		serveHTTP(group, running, mcpListener, application.mcpIngress, "private MCP ingress")
	}
	group.Go(func() error {
		ticker := time.NewTicker(hostedFundsReconciliationInterval)
		defer ticker.Stop()
		return application.reconcileFunds(running, ticker.C)
	})
	if application.payments != nil {
		group.Go(func() error {
			ticker := time.NewTicker(hostedFundsReconciliationInterval)
			defer ticker.Stop()
			for {
				select {
				case <-running.Done():
					return nil
				case <-ticker.C:
					if err := application.payments.reconcile(running); err != nil {
						if running.Err() != nil {
							return nil
						}
						return err
					}
				}
			}
		})
	}
	return group.Wait()
}

func serveHTTP(group *errgroup.Group, running context.Context, listener net.Listener, handler http.Handler, name string) {
	server := &http.Server{Handler: handler, BaseContext: func(net.Listener) context.Context { return running }}
	group.Go(func() error {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve %s requests: %w", name, err)
		}
		return nil
	})
	group.Go(func() error {
		<-running.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), journalPersistenceTimeout)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return errors.Join(fmt.Errorf("stop %s requests: %w", name, err), server.Close())
		}
		return nil
	})
}

func (application *proxyApplication) reconcileFunds(ctx context.Context, ticks <-chan time.Time) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticks:
			if err := application.database.reconcileHostedFunds(ctx, application.now().UTC()); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return fmt.Errorf("reconcile hosted funds: %w", err)
			}
		}
	}
}
