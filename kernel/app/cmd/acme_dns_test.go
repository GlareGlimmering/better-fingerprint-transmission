package cmd

import (
	"context"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestDNS01ChecksEveryAuthorityWithoutRecursiveTXT(t *testing.T) {
	const name = "_acme-challenge.cert.example."
	const expected = "this-order"
	var recursiveTXT, directQueries atomic.Int32
	var secondReady, secondAuthoritative atomic.Bool
	secondAuthoritative.Store(true)

	serveAuthority := func(address string, second bool) string {
		return serveDNS01Test(t, address, func(w dns.ResponseWriter, request *dns.Msg) {
			q := request.Question[0]
			if !request.RecursionDesired && q.Qtype == dns.TypeTXT && q.Name == name {
				directQueries.Add(1)
			}
			answer := new(dns.Msg).SetReply(request)
			answer.Authoritative = !second || secondAuthoritative.Load()
			value := expected
			if second && !secondReady.Load() {
				value = "some-other-order"
			}
			answer.Answer = []dns.RR{&dns.TXT{
				Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeTXT, Class: dns.ClassINET},
				Txt: []string{value},
			}}
			_ = w.WriteMsg(answer)
		})
	}
	_, port, err := net.SplitHostPort(serveAuthority("127.0.0.1:0", false))
	if err != nil {
		t.Fatal(err)
	}
	serveAuthority(net.JoinHostPort("127.0.0.2", port), true)

	recursor := serveDNS01Test(t, "127.0.0.1:0", func(w dns.ResponseWriter, request *dns.Msg) {
		q := request.Question[0]
		answer := new(dns.Msg).SetReply(request)
		header := dns.RR_Header{Name: q.Name, Rrtype: q.Qtype, Class: dns.ClassINET, Ttl: 60}
		switch q.Qtype {
		case dns.TypeSOA:
			if q.Name == "example." {
				answer.Answer = []dns.RR{&dns.SOA{Hdr: header, Ns: "first.example.", Mbox: "hostmaster.example.", Refresh: 60}}
			}
		case dns.TypeNS:
			answer.Answer = []dns.RR{&dns.NS{Hdr: header, Ns: "first.example."}, &dns.NS{Hdr: header, Ns: "second.example."}}
		case dns.TypeA:
			switch q.Name {
			case "first.example.":
				answer.Answer = []dns.RR{&dns.A{Hdr: header, A: net.IPv4(127, 0, 0, 1)}}
			case "second.example.":
				answer.Answer = []dns.RR{&dns.A{Hdr: header, A: net.IPv4(127, 0, 0, 2)}}
			}
		case dns.TypeTXT:
			recursiveTXT.Add(1)
			answer.Rcode = dns.RcodeNameError
		}
		_ = w.WriteMsg(answer)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := checkDNS01Propagation(ctx, name, expected, []string{recursor}, port); err == nil || !strings.Contains(err.Error(), "second.example.") {
		t.Fatalf("accepted a different TXT on the second authority: %v", err)
	}
	secondReady.Store(true)
	secondAuthoritative.Store(false)
	if err := checkDNS01Propagation(ctx, name, expected, []string{recursor}, port); err == nil || !strings.Contains(err.Error(), "second.example.") {
		t.Fatalf("accepted an answer without the authoritative flag: %v", err)
	}
	secondAuthoritative.Store(true)
	if err := checkDNS01Propagation(ctx, name, expected, []string{recursor}, port); err != nil {
		t.Fatalf("matching authoritative values did not pass: %v", err)
	}
	if recursiveTXT.Load() != 0 || directQueries.Load() < 4 {
		t.Fatalf("recursive TXT queries=%d, direct nonrecursive TXT queries=%d", recursiveTXT.Load(), directQueries.Load())
	}
}

func TestDNS01FallsBackToTCPForNonAuthoritativeUDP(t *testing.T) {
	// A transparent UDP DNS proxy can return a recursive response even to a
	// request addressed directly to a public authority.
	address := serveDNS01Test(t, "127.0.0.1:0", func(w dns.ResponseWriter, q *dns.Msg) {
		_ = w.WriteMsg(new(dns.Msg).SetReply(q))
	})
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	server := &dns.Server{
		Listener: listener,
		Handler: dns.HandlerFunc(func(w dns.ResponseWriter, q *dns.Msg) {
			response := new(dns.Msg).SetReply(q)
			response.Authoritative = true
			_ = w.WriteMsg(response)
		}),
		NotifyStartedFunc: func() { close(started) },
	}
	go func() { _ = server.ActivateAndServe() }()
	<-started
	t.Cleanup(func() { _ = server.Shutdown() })

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	query := new(dns.Msg).SetQuestion("_acme-challenge.example.", dns.TypeTXT)
	query.RecursionDesired = false
	response, err := exchangeDNS01TXT(ctx, query, address)
	if err != nil || response == nil || !response.Authoritative {
		t.Fatalf("did not get the TCP authority response: %v, %v", response, err)
	}
}

func serveDNS01Test(t *testing.T, address string, handler dns.HandlerFunc) string {
	t.Helper()
	conn, err := net.ListenPacket("udp4", address)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	server := &dns.Server{PacketConn: conn, Handler: handler, NotifyStartedFunc: func() { close(started) }}
	go func() { _ = server.ActivateAndServe() }()
	<-started
	t.Cleanup(func() { _ = server.Shutdown() })
	return conn.LocalAddr().String()
}
