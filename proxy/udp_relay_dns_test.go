package proxy

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRelayDNSUsesAuthenticatedLoopbackWithoutRedirects(t *testing.T) {

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/udp-relays" || r.Method != "GET" {
			t.Errorf("unexpected request path or method")
			w.WriteHeader(404)
			return
		}
		if r.Header.Get("Authorization") != "fixture" && r.Header.Get("Authorization") != "redirect" {
			w.WriteHeader(401)
			return
		}
		if r.Header.Get("Authorization") == "redirect" {
			http.Redirect(w, r, "/wrong", 302)
			return
		}
		fmt.Fprint(w, `{"A":{"state":"stale","ip":"11.22.33.44","reason":"lookup_failed","lastAttempt":"2026-12-10T01:02:03.123Z","lastSuccess":"2026-12-10T01:01:43Z","expiresAt":"2026-12-10T01:03:13Z"}}`)
	}))
	defer server.Close()
	api := NewHysteria2Api(int64(server.Listener.Addr().(*net.TCPAddr).Port))
	if _, err := api.RelayDNSStatuses("bad"); err == nil {
		t.Fatal("accepted bad auth")
	}
	m, err := api.RelayDNSStatuses("fixture")
	s := m["A"]
	if err != nil || s.State != "stale" || s.Reason != "lookup_failed" || s.IP != "11.22.33.44" || s.LastSuccess == nil || s.LastAttempt == nil || s.ExpiresAt == nil {
		t.Fatalf("status: %v, %v", s, err)
	}
	if _, err := api.RelayDNSStatuses("redirect"); err == nil {
		t.Fatal("accepted redirect")
	}
}
