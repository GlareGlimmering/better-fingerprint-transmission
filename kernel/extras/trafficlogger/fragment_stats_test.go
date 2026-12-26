package trafficlogger

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFragmentStatsAuthorization(t *testing.T) {
	for _, tc := range []struct {
		secret, auth string
		code         int
	}{{"", "", 404}, {"test", "", 401}, {"test", "test", 200}} {
		s := NewTrafficStatsServer(tc.secret)
		req := httptest.NewRequest("GET", "/udp-fragments", nil)
		req.Header.Set("Authorization", tc.auth)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		require.Equal(t, tc.code, w.Code)
		if tc.code == 200 {
			require.Contains(t, w.Body.String(), "idExhausted")
			require.Contains(t, w.Body.String(), "reassembled")
		}
	}
}
