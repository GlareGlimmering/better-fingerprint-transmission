package proxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

// Only protocol constants and numeric IDs cross this boundary. Never persist
// arbitrary Core output, usernames, endpoints, or error strings here.
var sessionReason = regexp.MustCompile(`^(connected|client_close|server_close|closed|idle_timeout|policy_close|transport_error|auth_rejected|binding_unavailable|admission_rejected|handshake_closed|registry_missing|bandwidth_rejected|maintenance|admission_changed|settlement_pending|settlement_expired|connection_limit|(tcp|udp)_dial_(refused|unreachable|timeout|failed)|request_invalid|authentication_failed|runtime_unavailable|account_lookup_failed|connection_password_mismatch|account_disabled|quota_exhausted|account_expired|kick_restricted|device_limit_invalid|connection_time_update_failed)$`)

type sessionEvent struct {
	Time       time.Time `json:"time"`
	Account    int64     `json:"account_id,omitempty"`
	Connection uint32    `json:"connection,omitempty"`
	Reason     string    `json:"reason"`
	Count      int       `json:"count"`
}

var sessionOnce sync.Once
var sessionQueue = make(chan sessionEvent, 2048)

func startDiagnostics() {
	sessionOnce.Do(func() {
		go func() {
			var log sessionLog
			log.dir = "logs/sessions"
			tick := time.NewTicker(time.Minute)
			defer tick.Stop()
			log.rotate(time.Now().UTC())
			for {
				select {
				case event := <-sessionQueue:
					log.record(event)
				case <-tick.C:
					log.flush()
					if log.file == nil {
						log.day = ""
					}
					log.rotate(time.Now().UTC())
				}
			}
		}()
	})
}

func SessionDiagnostic(account int64, conn uint32, reason string) {
	if account < 0 || !sessionReason.MatchString(reason) {
		return
	}
	select {
	case sessionQueue <- sessionEvent{time.Now().UTC(), account, conn, reason, 1}:
	default: // Never delay authentication or drain of Core stderr for disk I/O.
	}
}

func consumeSessionEvent(line string) bool {
	if !strings.HasPrefix(line, "BFT_SESSION ") {
		return false
	}
	fields := strings.Fields(line)
	if len(fields) == 4 {
		id, e := strconv.ParseInt(fields[1], 10, 64)
		conn, f := strconv.ParseUint(fields[2], 10, 32)
		if e == nil && f == nil {
			SessionDiagnostic(id, uint32(conn), fields[3])
		}
	}
	return true
}

type burstKey struct {
	account int64
	reason  string
}
type sessionLog struct {
	dir, day string
	file     *os.File
	bursts   map[burstKey]sessionEvent
	size     int64
	warned   bool
}

func (l *sessionLog) record(e sessionEvent) {
	l.rotate(e.Time)
	switch e.Reason {
	case "connected", "closed", "client_close", "server_close", "idle_timeout", "policy_close", "transport_error":
		l.append(e)
	default:
		k := burstKey{e.Account, e.Reason}
		if prev, ok := l.bursts[k]; ok {
			prev.Count++
			prev.Time = e.Time
			if prev.Connection != e.Connection {
				prev.Connection = 0
			}
			l.bursts[k] = prev
			return
		}
		if len(l.bursts) >= 2048 {
			return
		}
		l.append(e)
		e.Count = 0 // Only additional occurrences are written at flush.
		l.bursts[k] = e
	}
}

func (l *sessionLog) flush() {
	for k, e := range l.bursts {
		if e.Count > 0 {
			l.append(e)
		}
		delete(l.bursts, k)
	}
}

func (l *sessionLog) warn() {
	if !l.warned {
		logrus.Warn("session diagnostics unavailable or daily limit reached")
		l.warned = true
	}
}

func (l *sessionLog) rotate(now time.Time) {
	day := now.Format("2006-01-02")
	if l.day == day {
		return
	}
	if l.bursts == nil {
		l.bursts = make(map[burstKey]sessionEvent)
	}
	if l.file != nil {
		l.flush()
		l.file.Close()
		l.file = nil
	}
	l.day = day
	if os.MkdirAll(l.dir, 0700) != nil {
		l.warn()
		return
	}
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		l.warn()
		return
	}
	for _, entry := range entries {
		d, err := time.Parse("2006-01-02.jsonl", entry.Name())
		if err == nil && entry.Type().IsRegular() && d.Format("2006-01-02") < now.AddDate(0, 0, -6).Format("2006-01-02") {
			if os.Remove(filepath.Join(l.dir, entry.Name())) != nil {
				l.warn()
			}
		}
	}
	f, err := os.OpenFile(filepath.Join(l.dir, day+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		l.warn()
		return
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		l.warn()
		return
	}
	l.file = f
	l.size = info.Size()
	l.warned = false
}

func (l *sessionLog) append(e sessionEvent) {
	if l.file == nil {
		return
	}
	data, err := json.Marshal(e)
	if err != nil || l.size+int64(len(data))+1 > 8<<20 {
		l.warn()
		return
	}
	n, err := l.file.Write(append(data, '\n'))
	l.size += int64(n)
	if err != nil {
		l.warn()
	}
}
