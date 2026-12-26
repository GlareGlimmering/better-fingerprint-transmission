package proxy

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUDPFragmentDiagnostics(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/udp-fragments" || r.Method != "GET" {
			t.Error("unexpected request")
			w.WriteHeader(404)
			return
		}
		switch r.Header.Get("Authorization") {
		case "valid":
			fmt.Fprint(w, `{"uplink":{"received":12,"fragments":6,"reassembled":2,"expired":0,"conflicts":0,"evicted":0},"downlink":{"original":5,"fragmented":1,"fragmentsSent":2,"sendFailures":0,"idExhausted":7,"maxFragmentPayload":1380,"sendMicros":33,"extra":8}}`)
		case "partial":
			fmt.Fprint(w, "{}")
		case "redirect":
			http.Redirect(w, r, "/wrong", 302)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	api := NewHysteria2Api(int64(srv.Listener.Addr().(*net.TCPAddr).Port))
	for _, secret := range []string{"", "bad", "redirect", "partial"} {
		if v, err := api.UDPFragments(secret); err == nil || v != nil {
			t.Fatal("expected unavailable diagnostics")
		}
	}
	v, err := api.UDPFragments("valid")
	if err != nil || v["downlink"]["idExhausted"] != 7 || v["uplink"]["reassembled"] != 2 || len(v["downlink"]) != 7 {
		t.Fatal(v, err)
	}
}
