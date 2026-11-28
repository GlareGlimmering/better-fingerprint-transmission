package tinydoh

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func TestResolver(t *testing.T) {
	name := dnsmessage.MustNewName("example.test.")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/dns-query" || r.Header.Get("Content-Type") != "application/dns-message" {
			http.Error(w, "unexpected DoH request", http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(r.Body)
		var query dnsmessage.Message
		if err != nil || query.Unpack(body) != nil || len(query.Questions) != 1 || query.Questions[0].Name != name {
			http.Error(w, "unexpected DNS question", http.StatusBadRequest)
			return
		}
		question := query.Questions[0]
		answer := dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET, TTL: 60}}
		switch question.Type {
		case dnsmessage.TypeA:
			answer.Body = &dnsmessage.AResource{A: [4]byte{192, 0, 2, 10}}
		case dnsmessage.TypeAAAA:
			answer.Body = &dnsmessage.AAAAResource{AAAA: [16]byte{0x20, 1, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 10}}
		default:
			http.Error(w, "unexpected record type", http.StatusBadRequest)
			return
		}
		response := dnsmessage.Message{
			Header:    dnsmessage.Header{ID: query.ID, Response: true},
			Questions: query.Questions,
			Answers:   []dnsmessage.Resource{answer},
		}
		payload, err := response.Pack()
		if err != nil {
			http.Error(w, "cannot pack DNS answer", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	resolver := &Resolver{URL: server.URL + "/dns-query", HTTPClient: server.Client()}
	for _, tc := range []struct {
		want   string
		lookup func(string) ([]net.IP, error)
	}{
		{"192.0.2.10", resolver.LookupA},
		{"2001:db8::a", resolver.LookupAAAA},
	} {
		records, err := tc.lookup("example.test")
		if err != nil || len(records) != 1 || !records[0].Equal(net.ParseIP(tc.want)) {
			t.Errorf("want %s, got %v (error %v)", tc.want, records, err)
		}
	}
}
