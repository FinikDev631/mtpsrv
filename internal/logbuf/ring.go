package logbuf

import (
	"bytes"
	"strings"
	"sync"
	"time"
)

// Entry is one captured server log line exposed to the web admin live log viewer.
type Entry struct {
	ID    int64  `json:"id"`
	Time  string `json:"time"`
	Level string `json:"level"`
	Text  string `json:"text"`
}

// Ring is a bounded, concurrency-safe circular buffer of log entries that
// implements zapcore.WriteSyncer / io.Writer.
type Ring struct {
	mu      sync.RWMutex
	cap     int
	entries []Entry
	nextID  int64
	onError func(line string)
}

// SetOnError registers a callback invoked asynchronously on ERROR/FATAL lines.
func (r *Ring) SetOnError(fn func(line string)) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.onError = fn
	r.mu.Unlock()
}

// Default is the process-wide ring buffer teed from mtpsrv's zap logger.
var Default = New(1200)

// New returns a Ring retaining up to capacity log lines.
func New(capacity int) *Ring {
	if capacity <= 0 {
		capacity = 1000
	}
	return &Ring{
		cap:     capacity,
		entries: make([]Entry, 0, capacity),
	}
}

// Write implements io.Writer, splitting multi-line chunks into individual entries.
func (r *Ring) Write(p []byte) (int, error) {
	if r == nil || len(p) == 0 {
		return len(p), nil
	}
	now := time.Now().Format("15:04:05")
	lines := bytes.Split(bytes.TrimRight(p, "\r\n"), []byte("\n"))
	r.mu.Lock()
	for _, raw := range lines {
		line := strings.TrimSpace(strings.TrimRight(string(raw), "\r"))
		if line == "" {
			continue
		}
		r.nextID++
		entry := Entry{
			ID:    r.nextID,
			Time:  extractLogTime(line, now),
			Level: detectLevel(line),
			Text:  line,
		}
		if len(r.entries) < r.cap {
			r.entries = append(r.entries, entry)
		} else {
			copy(r.entries, r.entries[1:])
			r.entries[len(r.entries)-1] = entry
		}
		if entry.Level == "ERROR" && r.onError != nil {
			cb := r.onError
			text := entry.Text
			go cb(text)
		}
	}
	r.mu.Unlock()
	return len(p), nil
}

// Sync implements zapcore.WriteSyncer.
func (r *Ring) Sync() error { return nil }

// Entries returns entries with ID > since, capped at limit (latest lines).
func (r *Ring) Entries(since int64, limit int) ([]Entry, int64) {
	if r == nil {
		return nil, 0
	}
	if limit <= 0 || limit > r.cap {
		limit = 400
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	lastID := r.nextID
	if len(r.entries) == 0 {
		return []Entry{}, lastID
	}
	out := make([]Entry, 0, min(len(r.entries), limit))
	for _, e := range r.entries {
		if e.ID > since {
			out = append(out, e)
		}
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, lastID
}

func extractLogTime(line, fallback string) string {
	// Zap development format starts with "2026-12-30T17:42:01.123+0300\t..."
	if len(line) >= 19 && line[4] == '-' && line[7] == '-' && (line[10] == 'T' || line[10] == ' ') {
		return line[11:19]
	}
	return fallback
}

func detectLevel(line string) string {
	// Parse the zap console level column (second tab-delimited field) first so
	// JSON payloads containing `"error": "..."` inside INFO logs are never
	// misclassified as ERROR.
	parts := strings.SplitN(line, "\t", 3)
	if len(parts) >= 2 {
		switch strings.ToUpper(strings.TrimSpace(parts[1])) {
		case "ERROR", "FATAL", "DPANIC", "PANIC":
			return "ERROR"
		case "WARN", "WARNING":
			return "WARN"
		case "DEBUG":
			return "DEBUG"
		case "INFO":
			return "INFO"
		}
	}
	upper := strings.ToUpper(line)
	switch {
	case strings.Contains(upper, "\tERROR\t") || strings.Contains(upper, "\tFATAL\t") || strings.Contains(upper, "\tDPANIC\t"):
		return "ERROR"
	case strings.Contains(upper, "\tWARN\t"):
		return "WARN"
	case strings.Contains(upper, "\tDEBUG\t"):
		return "DEBUG"
	default:
		return "INFO"
	}
}
