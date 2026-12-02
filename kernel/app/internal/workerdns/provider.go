// Package workerdns implements the DNS-01 provider contract used by CertMagic.
package workerdns

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/libdns/libdns"
)

const recordsPath = "/v1/acme/txt"

var (
	credentialPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}\.[a-f0-9]{64}$`)
	challengePattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	recordIDPattern   = regexp.MustCompile(`^[a-f0-9]{32}$`)
)

type Provider struct {
	endpoint url.URL
	token    string
	client   *http.Client
}

var (
	_ libdns.RecordAppender = (*Provider)(nil)
	_ libdns.RecordDeleter  = (*Provider)(nil)
)

func New(workerURL, credential string) (*Provider, error) {
	endpoint, err := url.Parse(workerURL)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" ||
		endpoint.User != nil || endpoint.RawQuery != "" || endpoint.ForceQuery ||
		endpoint.Fragment != "" || (endpoint.EscapedPath() != "" && endpoint.EscapedPath() != "/") {
		return nil, errors.New("ACME Worker URL must be an HTTPS origin")
	}
	if !credentialPattern.MatchString(credential) {
		return nil, errors.New("invalid ACME Worker node credential")
	}
	return &Provider{
		endpoint: *endpoint,
		token:    credential,
		client: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

type challenge struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type presentedRecord struct {
	record libdns.Record
	handle string
	owner  *Provider
}

func (r presentedRecord) RR() libdns.RR { return r.record.RR() }

// CertMagic presents one record at a time and passes the returned record
// back unchanged during cleanup.
func (p *Provider) AppendRecords(ctx context.Context, zone string, records []libdns.Record) ([]libdns.Record, error) {
	if len(records) != 1 || records[0] == nil {
		return nil, errors.New("ACME Worker expects one challenge record")
	}
	rr := records[0].RR()
	name := strings.ToLower(strings.TrimSuffix(libdns.AbsoluteName(rr.Name, zone), "."))
	if rr.Type != "TXT" || !strings.HasPrefix(name, "_acme-challenge.") ||
		!challengePattern.MatchString(rr.Data) {
		return nil, errors.New("ACME Worker expects a DNS-01 TXT record")
	}
	body, err := json.Marshal(challenge{Name: name, Value: rr.Data})
	if err != nil {
		return nil, err
	}
	raw, err := p.call(ctx, http.MethodPost, recordsPath, body, http.StatusOK)
	if err != nil {
		return nil, err
	}
	var result struct{ Handle string }
	prefix := name + "~"
	if json.Unmarshal(raw, &result) != nil || !strings.HasPrefix(result.Handle, prefix) ||
		!recordIDPattern.MatchString(strings.TrimPrefix(result.Handle, prefix)) {
		return nil, errors.New("ACME Worker returned an invalid cleanup handle")
	}
	return []libdns.Record{presentedRecord{records[0], result.Handle, p}}, nil
}

func (p *Provider) DeleteRecords(ctx context.Context, _ string, records []libdns.Record) ([]libdns.Record, error) {
	if len(records) != 1 {
		return nil, errors.New("ACME Worker expects one cleanup record")
	}
	record, ok := records[0].(presentedRecord)
	if !ok || record.owner != p {
		return nil, errors.New("missing ACME Worker cleanup handle")
	}
	if _, err := p.call(ctx, http.MethodDelete, recordsPath+"/"+record.handle, nil, http.StatusNoContent); err != nil {
		return nil, err
	}
	return records, nil
}

func (p *Provider) call(ctx context.Context, method, path string, payload []byte, expectedStatus int) ([]byte, error) {
	endpoint := p.endpoint
	endpoint.Path = path
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), bytes.NewReader(payload))
		if err != nil {
			return nil, errors.New("could not construct ACME Worker request")
		}
		req.Header.Set("Authorization", "Bearer "+p.token)
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/json")
		}
		response, err := p.client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempt == 0 {
				continue
			}
			return nil, errors.New("ACME Worker request failed")
		}
		raw, readErr := io.ReadAll(io.LimitReader(response.Body, 2049))
		response.Body.Close()
		switch {
		case response.StatusCode >= 500 && attempt == 0:
			continue
		case response.StatusCode != expectedStatus:
			return nil, fmt.Errorf("ACME Worker returned HTTP %d", response.StatusCode)
		case readErr != nil && attempt == 0:
			continue
		case readErr != nil || len(raw) > 2048:
			return nil, errors.New("invalid ACME Worker response")
		default:
			return raw, nil
		}
	}
	return nil, errors.New("ACME Worker retry failed")
}
