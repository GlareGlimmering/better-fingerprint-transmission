package cmd

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/mholt/acmez/v3/acme"
	"github.com/miekg/dns"
	"go.uber.org/zap"
)

const (
	acmeAuthorityPort         = "53"
	acmeDNSPropagationTimeout = 2 * time.Minute
	acmeDNSStartupTimeout     = 4 * time.Minute
	acmeDNSQueryTimeout       = 3 * time.Second
)

type authoritativeDNS01Solver struct {
	*certmagic.DNS01Solver
}

// Wait checks the exact challenge TXT on each authoritative server. Cached
// recursive data can still locate the zone and its NS, but a cached negative
// TXT answer cannot delay verification of a record that is already published.
func (s *authoritativeDNS01Solver) Wait(ctx context.Context, challenge acme.Challenge) error {
	name := dns.CanonicalName(challenge.DNS01TXTRecordName())
	if s.OverrideDomain != "" {
		name = dns.CanonicalName(s.OverrideDomain)
	}
	ctx, cancel := context.WithTimeout(ctx, acmeDNSPropagationTimeout)
	defer cancel()

	expected := challenge.DNS01KeyAuthorization()
	for {
		err := checkDNS01Propagation(ctx, name, expected, s.Resolvers, acmeAuthorityPort)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for DNS-01 TXT propagation at %s: %w (last check: %v)", name, ctx.Err(), err)
		case <-time.After(2 * time.Second):
		}
	}
}

func checkDNS01Propagation(ctx context.Context, name, expected string, recursors []string, authorityPort string) error {
	zone, err := certmagic.FindZoneByFQDN(ctx, zap.NewNop(), name, recursors)
	if err != nil {
		return err
	}

	var lastErr error
	for _, recursor := range recursors {
		resolver := &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
				dialer := net.Dialer{Timeout: acmeDNSQueryTimeout}
				return dialer.DialContext(ctx, network, recursor)
			},
		}
		lookupCtx, cancel := context.WithTimeout(ctx, acmeDNSQueryTimeout)
		servers, err := resolver.LookupNS(lookupCtx, zone)
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		for _, server := range servers {
			if err := checkDNS01Authority(ctx, resolver, name, expected, server.Host, authorityPort); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("discover authoritative servers for %s: %w", zone, lastErr)
}

func checkDNS01Authority(ctx context.Context, resolver *net.Resolver, name, expected, host, authorityPort string) error {
	lookupCtx, cancel := context.WithTimeout(ctx, acmeDNSQueryTimeout)
	addresses, err := resolver.LookupIPAddr(lookupCtx, host)
	cancel()
	if err != nil {
		return fmt.Errorf("resolve authoritative server %s: %w", host, err)
	}
	// Accept a definitive response from one address of each NS. Try the
	// other addresses if an address family is unreachable or non-authoritative.
	query := new(dns.Msg).SetQuestion(name, dns.TypeTXT)
	query.RecursionDesired = false
	query.SetEdns0(1232, false)
	for _, address := range addresses {
		endpoint := net.JoinHostPort(address.String(), authorityPort)
		response, err := exchangeDNS01TXT(ctx, query, endpoint)
		if err != nil || response == nil || !response.Authoritative || response.Truncated {
			continue
		}
		switch response.Rcode {
		case dns.RcodeSuccess:
			for _, answer := range response.Answer {
				txt, ok := answer.(*dns.TXT)
				if ok && strings.EqualFold(txt.Hdr.Name, name) && strings.Join(txt.Txt, "") == expected {
					return nil
				}
			}
			return fmt.Errorf("TXT value not visible on authoritative server %s", host)
		case dns.RcodeNameError:
			return fmt.Errorf("TXT name not visible on authoritative server %s", host)
		}
	}
	return fmt.Errorf("no usable authoritative response from %s", host)
}

func exchangeDNS01TXT(ctx context.Context, query *dns.Msg, endpoint string) (*dns.Msg, error) {
	client := dns.Client{Timeout: acmeDNSQueryTimeout}
	response, _, err := client.ExchangeContext(ctx, query, endpoint)
	// Some networks intercept UDP DNS, even when addressed to a public
	// authority. An answer without AA cannot verify propagation.
	if ctx.Err() == nil && (err != nil || (response != nil && (response.Truncated || !response.Authoritative))) {
		client.Net = "tcp"
		response, _, err = client.ExchangeContext(ctx, query, endpoint)
	}
	return response, err
}
