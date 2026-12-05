package command

import (
	"encoding/json"
	"strings"
	"testing"
)

type fakePlayer struct {
	name       string
	x, y, z    float64
	mode       int
	uuidByte   byte
	teleported bool
}

func (f *fakePlayer) Name() string   { return f.name }
func (f *fakePlayer) UUID() [16]byte { var u [16]byte; u[0] = f.uuidByte; return u }
func (f *fakePlayer) Pos() (float64, float64, float64) {
	return f.x, f.y, f.z
}
func (f *fakePlayer) Teleport(x, y, z float64) { f.x, f.y, f.z = x, y, z; f.teleported = true }
func (f *fakePlayer) GameMode() int            { return f.mode }
func (f *fakePlayer) SetGameMode(m int)        { f.mode = m }

type fakeEngine struct {
	cpu, compare bool
}

func (e *fakeEngine) Name() string {
	if e.cpu {
		return "CPU"
	}
	return "NPU"
}
func (e *fakeEngine) UseCPU(cpu bool) { e.cpu = cpu }
func (e *fakeEngine) Compare(on bool) { e.compare = on }
func (e *fakeEngine) Stats() string   { return "stats" }

// fakeEnv は送られた文言を記録する。
type fakeEnv struct {
	self    *fakePlayer
	players []*fakePlayer
	bcast   []Msg
	replies map[string][]Msg
	engine  *fakeEngine
}

func newEnv() *fakeEnv {
	a := &fakePlayer{name: "Alice", x: 1.5, y: 2, z: 3.25, mode: 1, uuidByte: 1}
	b := &fakePlayer{name: "Bob", x: 10, y: 64, z: -3, mode: 0, uuidByte: 2}
	return &fakeEnv{self: a, players: []*fakePlayer{a, b}, replies: map[string][]Msg{}, engine: &fakeEngine{}}
}

func (e *fakeEnv) Self() Player { return e.self }
func (e *fakeEnv) Players() []Player {
	var out []Player
	for _, p := range e.players {
		out = append(out, p)
	}
	return out
}
func (e *fakeEnv) Find(name string) Player {
	for _, p := range e.players {
		if p.name == name {
			return p
		}
	}
	return nil
}
func (e *fakeEnv) Seed() int64     { return 42 }
func (e *fakeEnv) Broadcast(m Msg) { e.bcast = append(e.bcast, m) }
func (e *fakeEnv) Reply(to Player, m Msg) {
	e.replies[to.Name()] = append(e.replies[to.Name()], m)
}
func (e *fakeEnv) Engine() Engine { return e.engine }

func js(m Msg) string {
	b, _ := json.Marshal(m)
	return string(b)
}

// key は文言の最初の翻訳キーを返す(extra の中も見る。無ければ空)。
func key(m Msg) string {
	if k, ok := m["translate"].(string); ok {
		return k
	}
	for _, e := range []string{"extra", "with"} {
		list, _ := m[e].([]any)
		for _, x := range list {
			if sub, ok := x.(Msg); ok {
				if k := key(sub); k != "" {
					return k
				}
			}
		}
	}
	return ""
}

// plainText は文言を平文にする(翻訳キーは [key] と書く)。
func plainText(m Msg) string {
	var b strings.Builder
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			b.WriteString(x)
		case []any:
			for _, e := range x {
				walk(e)
			}
		case Msg:
			if t, ok := x["translate"].(string); ok {
				b.WriteString("[" + t + "]")
			}
			if t, ok := x["text"].(string); ok {
				b.WriteString(t)
			}
			for _, k := range []string{"with", "extra"} {
				if v, ok := x[k]; ok {
					walk(v)
				}
			}
		}
	}
	walk(m)
	return b.String()
}

func TestSayAndMe(t *testing.T) {
	e := newEnv()
	Run(e, "say hello there")
	if len(e.bcast) != 1 || key(e.bcast[0]) != "chat.type.announcement" {
		t.Fatalf("say の文言が違う: %s", js(e.bcast[0]))
	}
	if got := js(e.bcast[0]); !strings.Contains(got, "hello there") || !strings.Contains(got, `"insertion":"Alice"`) {
		t.Fatalf("say の中身: %s", got)
	}
	Run(e, "me waves")
	if key(e.bcast[1]) != "chat.type.emote" {
		t.Fatalf("me の文言が違う: %s", js(e.bcast[1]))
	}
}

func TestSayWithoutMessageIsIncomplete(t *testing.T) {
	e := newEnv()
	Run(e, "say")
	r := e.replies["Alice"]
	if len(r) != 2 || key(r[0]) != "command.unknown.command" {
		t.Fatalf("say の空の入力: %v", r)
	}
	if !strings.Contains(js(r[1]), "command.context.here") || !strings.Contains(js(r[1]), `"text":"say"`) {
		t.Fatalf("途中の入力の行: %s", js(r[1]))
	}
	if strings.Contains(js(r[1]), `"underlined"`) {
		t.Fatalf("途中の入力に下線が付いている: %s", js(r[1]))
	}
}

func TestUnknownCommandUnderlines(t *testing.T) {
	e := newEnv()
	Run(e, "foo")
	r := e.replies["Alice"]
	if len(r) != 2 || key(r[0]) != "command.unknown.command" {
		t.Fatalf("未知のコマンド: %v", r)
	}
	if !strings.Contains(js(r[1]), `"underlined":1`) || !strings.Contains(js(r[1]), `"command":"/foo"`) {
		t.Fatalf("未知のコマンドの下線: %s", js(r[1]))
	}
}

func TestSeed(t *testing.T) {
	e := newEnv()
	Run(e, "seed")
	r := e.replies["Alice"]
	if len(r) != 1 || key(r[0]) != "commands.seed.success" {
		t.Fatalf("seed: %v", r)
	}
	if !strings.Contains(js(r[0]), `"text":"42"`) {
		t.Fatalf("seed の値が入っていない: %s", js(r[0]))
	}
}

func TestListJoinsNamesInOrder(t *testing.T) {
	e := newEnv()
	Run(e, "list")
	m := e.bcast[len(e.bcast)-1]
	if key(m) != "commands.list.players" {
		t.Fatalf("list: %s", js(m))
	}
	s := js(m)
	if strings.Index(s, "Alice") > strings.Index(s, "Bob") {
		t.Fatalf("参加順になっていない: %s", s)
	}
}

func TestTpCoordsCenterIntegers(t *testing.T) {
	e := newEnv()
	Run(e, "tp 1 2 3")
	if e.self.x != 1.5 || e.self.y != 2 || e.self.z != 3.5 {
		t.Fatalf("tp 1 2 3 の位置: %v %v %v", e.self.x, e.self.y, e.self.z)
	}
	r := e.replies["Alice"]
	if key(r[len(r)-1]) != "commands.teleport.success.location.single" || !strings.Contains(js(r[len(r)-1]), "3.500000") {
		t.Fatalf("tp の文言: %s", js(r[len(r)-1]))
	}
}

func TestTpRelative(t *testing.T) {
	e := newEnv()
	e.self.x, e.self.y, e.self.z = 1.5, 2, 3.25
	Run(e, "tp ~1 ~ ~-1")
	if e.self.x != 2.5 || e.self.y != 2 || e.self.z != 2.25 {
		t.Fatalf("相対: %v %v %v", e.self.x, e.self.y, e.self.z)
	}
}

func TestTpToPlayer(t *testing.T) {
	e := newEnv()
	Run(e, "tp Bob")
	if e.self.x != 10 || e.self.y != 64 || e.self.z != -3 {
		t.Fatalf("プレイヤーへの tp: %v %v %v", e.self.x, e.self.y, e.self.z)
	}
	r := e.replies["Alice"]
	if key(r[len(r)-1]) != "commands.teleport.success.entity.single" {
		t.Fatalf("tp の文言: %s", js(r[len(r)-1]))
	}
}

func TestTpNotFound(t *testing.T) {
	e := newEnv()
	Run(e, "tp nobody")
	if key(e.replies["Alice"][0]) != "argument.entity.notfound.entity" {
		t.Fatalf("見つからない: %v", e.replies["Alice"])
	}
	Run(e, "tp")
	r := e.replies["Alice"]
	if !strings.Contains(js(r[len(r)-1]), `"text":"tp"`) {
		t.Fatalf("途中の入力の文脈が「tp」でない: %s", js(r[len(r)-1]))
	}
}

func TestGamemodeSelfAndOther(t *testing.T) {
	e := newEnv()
	Run(e, "gamemode survival")
	if e.self.mode != 0 {
		t.Fatalf("自分のモード: %d", e.self.mode)
	}
	if key(e.replies["Alice"][0]) != "commands.gamemode.success.self" {
		t.Fatalf("自分の文言: %s", js(e.replies["Alice"][0]))
	}
	Run(e, "gamemode creative Bob")
	if e.players[1].mode != 1 {
		t.Fatalf("相手のモード: %d", e.players[1].mode)
	}
	if key(e.replies["Alice"][1]) != "commands.gamemode.success.other" {
		t.Fatalf("相手の文言(送った人): %s", js(e.replies["Alice"][1]))
	}
	if key(e.replies["Bob"][0]) != "commands.gamemode.success.self" {
		t.Fatalf("相手の文言(相手): %s", js(e.replies["Bob"][0]))
	}
}

func TestGamemodeErrors(t *testing.T) {
	e := newEnv()
	Run(e, "gamemode foo")
	r := e.replies["Alice"]
	if key(r[0]) != "argument.gamemode.invalid" || !strings.Contains(js(r[1]), `"...`) {
		t.Fatalf("不正なモード: %v", r)
	}
	if !strings.Contains(js(r[1]), "memode foo") {
		t.Fatalf("文脈の行: %s", js(r[1]))
	}
	Run(e, "gamemode survival nobody")
	if key(e.replies["Alice"][len(r)]) != "argument.entity.notfound.player" {
		t.Fatalf("相手がいない: %v", e.replies["Alice"])
	}
	Run(e, "gamemode")
	if key(e.replies["Alice"][len(e.replies["Alice"])-2]) != "command.unknown.command" {
		t.Fatalf("引数なし: %v", e.replies["Alice"])
	}
}

func TestNeSubcommands(t *testing.T) {
	e := newEnv()
	Run(e, "ne engine cpu")
	if !e.engine.cpu || e.bcast[len(e.bcast)-1]["text"] != "計算エンジン: CPU" {
		t.Fatalf("エンジン: %v", e.bcast)
	}
	Run(e, "ne compare on")
	if !e.engine.compare {
		t.Fatalf("比較がオンにならない")
	}
	Run(e, "ne stats")
	if e.replies["Alice"][len(e.replies["Alice"])-1]["text"] != "stats" {
		t.Fatalf("stats: %v", e.replies["Alice"])
	}
	Run(e, "engine cpu")
	if key(e.replies["Alice"][len(e.replies["Alice"])-2]) != "command.unknown.command" {
		t.Fatalf("旧 /engine は未知になる")
	}
}

func TestEncodeNetworkNBT(t *testing.T) {
	// 名前のないルートの compound: 0A, 08 "text" = "a", 00
	got := Encode(Msg{"text": "a"})
	want := []byte{0x0a, 0x08, 0x00, 0x04, 't', 'e', 'x', 't', 0x00, 0x01, 'a', 0x00}
	if string(got) != string(want) {
		t.Fatalf("NBT: % x", got)
	}
}
