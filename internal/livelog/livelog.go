// Package livelog collects the log (stderr) of a running job so that its progress can be shown
// before the job ends. The agent posts it to /agent/v1/progress, the SSH runner stores it directly.
package livelog

import "sync"

// keep bounds the buffer; Tail returns at most this much.
const keep = 128 << 10

// Buf is a thread-safe buffer that keeps the end of what was written.
type Buf struct {
	mu    sync.Mutex
	b     []byte
	total int64
}

// Write implements io.Writer.
func (l *Buf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.b = append(l.b, p...)
	if len(l.b) > 2*keep {
		l.b = append([]byte(nil), l.b[len(l.b)-keep:]...)
	}
	l.total += int64(len(p))
	return len(p), nil
}

// Tail returns the last max bytes (cut at a line start when possible) and how many bytes were
// written in total (to see whether anything changed).
func (l *Buf) Tail(max int) (string, int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.b
	if len(b) > max {
		b = b[len(b)-max:]
		for i, c := range b {
			if c == '\n' && i < len(b)-1 {
				b = b[i+1:]
				break
			}
		}
	}
	return string(b), l.total
}
