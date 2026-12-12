package gce_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/After-Certainty/pade/internal/identity/gce"
)

func TestTokenHappyPath(t *testing.T) {
	t.Parallel()
	exp := time.Now().Add(time.Hour).Unix()
	tok := fakeJWT(map[string]any{"sub": "12345", "exp": exp, "iss": "https://accounts.google.com"})

	var gotAudience, gotFormat, gotFlavor string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Metadata-Flavor", "Google")
		gotAudience = r.URL.Query().Get("audience")
		gotFormat = r.URL.Query().Get("format")
		gotFlavor = r.Header.Get("Metadata-Flavor")
		_, _ = w.Write([]byte(tok))
	}))
	t.Cleanup(srv.Close)

	src := gce.NewForTest(srv.URL, srv.Client().Do)
	got, err := src.Token(context.Background(), "https://pade-broker.example")
	if err != nil {
		t.Fatal(err)
	}
	if got.Value != tok {
		t.Fatalf("token mismatch")
	}
	if got.ExpiresAt.Unix() != exp {
		t.Fatalf("expiresAt=%v want %d", got.ExpiresAt, exp)
	}
	if gotAudience != "https://pade-broker.example" || gotFormat != "full" {
		t.Fatalf("audience=%q format=%q", gotAudience, gotFormat)
	}
	if gotFlavor != "Google" {
		t.Fatalf("Metadata-Flavor=%q", gotFlavor)
	}
}

func TestAudienceURLEncoding(t *testing.T) {
	t.Parallel()
	exp := time.Now().Add(time.Hour).Unix()
	tok := fakeJWT(map[string]any{"sub": "1", "exp": exp})
	var rawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Metadata-Flavor", "Google")
		rawQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(tok))
	}))
	t.Cleanup(srv.Close)

	aud := "https://broker.example/path?x=1&y=2"
	src := gce.NewForTest(srv.URL, srv.Client().Do)
	if _, err := src.Token(context.Background(), aud); err != nil {
		t.Fatal(err)
	}
	want := "audience=" + url.QueryEscape(aud)
	if !strings.Contains(rawQuery, want) {
		t.Fatalf("rawQuery=%q want substring %q", rawQuery, want)
	}
	if !strings.Contains(rawQuery, "format=full") {
		t.Fatalf("missing format=full: %s", rawQuery)
	}
}

func TestEmptyAudience(t *testing.T) {
	t.Parallel()
	src := gce.NewForTest("http://127.0.0.1", func(*http.Request) (*http.Response, error) {
		t.Fatal("should not call metadata")
		return nil, nil
	})
	_, err := src.Token(context.Background(), "  ")
	if err == nil || !strings.Contains(err.Error(), "audience") {
		t.Fatalf("err=%v", err)
	}
}

func TestMalformedToken(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Metadata-Flavor", "Google")
		_, _ = w.Write([]byte("not-a-jwt"))
	}))
	t.Cleanup(srv.Close)
	src := gce.NewForTest(srv.URL, srv.Client().Do)
	_, err := src.Token(context.Background(), "aud")
	if err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Fatalf("err=%v", err)
	}
	if strings.Contains(err.Error(), "not-a-jwt") {
		t.Fatalf("error leaked token material: %v", err)
	}
}

func TestMissingExp(t *testing.T) {
	t.Parallel()
	tok := fakeJWT(map[string]any{"sub": "1"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Metadata-Flavor", "Google")
		_, _ = w.Write([]byte(tok))
	}))
	t.Cleanup(srv.Close)
	src := gce.NewForTest(srv.URL, srv.Client().Do)
	_, err := src.Token(context.Background(), "aud")
	if err == nil || !strings.Contains(err.Error(), "exp") {
		t.Fatalf("err=%v", err)
	}
}

func TestInvalidExp(t *testing.T) {
	t.Parallel()
	tok := fakeJWT(map[string]any{"sub": "1", "exp": "nope"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Metadata-Flavor", "Google")
		_, _ = w.Write([]byte(tok))
	}))
	t.Cleanup(srv.Close)
	src := gce.NewForTest(srv.URL, srv.Client().Do)
	_, err := src.Token(context.Background(), "aud")
	if err == nil || !strings.Contains(err.Error(), "exp") {
		t.Fatalf("err=%v", err)
	}
}

func TestHTTPFailure(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("unavailable"))
	}))
	t.Cleanup(srv.Close)
	src := gce.NewForTest(srv.URL, srv.Client().Do)
	_, err := src.Token(context.Background(), "aud")
	if err == nil || !strings.Contains(err.Error(), "http 503") {
		t.Fatalf("err=%v", err)
	}
	if strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("error leaked body: %v", err)
	}
}

func TestOversizedResponse(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(make([]byte, (8<<10)+16))
	}))
	t.Cleanup(srv.Close)
	src := gce.NewForTest(srv.URL, srv.Client().Do)
	_, err := src.Token(context.Background(), "aud")
	if err == nil || !strings.Contains(err.Error(), "size") {
		t.Fatalf("err=%v", err)
	}
}

func TestCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	src := gce.NewForTest("http://127.0.0.1:1", func(req *http.Request) (*http.Response, error) {
		return nil, req.Context().Err()
	})
	_, err := src.Token(ctx, "aud")
	if err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("err=%v", err)
	}
}

func TestErrorRedaction(t *testing.T) {
	t.Parallel()
	secret := fakeJWT(map[string]any{"sub": "1", "exp": time.Now().Add(time.Hour).Unix(), "secret": "leak-me"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, secret)
	}))
	t.Cleanup(srv.Close)
	src := gce.NewForTest(srv.URL, srv.Client().Do)
	_, err := src.Token(context.Background(), "aud")
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "leak-me") {
		t.Fatalf("error leaked token: %v", err)
	}
}

func TestDetectUsesMetadataHeaderAndDoesNotFollowRedirect(t *testing.T) {
	t.Parallel()
	called := false
	d := gce.DetectWith(context.Background(), "http://metadata.test", func(req *http.Request) (*http.Response, error) {
		called = true
		if req.Header.Get("Metadata-Flavor") != "Google" {
			t.Fatalf("missing metadata flavor header")
		}
		return &http.Response{StatusCode: http.StatusTemporaryRedirect, Body: io.NopCloser(strings.NewReader("redirect")), Header: make(http.Header), Request: req}, nil
	})
	if !called || d.Status != "inaccessible" || !strings.Contains(d.Detail, "redirected") {
		t.Fatalf("d=%+v", d)
	}
}

func TestDetectAvailableWithoutTokenRequest(t *testing.T) {
	t.Parallel()
	d := gce.DetectWith(context.Background(), "http://metadata.test", func(req *http.Request) (*http.Response, error) {
		if req.URL.RawQuery != "" {
			t.Fatalf("detection should not request token query: %q", req.URL.RawQuery)
		}
		h := make(http.Header)
		h.Set("Metadata-Flavor", "Google")
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok")), Header: h, Request: req}, nil
	})
	if d.Status != "available" {
		t.Fatalf("d=%+v", d)
	}
}

func TestDetectRequiresMetadataFlavorResponseHeader(t *testing.T) {
	t.Parallel()
	for _, flavor := range []string{"", "Amazon"} {
		t.Run(flavor, func(t *testing.T) {
			d := gce.DetectWith(context.Background(), "http://metadata.test", func(*http.Request) (*http.Response, error) {
				h := make(http.Header)
				h.Set("Metadata-Flavor", flavor)
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok")), Header: h}, nil
			})
			if d.Status != "inaccessible" {
				t.Fatalf("d=%+v", d)
			}
		})
	}
}

func TestDetectNetworkFailureIsIndeterminate(t *testing.T) {
	t.Parallel()
	d := gce.DetectWith(context.Background(), "http://metadata.test", func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("connection refused")
	})
	if d.Status != "indeterminate" {
		t.Fatalf("d=%+v", d)
	}
}

func TestMetadataClientDoesNotFollowRedirects(t *testing.T) {
	t.Parallel()
	redirected := make(chan struct{}, 1)
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected <- struct{}{}
		w.Header().Set("Metadata-Flavor", "Google")
		w.WriteHeader(http.StatusOK)
	}))
	defer destination.Close()
	source := httptest.NewServer(http.RedirectHandler(destination.URL, http.StatusTemporaryRedirect))
	defer source.Close()
	d := gce.DetectWith(context.Background(), source.URL, nil)
	if d.Status != "inaccessible" {
		t.Fatalf("d=%+v", d)
	}
	select {
	case <-redirected:
		t.Fatal("metadata client followed redirect")
	default:
	}
}

func TestMetadataClientBypassesProxy(t *testing.T) {
	proxyCalled := make(chan struct{}, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyCalled <- struct{}{}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxy.Close()
	metadata := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Metadata-Flavor", "Google")
		if r.URL.RawQuery == "" {
			_, _ = io.WriteString(w, "ok")
			return
		}
		_, _ = io.WriteString(w, fakeJWT(map[string]any{"exp": time.Now().Add(time.Hour).Unix()}))
	}))
	defer metadata.Close()
	metadataAddr := strings.TrimPrefix(metadata.URL, "http://")
	proxyAddr := strings.TrimPrefix(proxy.URL, "http://")
	dialer := func(ctx context.Context, _, address string) (net.Conn, error) {
		switch address {
		case "metadata.test:80":
			return (&net.Dialer{}).DialContext(ctx, "tcp", metadataAddr)
		case proxyAddr:
			return (&net.Dialer{}).DialContext(ctx, "tcp", proxyAddr)
		default:
			return nil, fmt.Errorf("unexpected dial address %q", address)
		}
	}
	client := gce.NewHTTPClientForTest(dialer)
	d := gce.DetectWithClient(context.Background(), "http://metadata.test", client)
	if d.Status != "available" {
		t.Fatalf("d=%+v", d)
	}
	select {
	case <-proxyCalled:
		t.Fatal("test hook unexpectedly used proxy")
	default:
	}
	if _, err := gce.NewForTestWithClient("http://metadata.test", client).Token(context.Background(), "aud"); err != nil {
		t.Fatalf("token request was not direct: %v", err)
	}
	select {
	case <-proxyCalled:
		t.Fatal("token client used proxy")
	default:
	}

	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxyClient := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL), DialContext: dialer}}
	if got := gce.DetectWithClient(context.Background(), "http://metadata.test", proxyClient); got.Status == "available" {
		t.Fatalf("proxy-enabled client unexpectedly reached metadata: %+v", got)
	}
	select {
	case <-proxyCalled:
	default:
		t.Fatal("proxy-enabled detection did not contact the proxy")
	}
	if _, err := gce.NewForTestWithClient("http://metadata.test", proxyClient).Token(context.Background(), "aud"); err == nil {
		t.Fatal("proxy-enabled token request unexpectedly succeeded")
	}
	select {
	case <-proxyCalled:
	default:
		t.Fatal("proxy-enabled token request did not contact the proxy")
	}
}

func TestDetectCanceledIsIndeterminate(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := gce.DetectWith(ctx, "http://metadata.test", func(req *http.Request) (*http.Response, error) { return nil, req.Context().Err() })
	if d.Status != "indeterminate" {
		t.Fatalf("d=%+v", d)
	}
}

func TestDetectUnexpectedResponseIsInaccessible(t *testing.T) {
	t.Parallel()
	d := gce.DetectWith(context.Background(), "http://metadata.test", func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: io.NopCloser(strings.NewReader("unavailable")), Header: make(http.Header)}, nil
	})
	if d.Status != "inaccessible" || !strings.Contains(d.Detail, "503") {
		t.Fatalf("d=%+v", d)
	}
}

func fakeJWT(claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload, err := json.Marshal(claims)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%s.%s.sig", header, base64.RawURLEncoding.EncodeToString(payload))
}
