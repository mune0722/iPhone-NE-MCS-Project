package server

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
)

// testdata/command_oracle.txt は tools/command-oracle/record.py で、新しいワールド(シード 12345)の
// バニラ 26.3 サーバーに RCON で順に送ったときの返事。RCON は複数行をつなげて返すので、こちらも行をつなげて比べる。
func TestCommandOracle(t *testing.T) {
	f, err := os.Open("testdata/command_oracle.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	// 記録したバニラは JST(Asia/Tokyo)の JVM。/version の build_time がタイムゾーンで変わるので合わせる。
	if loc, err := time.LoadLocation("Asia/Tokyo"); err == nil {
		old := time.Local
		time.Local = loc
		defer func() { time.Local = old }()
	}
	s := New(Config{Port: 0, Seed: 12345, WorldDir: t.TempDir()}, nil, 32)
	var out []string
	s.Logs.Echo = func(e LogEntry) {
		if !strings.HasPrefix(e.Msg, "> ") {
			out = append(out, e.Msg)
		}
	}
	sc := bufio.NewScanner(f)
	bad := 0
	for sc.Scan() {
		var rec struct{ Cmd, Out string }
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatal(err)
		}
		out = nil
		command.Run(cmdEnv{s}, nil, rec.Cmd)
		if strings.HasPrefix(rec.Cmd, "forceload add") {
			// バニラは次の tick までに読み込む。こちらは裏の生成を待つ。
			for s.level.Pending() > 0 {
				time.Sleep(10 * time.Millisecond)
			}
			s.loadFreshMobs() // 生成時スポーンの動物も入れる(バニラは tick で入る)
		}
		got := strings.Join(out, "")
		if rec.Cmd == "say hello world" || rec.Cmd == "me waves" || strings.Contains(rec.Cmd, "run say ") {
			continue // RCON にはチャットが返らない(放送のみ)
		}
		if got != rec.Out {
			bad++
			t.Errorf("%-40q\n  バニラ: %q\n  ここ:   %q", rec.Cmd, rec.Out, got)
		}
	}
	t.Logf("不一致 %d 件", bad)
}
