package engine

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMetadataClientPolicy(t *testing.T) {
	first := newMetadataHTTPClient(time.Second)
	second := newMetadataHTTPClient(2 * time.Second)
	if first.CheckRedirect == nil || !errors.Is(first.CheckRedirect(nil, nil), http.ErrUseLastResponse) {
		t.Error("metadata client must refuse redirects")
	}
	transport := first.Transport.(*http.Transport)
	if first.Transport != second.Transport || transport.IdleConnTimeout <= 0 || transport.MaxIdleConns <= 0 {
		t.Error("metadata clients must share a bounded idle pool")
	}
}

func TestMetadataClientRejectsRedirect(t *testing.T) {
	client := newMetadataHTTPClient(time.Second)
	if client.CheckRedirect == nil || !errors.Is(client.CheckRedirect(nil, nil), http.ErrUseLastResponse) {
		t.Fatal("redirect refusal must be configured before making a request")
	}
	var requests, followups atomic.Int32
	server := newMetadataTestServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/" {
			requests.Add(1)
			http.Redirect(w, req, "/next", http.StatusFound)
			return
		}
		followups.Add(1)
	}))
	t.Cleanup(server.Close)
	if runtime.GOOS == "plan9" {
		client.Transport = server.Client().Transport
	}
	if _, _, ok := fetchMetadata(t.Context(), client, http.MethodGet, server.URL, nil); ok {
		t.Error("redirect returned available metadata")
	}
	if got := requests.Load(); got != 1 {
		t.Errorf("initial requests = %d, want one", got)
	}
	if got := followups.Load(); got != 0 {
		t.Errorf("follow-up requests = %d, want zero", got)
	}
}

func TestMetadataClientReusesConnectionsAndExpiresIdleOnes(t *testing.T) {
	closed := make(chan struct{}, 2)
	server := startMetadataTestServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("metadata"))
	}), func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			closed <- struct{}{}
		}
	})
	t.Cleanup(server.Close)
	first, second := newMetadataHTTPClient(time.Second), newMetadataHTTPClient(time.Second)
	transport := first.Transport.(*http.Transport).Clone()
	if runtime.GOOS == "plan9" {
		transport.DialContext = server.Client().Transport.(*http.Transport).DialContext
	}
	transport.IdleConnTimeout = 500 * time.Millisecond
	first.Transport, second.Transport = transport, transport
	for i, client := range []*http.Client{first, second} {
		var reused atomic.Bool
		ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{
			GotConn: func(info httptrace.GotConnInfo) { reused.Store(info.Reused) },
		})
		_, _, ok := fetchMetadata(ctx, client, http.MethodGet, server.URL, nil)
		if !ok || reused.Load() != (i == 1) {
			t.Fatalf("request %d available = %v, reused = %v", i, ok, reused.Load())
		}
	}
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("metadata connection did not close after becoming idle")
	}
}

func TestNewMetadataHTTPClientIsProxyLess(t *testing.T) {
	client := newMetadataHTTPClient(3 * time.Second)
	if client.Timeout != 3*time.Second {
		t.Fatalf("Timeout = %v, want 3s", client.Timeout)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport = %T, want *http.Transport", client.Transport)
	}
	// A nil Proxy func means link-local metadata requests cannot be redirected
	// off-host by a configured HTTP(S)_PROXY.
	if transport.Proxy != nil {
		t.Fatal("Transport.Proxy != nil, want proxy-less client")
	}
}

func TestFetchMetadataReturnsBodyAndHeadersOn200(t *testing.T) {
	server := newMetadataTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Token"); got != "secret" {
			t.Fatalf("X-Token = %q, want secret (headers not passed through)", got)
		}
		w.Header().Set("Metadata-Flavor", "Google")
		_, _ = w.Write([]byte("  raw-body  "))
	}))
	t.Cleanup(server.Close)

	body, header, ok := fetchMetadata(context.Background(), server.Client(), http.MethodGet, server.URL, map[string]string{"X-Token": "secret"})
	if !ok {
		t.Fatal("ok = false, want true for 200")
	}
	// The body is returned untrimmed; trimming is the caller's contract.
	if body != "  raw-body  " {
		t.Fatalf("body = %q, want untrimmed raw-body", body)
	}
	if header.Get("Metadata-Flavor") != "Google" {
		t.Fatalf("response header Metadata-Flavor = %q, want Google", header.Get("Metadata-Flavor"))
	}
}

func TestFetchMetadataFailsClosedOnNon200(t *testing.T) {
	server := newMetadataTestServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	}))
	t.Cleanup(server.Close)

	body, header, ok := fetchMetadata(context.Background(), server.Client(), http.MethodGet, server.URL, nil)
	if ok || body != "" || header != nil {
		t.Fatalf("fetchMetadata(403) = (%q, %v, %v), want fail-closed", body, header, ok)
	}
}

func TestFetchMetadataFailsClosedOnRequestBuildError(t *testing.T) {
	// A control character in the URL makes http.NewRequestWithContext fail
	// before any network call.
	body, header, ok := fetchMetadata(context.Background(), http.DefaultClient, http.MethodGet, "http://\x7f/bad", nil)
	if ok || body != "" || header != nil {
		t.Fatalf("fetchMetadata(bad url) = (%q, %v, %v), want fail-closed", body, header, ok)
	}
}

func TestFetchMetadataFailsClosedOnTransportError(t *testing.T) {
	server := newMetadataTestServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := server.URL
	server.Close() // nothing is listening now

	if _, _, ok := fetchMetadata(context.Background(), server.Client(), http.MethodGet, url, nil); ok {
		t.Fatal("ok = true, want fail-closed on transport error")
	}
}

func TestFetchMetadataCapsBodyAtOneMebibyte(t *testing.T) {
	server := newMetadataTestServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", metadataMaxBodyBytes+4096)))
	}))
	t.Cleanup(server.Close)

	body, _, ok := fetchMetadata(context.Background(), server.Client(), http.MethodGet, server.URL, nil)
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if len(body) != metadataMaxBodyBytes {
		t.Fatalf("body length = %d, want capped at %d", len(body), metadataMaxBodyBytes)
	}
}

func newMetadataTestServer(handler http.Handler) *httptest.Server {
	return startMetadataTestServer(handler, nil)
}

func startMetadataTestServer(handler http.Handler, state func(net.Conn, http.ConnState)) *httptest.Server {
	if runtime.GOOS != "plan9" {
		s := httptest.NewUnstartedServer(handler)
		s.Config.ConnState = state
		s.Start()
		return s
	}
	// Plan 9 may have no TCP loopback interface. Keep real HTTP over net.Pipe.
	l := &metadataListener{connections: make(chan net.Conn), done: make(chan struct{})}
	s := &httptest.Server{Listener: l, Config: &http.Server{Handler: handler, ConnState: state}}
	s.Start()
	s.Client().Transport.(*http.Transport).DialContext = l.dial
	return s
}

type metadataListener struct {
	connections chan net.Conn
	done        chan struct{}
	once        sync.Once
}

func (l *metadataListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} }
func (l *metadataListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return nil
}
func (l *metadataListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.connections:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}
func (l *metadataListener) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case l.connections <- server:
		return client, nil
	case <-l.done:
	case <-ctx.Done():
	}
	client.Close()
	server.Close()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, net.ErrClosed
}
