package server

import (
	"fmt"
	"syscall"
	"testing"

	"github.com/apernet/quic-go"
)

func TestSessionReasons(t *testing.T) {
	if disconnectReason(fmt.Errorf("wrap: %w", &quic.IdleTimeoutError{})) != "idle_timeout" ||
		disconnectReason(&quic.ApplicationError{Remote: true}) != "client_close" ||
		dialReason("tcp", fmt.Errorf("private: %w", syscall.ECONNREFUSED)) != "tcp_dial_refused" ||
		dialReason("udp", syscall.ENETUNREACH) != "udp_dial_unreachable" {
		t.Fatal("misclassified session event")
	}
}
