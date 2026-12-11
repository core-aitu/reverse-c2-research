package listener

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/research/specter-reimplementation/internal/domain"
	"github.com/research/specter-reimplementation/internal/store"
	"github.com/research/specter-reimplementation/internal/telemetry"
)

type Runtime struct {
	store     *store.Store
	handler   http.Handler
	log       *slog.Logger
	servers   map[int]runningServer
	telemetry *telemetry.Collector
}

func (runtime *Runtime) SetTelemetry(collector *telemetry.Collector) {
	runtime.telemetry = collector
}

type runningServer struct {
	server *http.Server
	done   chan error
}

func New(database *store.Store, handler http.Handler, logger *slog.Logger) *Runtime {
	return &Runtime{store: database, handler: handler, log: logger, servers: map[int]runningServer{}}
}

func (runtime *Runtime) Run(ctx context.Context) {
	runtime.reconcile(ctx)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			runtime.shutdown()
			return
		case <-ticker.C:
			runtime.reconcile(ctx)
		}
	}
}

func (runtime *Runtime) reconcile(ctx context.Context) {
	listeners, err := runtime.store.Listeners(ctx)
	if err != nil {
		runtime.telemetry.RecordListenerReconcile(len(runtime.servers), "listener_store_unavailable")
		runtime.log.Error("listener reconciliation failed", "error", err)
		return
	}
	desired := map[int][]domain.Listener{}
	for _, value := range listeners {
		if !value.Enabled {
			continue
		}
		port, portErr := listenerPort(value.Prefix)
		if portErr != nil || port < 1 || port > 65535 {
			runtime.telemetry.RecordListenerReconcile(len(runtime.servers), "invalid_listener_prefix")
			_ = runtime.store.SetListenerRuntime(ctx, value.Prefix, "error", "listener port must be between 1 and 65535")
			continue
		}
		desired[port] = append(desired[port], value)
	}
	for port, current := range runtime.servers {
		select {
		case serveErr := <-current.done:
			delete(runtime.servers, port)
			if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				runtime.telemetry.RecordListenerStop(true)
				runtime.setPortStatus(ctx, desired[port], "error", serveErr.Error())
				runtime.log.Error("callback listener stopped", "port", port, "error", serveErr)
			}
		default:
		}
		if _, wanted := desired[port]; !wanted {
			_ = current.server.Close()
			delete(runtime.servers, port)
			runtime.log.Info("callback listener stopped", "port", port)
		}
	}
	for port, values := range desired {
		if _, exists := runtime.servers[port]; exists {
			runtime.setPortStatus(ctx, values, "online", "")
			continue
		}
		runtime.startPort(ctx, port, values)
	}
	runtime.telemetry.RecordListenerReconcile(len(runtime.servers), "")
}

func (runtime *Runtime) startPort(ctx context.Context, port int, values []domain.Listener) {
	networkListener, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		runtime.telemetry.RecordListenerReconcile(len(runtime.servers), "port_bind_failed")
		runtime.setPortStatus(ctx, values, "error", err.Error())
		return
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS13}
	tlsConfig.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		listener, lookupErr := runtime.store.EnabledListenerForServerNameAndPort(context.Background(), hello.ServerName, port)
		if hello.ServerName == "" || errors.Is(lookupErr, store.ErrNotFound) {
			listener, lookupErr = runtime.store.FirstEnabledListenerForPort(context.Background(), port)
		}
		if lookupErr != nil {
			runtime.telemetry.RecordListenerTLS("tls_listener_not_found")
			return nil, lookupErr
		}
		certificatePEM, privateKeyPEM, materialErr := runtime.store.CertificateMaterial(context.Background(), listener.CertificateName)
		if materialErr != nil {
			runtime.telemetry.RecordListenerTLS("tls_cert_material_missing")
			return nil, materialErr
		}
		pair, pairErr := tls.X509KeyPair(certificatePEM, privateKeyPEM)
		if pairErr != nil {
			runtime.telemetry.RecordListenerTLS("tls_keypair_invalid")
			return nil, pairErr
		}
		runtime.telemetry.RecordListenerTLS("")
		return &pair, nil
	}
	server := &http.Server{Handler: runtime.handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, TLSConfig: tlsConfig}
	done := make(chan error, 1)
	runtime.servers[port] = runningServer{server: server, done: done}
	runtime.setPortStatus(ctx, values, "online", "")
	runtime.log.Info("callback listener started", "port", port, "callbacks", len(values))
	go func() { done <- server.Serve(tls.NewListener(networkListener, tlsConfig)) }()
}

func (runtime *Runtime) setPortStatus(ctx context.Context, values []domain.Listener, status, runtimeError string) {
	for _, value := range values {
		if err := runtime.store.SetListenerRuntime(ctx, value.Prefix, status, runtimeError); err != nil {
			runtime.log.Error("listener status update failed", "prefix", value.Prefix, "error", err)
		}
	}
}

func (runtime *Runtime) shutdown() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for port, current := range runtime.servers {
		if err := current.server.Shutdown(ctx); err != nil {
			_ = current.server.Close()
		}
		delete(runtime.servers, port)
	}
}

func listenerPort(prefix string) (int, error) {
	parsed, err := url.Parse(prefix)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.Path != "/" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return 0, errors.New("listener must be a root HTTPS URL")
	}
	if parsed.Port() == "" {
		return 443, nil
	}
	return strconv.Atoi(parsed.Port())
}
