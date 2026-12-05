package server

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

type LogEntry struct {
	Seq   int64  `json:"seq"`
	Time  int64  `json:"t"` // UNIX ミリ秒
	Level string `json:"lv"`
	Msg   string `json:"msg"`
}

// LogBuf は最近のログを持っておくリングバッファ。
type LogBuf struct {
	mu   sync.Mutex
	seq  int64
	buf  []LogEntry
	max  int
	Echo func(LogEntry)
}

func NewLogBuf(max int) *LogBuf { return &LogBuf{max: max} }

func (l *LogBuf) Add(level, format string, a ...any) {
	l.mu.Lock()
	l.seq++
	e := LogEntry{Seq: l.seq, Time: time.Now().UnixMilli(), Level: level, Msg: fmt.Sprintf(format, a...)}
	l.buf = append(l.buf, e)
	if len(l.buf) > l.max {
		l.buf = l.buf[len(l.buf)-l.max:]
	}
	echo := l.Echo
	l.mu.Unlock()
	if echo != nil {
		echo(e)
	}
}

func (l *LogBuf) Info(f string, a ...any) { l.Add("INFO", f, a...) }
func (l *LogBuf) Warn(f string, a ...any) { l.Add("WARN", f, a...) }
func (l *LogBuf) Err(f string, a ...any)  { l.Add("ERROR", f, a...) }

// Since は seq より新しいログを JSON 配列で返す。
func (l *LogBuf) Since(seq int64) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []LogEntry
	for _, e := range l.buf {
		if e.Seq > seq {
			out = append(out, e)
		}
	}
	if out == nil {
		return "[]"
	}
	b, _ := json.Marshal(out)
	return string(b)
}
