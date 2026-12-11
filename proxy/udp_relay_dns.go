package proxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

type RelayDNSStatus struct {
	State       string     `json:"state"`
	IP          string     `json:"ip,omitempty"`
	LastAttempt *time.Time `json:"lastAttempt,omitempty"`
	LastSuccess *time.Time `json:"lastSuccess,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	Reason      string     `json:"reason,omitempty"`
}

func (h *Hysteria2Api) RelayDNSStatuses(secret string) (map[string]RelayDNSStatus, error) {
	if secret == "" || h.apiPort < 1 || h.apiPort > 65535 {
		return nil, errors.New("traffic stats unavailable")
	}
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/udp-relays", h.apiPort), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", secret)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("relay status HTTP %d", resp.StatusCode)
	}
	var statuses map[string]RelayDNSStatus
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&statuses); err != nil || statuses == nil {
		return nil, errors.New("invalid relay status response")
	}
	return statuses, nil
}
