package trafficlogger

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDNSRelayStatusRequiresSecret(t *testing.T) {
	for _, tc := range []struct {
		secret, auth string
		code         int
	}{
		{"", "", 404}, {"fixture", "", 401}, {"fixture", "wrong", 401}, {"fixture", "fixture", 200},
	} {
		called := false
		s := NewTrafficStatsServerWithRelayStatus(tc.secret, func() any { called = true; return map[string]string{"exit": "ready"} })
		req := httptest.NewRequest("GET", "/udp-relays", nil)
		req.Header.Set("Authorization", tc.auth)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		require.Equal(t, tc.code, w.Code)
		require.Equal(t, tc.code == 200, called)
		if called {
			require.JSONEq(t, `{"exit":"ready"}`, w.Body.String())
		}
	}
}
