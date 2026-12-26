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
	var statuses map[string]RelayDNSStatus
	if err := h.readPrivateStats(secret, "udp-relays", &statuses); err != nil {
		return nil, err
	}
	if statuses == nil {
		return nil, errors.New("invalid relay status response")
	}
	return statuses, nil
}

func (h *Hysteria2Api) UDPFragments(secret string) (map[string]map[string]uint64, error) {
	var raw map[string]map[string]uint64
	if err := h.readPrivateStats(secret, "udp-fragments", &raw); err != nil {
		return nil, err
	}
	result := map[string]map[string]uint64{}
	for direction, keys := range map[string][]string{
		"uplink":   {"received", "fragments", "reassembled", "expired", "conflicts", "evicted"},
		"downlink": {"original", "fragmented", "fragmentsSent", "sendFailures", "idExhausted", "maxFragmentPayload", "sendMicros"},
	} {
		result[direction] = map[string]uint64{}
		for _, k := range keys {
			v, ok := raw[direction][k]
			if !ok {
				return nil, errors.New("incomplete UDP fragment diagnostics")
			}
			result[direction][k] = v
		}
	}
	return result, nil
}

func (h *Hysteria2Api) readPrivateStats(secret, path string, dst any) error {
	if secret == "" || h.apiPort < 1 || h.apiPort > 65535 {
		return errors.New("traffic stats unavailable")
	}
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/%s", h.apiPort, path), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", secret)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("relay status HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(dst); err != nil {
		return errors.New("invalid private statistics response")
	}
	return nil
}
