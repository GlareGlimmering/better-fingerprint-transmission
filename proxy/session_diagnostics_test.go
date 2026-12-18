package proxy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessionDiagnostics(t *testing.T) {
	dir := t.TempDir()
	l := sessionLog{dir: dir}
	now := time.Date(2026, 12, 18, 11, 0, 0, 0, time.UTC)
	for _, day := range []string{"2026-12-11.jsonl", "2026-12-12.jsonl", "other.jsonl"} {
		if err := os.WriteFile(filepath.Join(dir, day), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, line := range []string{"BFT_SESSION 2 3 token=secret", "BFT_SESSION 2 3 connected private", "BFT_SESSION -1 3 connected"} {
		if !consumeSessionEvent(line) {
			t.Fatal("protocol not recognized")
		}
	}
	if len(sessionQueue) != 0 {
		t.Fatal("invalid record admitted")
	}
	consumeSessionEvent("BFT_SESSION 2 3 connection_limit")
	select {
	case e := <-sessionQueue:
		e.Time = now
		for i := 0; i < 10; i++ {
			l.record(e)
		}
	default:
		t.Fatal("valid diagnostic missing")
	}
	l.flush()
	l.file.Close()
	data, err := os.ReadFile(filepath.Join(dir, "2026-12-18.jsonl"))
	if err != nil || strings.Count(string(data), "connection_limit") != 2 || !strings.Contains(string(data), `"count":9`) {
		t.Fatal("bad aggregation")
	}
	if _, err := os.Stat(filepath.Join(dir, "2026-12-11.jsonl")); !os.IsNotExist(err) {
		t.Fatal("old file retained")
	}
	for _, name := range []string{"2026-12-12.jsonl", "other.jsonl", "2026-12-18.jsonl"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Mode().Perm() != 0600 {
			t.Fatal(name)
		}
	}
}
