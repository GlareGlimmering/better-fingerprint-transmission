package workerdns

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/libdns/libdns"
)

const testName = "_acme-challenge.cert.example.test"

func TestCertMagicRecordRoundTrip(t *testing.T) {
	token := "test-node." + strings.Repeat("a", 64)
	value := strings.Repeat("A", 43)
	handle := testName + "~" + strings.Repeat("b", 32)
	var createCalls, deleteCalls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("wrong credential")
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == recordsPath:
			var input challenge
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input != (challenge{testName, value}) {
				t.Error("wrong challenge request")
			}
			if createCalls.Add(1) == 1 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"handle": handle})
		case r.Method == http.MethodDelete && r.URL.Path == recordsPath+"/"+handle:
			deleteCalls.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected endpoint: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	provider, err := New(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	provider.client.Transport = server.Client().Transport
	ctx := context.Background()
	original := libdns.RR{Type: "TXT", Name: "_acme-challenge.cert", Data: value}
	presented, err := provider.AppendRecords(ctx, "example.test.", []libdns.Record{original})
	if err != nil {
		t.Fatal(err)
	}
	if len(presented) != 1 || presented[0].RR() != original {
		t.Fatal("the returned record must still expose the original RR for propagation checks")
	}
	if _, err := provider.DeleteRecords(ctx, "example.test.", []libdns.Record{original}); err == nil {
		t.Fatal("deletion should require the returned record")
	}
	if _, err := provider.DeleteRecords(ctx, "example.test.", presented); err != nil {
		t.Fatal(err)
	}
	if createCalls.Load() != 2 || deleteCalls.Load() != 1 {
		t.Fatal("expected one retry followed by one cleanup")
	}
}

func TestRejectsInsecureURLAndRedirect(t *testing.T) {
	token := "test-node." + strings.Repeat("a", 64)
	if _, err := New("http://example.test", token); err == nil {
		t.Fatal("plaintext URLs must be rejected")
	}
	var redirectCalls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != recordsPath {
			redirectCalls.Add(1)
		}
		w.Header().Set("Location", "/other")
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	provider, err := New(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	provider.client.Transport = server.Client().Transport
	original := libdns.RR{Type: "TXT", Name: "_acme-challenge.cert", Data: strings.Repeat("A", 43)}
	_, err = provider.AppendRecords(context.Background(), "example.test.", []libdns.Record{original})
	if err == nil || strings.Contains(err.Error(), token) || redirectCalls.Load() != 0 {
		t.Fatal("redirect must fail without forwarding or exposing the credential")
	}
}
