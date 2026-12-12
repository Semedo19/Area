// Package httpserver runs the HTTP server of a service: timeouts, request
// logs, panic recovery and graceful shutdown. Each service registers its own
// routes on an *http.ServeMux (ADR 0015).
package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"
)

// Timeouts of the server. Without them, a client that sends its headers or
// reads the response very slowly holds a connection forever (Slowloris).
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	// WriteTimeout also bounds the handler: a long response (streaming, large
	// export) must extend it with http.ResponseController.SetWriteDeadline.
	// A handler that runs longer loses its answer, while it keeps running.
	WriteTimeout = 15 * time.Second
	idleTimeout  = 60 * time.Second
	// shutdownTimeout bounds the wait for in-flight requests. It stays under
	// the 10 s that `docker stop` waits before it kills the container.
	shutdownTimeout = 8 * time.Second
)

// Listen opens the TCP port on every interface, as a container requires.
func Listen(ctx context.Context, port int) (net.Listener, error) {
	addr := net.JoinHostPort("", strconv.Itoa(port))
	var config net.ListenConfig
	listener, err := config.Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", addr, err)
	}
	return listener, nil
}

// Serve answers requests on listener with handler until ctx is cancelled,
// then stops accepting connections and waits for in-flight requests, at most
// shutdownTimeout. It returns nil after a clean shutdown.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler, logger *slog.Logger) error {
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      WriteTimeout,
		IdleTimeout:       idleTimeout,
		// Errors of the server itself (TLS handshake, malformed request)
		// go to the JSON logs too, instead of the standard log package.
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	served := make(chan error, 1)
	go func() {
		served <- server.Serve(listener)
	}()
	logger.Info("server listening", slog.String("addr", listener.Addr().String()))

	select {
	case err := <-served:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	logger.Info("server shutting down")
	// The parent context is already cancelled: the shutdown needs its own.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	shutdownErr := server.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		// Requests still running after shutdownTimeout: cut their connections.
		_ = server.Close()
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	if shutdownErr != nil {
		return fmt.Errorf("shutdown: %w", shutdownErr)
	}
	logger.Info("server stopped")
	return nil
}
