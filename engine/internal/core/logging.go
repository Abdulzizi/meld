package core

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"go.mau.fi/whatsmeow/util/log"
)

const (
	logFileName    = "meld.log"
	logMaxBytes    = 5 << 20
	logBackupCount = 2
)

type rotatingWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	backups  int
	file     *os.File
	size     int64
}

func newRotatingWriter(path string, maxBytes int64, backups int) (*rotatingWriter, error) {
	if maxBytes <= 0 {
		maxBytes = logMaxBytes
	}
	if backups < 0 {
		backups = 0
	}
	w := &rotatingWriter{path: path, maxBytes: maxBytes, backups: backups}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *rotatingWriter) open() error {
	if err := os.MkdirAll(filepath.Dir(w.path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return err
	}
	w.file = file
	w.size = info.Size()
	return nil
}

func (w *rotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return 0, os.ErrClosed
	}
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingWriter) rotate() error {
	if err := w.file.Close(); err != nil {
		return err
	}
	w.file = nil
	if w.backups > 0 {
		oldest := fmt.Sprintf("%s.%d", w.path, w.backups)
		if err := os.Remove(oldest); err != nil && !os.IsNotExist(err) {
			return err
		}
		for i := w.backups - 1; i >= 1; i-- {
			src := fmt.Sprintf("%s.%d", w.path, i)
			dst := fmt.Sprintf("%s.%d", w.path, i+1)
			if err := os.Rename(src, dst); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		if err := os.Rename(w.path, w.path+".1"); err != nil && !os.IsNotExist(err) {
			return err
		}
	} else if err := os.Remove(w.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return w.open()
}

func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

type loggingSetup struct {
	writer *rotatingWriter
}

func (l *loggingSetup) Close() error {
	if l == nil || l.writer == nil {
		return nil
	}
	return l.writer.Close()
}

var (
	waLibLogger = waLog.Noop
	tgLibLogger = slog.New(slog.NewTextHandler(io.Discard, nil))
)

func setupLogging(dataDir string) (*loggingSetup, error) {
	writer, err := newRotatingWriter(filepath.Join(dataDir, "logs", logFileName), logMaxBytes, logBackupCount)
	if err != nil {
		return nil, err
	}
	verbose := strings.EqualFold(strings.TrimSpace(os.Getenv("MELD_LOG_LEVEL")), "debug")
	appLevel := slog.LevelInfo
	libLevel := slog.LevelWarn
	if verbose {
		appLevel = slog.LevelDebug
		libLevel = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(io.MultiWriter(writer, os.Stderr), &slog.HandlerOptions{Level: appLevel})))
	libLogger := slog.New(slog.NewTextHandler(writer, &slog.HandlerOptions{Level: libLevel}))
	waLibLogger = newWALogger(libLogger)
	tgLibLogger = libLogger
	return &loggingSetup{writer: writer}, nil
}

var phoneDigits = regexp.MustCompile(`[0-9]{6,}`)

type waLogger struct {
	base *slog.Logger
}

func newWALogger(base *slog.Logger) waLog.Logger {
	return &waLogger{base: base}
}

func (l *waLogger) write(level slog.Level, format string, args ...any) {
	message := format
	if len(args) > 0 {
		message = fmt.Sprintf(format, args...)
	}
	l.base.Log(context.Background(), level, phoneDigits.ReplaceAllString(message, "<redacted>"))
}

func (l *waLogger) Warnf(msg string, args ...any)  { l.write(slog.LevelWarn, msg, args...) }
func (l *waLogger) Errorf(msg string, args ...any) { l.write(slog.LevelError, msg, args...) }
func (l *waLogger) Infof(msg string, args ...any)  { l.write(slog.LevelInfo, msg, args...) }
func (l *waLogger) Debugf(msg string, args ...any) { l.write(slog.LevelDebug, msg, args...) }

func (l *waLogger) Sub(module string) waLog.Logger {
	return &waLogger{base: l.base.With("module", module)}
}
