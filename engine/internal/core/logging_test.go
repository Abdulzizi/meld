package core

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatingWriterRollover(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "meld.log")
	w, err := newRotatingWriter(path, 100, 2)
	if err != nil {
		t.Fatalf("new rotating writer: %v", err)
	}
	payload := bytes.Repeat([]byte("a"), 60)
	for i := 0; i < 5; i++ {
		if _, err := w.Write(payload); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("log files = %d, want 3 (current + two backups)", len(entries))
	}
	for _, name := range []string{"meld.log", "meld.log.1", "meld.log.2"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("stat %s: %v", name, err)
		}
		if info.Size() > 100 {
			t.Fatalf("%s size = %d, want <= 100", name, info.Size())
		}
	}
}

func TestWALoggerRedactsPhoneNumbers(t *testing.T) {
	var buf bytes.Buffer
	logger := newWALogger(slog.New(slog.NewTextHandler(&buf, nil)))
	logger.Warnf("sending to %s failed", "15551234567@s.whatsapp.net")
	out := buf.String()
	if strings.Contains(out, "15551234567") {
		t.Fatalf("log output leaked a phone number: %s", out)
	}
	if !strings.Contains(out, "<redacted>") {
		t.Fatalf("log output did not mark the redaction: %s", out)
	}
}
