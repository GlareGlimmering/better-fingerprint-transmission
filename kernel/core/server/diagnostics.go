package server

import (
	"errors"
	"net"
	"syscall"

	"github.com/apernet/quic-go"
)

func (h *h3sHandler) event(reason string) {
	if h.config.SessionEvent != nil {
		h.config.SessionEvent(h.accountID, h.connID, reason)
	}
}

func disconnectReason(err error) string {
	var idle *quic.IdleTimeoutError
	var app *quic.ApplicationError
	switch {
	case errors.As(err, &idle):
		return "idle_timeout"
	case errors.As(err, &app):
		if app.Remote {
			return "client_close"
		}
		if app.ErrorCode == closeErrCodeTrafficLimitReached {
			return "policy_close"
		}
		return "server_close"
	case err == nil:
		return "closed"
	default:
		return "transport_error"
	}
}

func dialReason(kind string, err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return kind + "_dial_refused"
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return kind + "_dial_unreachable"
	case errors.As(err, &ne) && ne.Timeout():
		return kind + "_dial_timeout"
	default:
		return kind + "_dial_failed"
	}
}
