package proxy

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"monis.app/mlog"

	"github.com/Azure/azure-workload-identity/pkg/webhook"
)

func TestProbe(t *testing.T) {
	os.Setenv(webhook.AzureTenantIDEnvVar, "tenant_id")
	defer os.Unsetenv(webhook.AzureTenantIDEnvVar)

	p := &proxy{logger: mlog.New()}
	handler := buildProxyHandler(p.readyzHandler, nil, nil)

	server := httptest.NewServer(handler)
	defer server.Close()

	if err := probe(server.URL + "/readyz"); err != nil {
		t.Errorf("probe() = %v, want nil", err)
	}
}

func TestProbeError(t *testing.T) {
	os.Setenv(webhook.AzureTenantIDEnvVar, "tenant_id")
	defer os.Unsetenv(webhook.AzureTenantIDEnvVar)

	errHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "oh noes", http.StatusTeapot)
	})

	server := httptest.NewServer(errHandler)
	defer server.Close()

	if err := probe(server.URL + "/readyz"); err == nil {
		t.Errorf("probe() = nil, want error")
	}
}

func TestProbeRetriesUntilProxyIsListening(t *testing.T) {
	// reserve a free port, then leave it closed until after the first attempt
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatalf("failed to close listener: %v", err)
	}

	server := &http.Server{
		ReadHeaderTimeout: time.Second,
		Handler:           http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
	}
	defer server.Close()

	serveErr := make(chan error, 1)
	go func() {
		time.Sleep(waitTime / 2)
		l, err := net.Listen("tcp", addr)
		if err != nil {
			serveErr <- err
			return
		}
		serveErr <- server.Serve(l)
	}()

	if err := probe("http://" + addr + "/readyz"); err != nil {
		select {
		case e := <-serveErr:
			t.Fatalf("test server failed: %v", e)
		default:
		}
		t.Errorf("probe() = %v, want nil", err)
	}
}
