package command

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lang"
)

// 本物のバニラサーバー(tools/command-oracle で RCON から取った返答)と、同じ順に実行した文言を比べる。
func TestOracle(t *testing.T) {
	b, err := os.ReadFile("testdata/command_oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Cmd, Out string }
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	env := newTestEnv()
	bad := 0
	for _, c := range cases {
		env.out = nil
		if unimplementedCmd(c.Cmd) {
			continue
		}
		src := NewSource(env, nil, "Rcon")
		RunAt(env, src, strings.TrimPrefix(c.Cmd, "/"))
		got := rconOutput(env.out)
		if got != c.Out {
			bad++
			t.Errorf("/%s\n  vanilla: %q\n  ours:    %q", c.Cmd, c.Out, got)
		}
	}
	t.Logf("%d / %d 件が不一致", bad, len(cases))
}

// 木に載っているコマンドを実行する側が出す翻訳キーが、en_us にあること。
func TestTranslationKeysExist(t *testing.T) {
	files, _ := os.ReadDir(".")
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		src, _ := os.ReadFile(f.Name())
		for _, key := range findKeys(string(src)) {
			if !lang.Has(key) {
				t.Errorf("%s: 翻訳キーが en_us にない: %s", f.Name(), key)
			}
		}
	}
}

// findKeys は translate("…") / fail("…") / SyntaxError{Key: "…"} の最初の引数の文字列リテラルを集める。
func findKeys(src string) []string {
	var keys []string
	for _, p := range []string{`translate("`, `fail("`, `Key: "`} {
		rest := src
		for {
			i := strings.Index(rest, p)
			if i < 0 {
				break
			}
			rest = rest[i+len(p):]
			j := strings.IndexByte(rest, '"')
			if j < 0 {
				break
			}
			k := rest[:j]
			if strings.Contains(k, ".") && !strings.HasSuffix(k, ".") && !strings.ContainsAny(k, " %") {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// 登録した実行関数の Path が、すべて木のどこかの節に当たること(つづりの間違いで黙って動かないのを防ぐ)。
func TestHandlersMatchTree(t *testing.T) {
	keys := map[string]bool{}
	var walk func(n *Node)
	walk = func(n *Node) {
		keys[n.Key] = true
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(fullTree.Root)
	for k := range handlers {
		if !keys[k] {
			t.Errorf("木にない実行関数: %q", k)
		}
	}
	for k := range modifiers {
		if !keys[k] {
			t.Errorf("木にない修飾関数: %q", k)
		}
	}
}

// まだ実行を作っていないコマンド(解析は木どおり)。作ったら外す。
var unimplementedHeads = []string{"function", "help ", "locate biome", "random", "playsound", "worldborder", "forceload", "reload",
	"summon", "damage", "enchant", "attribute", "clone", "spreadplayers", "stopsound", "particle"}

func unimplementedCmd(c string) bool {
	for _, h := range unimplementedHeads {
		if strings.HasPrefix(c, h) {
			// 引数が足りなくて解析で止まるものは、いまでも比べられる
			if _, err := parse(NewSource(newTestEnv(), nil, "Rcon"), c); err != nil {
				return false
			}
			return true
		}
	}
	return false
}
