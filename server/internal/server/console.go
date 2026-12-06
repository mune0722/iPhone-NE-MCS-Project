package server

import (
	"fmt"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lang"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
)

// サーバーのコンソール(バニラの専用サーバーの標準入力と同じく、権限レベル 4 で実行する)。

// plain はメッセージを 1 行の文字列にする(翻訳キーはそのまま、引数をかっこ内に)。
func plain(m any) string {
	switch v := m.(type) {
	case string:
		return v
	case int, int32, int64:
		return fmt.Sprint(v)
	case float32: // Java の String.valueOf(float)(0 は "0.0")
		return command.JavaFloat(v)
	case float64:
		return command.JavaDouble(v)
	case map[string]any:
		var b strings.Builder
		if t, ok := v["text"].(string); ok {
			b.WriteString(t)
		}
		if k, ok := v["translate"].(string); ok {
			var parts []string
			if args, ok := v["with"].([]any); ok {
				parts = make([]string, len(args))
				for i, a := range args {
					parts[i] = plain(a)
				}
			}
			fb, _ := v["fallback"].(string)
			b.WriteString(lang.Format(k, fb, parts)) // バニラのコンソールと同じく en_us の文言で
		}
		if ex, ok := v["extra"].([]any); ok {
			for _, e := range ex {
				b.WriteString(plain(e))
			}
		}
		return b.String()
	case []any:
		var b strings.Builder
		for _, e := range v {
			b.WriteString(plain(e))
		}
		return b.String()
	}
	return fmt.Sprint(m)
}

// Console はコンソールからコマンドを実行する(先頭の / はあってもなくてもよい)。tick ループの中で実行される。
func (s *Server) Console(cmd string) {
	cmd = strings.TrimPrefix(strings.TrimSpace(cmd), "/")
	if cmd == "" {
		return
	}
	s.enqueue(func() {
		s.Logs.Info("> %s", cmd)
		command.Run(cmdEnv{s}, nil, cmd)
	})
}
