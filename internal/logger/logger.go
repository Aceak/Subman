package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Logger is a file-based logger with daily rotation.
type Logger struct {
	f      *os.File
	mu     sync.Mutex
	path   string
	rotate string // date of current log file (YYYY-MM-DD)
}

// New creates a new logger. Rotates the log file if it's from a previous day.
func New(path string) (*Logger, error) {
	l := &Logger{path: path}

	// If file exists from a previous day, rotate it
	if info, err := os.Stat(path); err == nil {
		modTime := info.ModTime()
		today := time.Now().Format("2006-01-02")
		modDay := modTime.Format("2006-01-02")
		if modDay != today && info.Size() > 0 {
			rotated := rotatePath(path, modDay)
			os.Rename(path, rotated)
		}
	}

	if err := l.open(); err != nil {
		return nil, err
	}
	l.rotate = time.Now().Format("2006-01-02")

	return l, nil
}

func (l *Logger) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	l.f = f
	return nil
}

func (l *Logger) checkRotate() {
	today := time.Now().Format("2006-01-02")
	if l.rotate == today {
		return
	}

	// Close current, rename, open new
	l.f.Close()
	rotated := rotatePath(l.path, l.rotate)
	os.Rename(l.path, rotated)
	l.open()
	l.rotate = today
}

func rotatePath(base, date string) string {
	dir := filepath.Dir(base)
	name := filepath.Base(base)
	ext := filepath.Ext(name)
	prefix := name[:len(name)-len(ext)]
	return filepath.Join(dir, fmt.Sprintf("%s-%s%s", prefix, date, ext))
}

func (l *Logger) log(level, format string, args ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.checkRotate()

	msg := fmt.Sprintf(format, args...)
	line := fmt.Sprintf("%s [%s] %s\n", time.Now().Format(time.RFC3339), level, msg)
	l.f.WriteString(line)
	l.f.Sync()
}

// Info logs an info-level message.
func (l *Logger) Info(format string, args ...interface{}) {
	l.log("INFO", format, args...)
}

// Warn logs a warning-level message.
func (l *Logger) Warn(format string, args ...interface{}) {
	l.log("WARN", format, args...)
}

// Error logs an error-level message.
func (l *Logger) Error(format string, args ...interface{}) {
	l.log("ERROR", format, args...)
}

// Close closes the log file.
func (l *Logger) Close() error {
	return l.f.Close()
}
