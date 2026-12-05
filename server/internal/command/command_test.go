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
	op         int
	uuidByte   byte
	inv        map[int32]int32 // 物 → 個数(テスト用の入れ物)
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
func (f *fakePlayer) OpLevel() int             { return f.op }
func (f *fakePlayer) Give(item, maxStack, count int32) int32 {
	f.inv[item] += count
	return count
}
func (f *fakePlayer) Clear(item, limit int32, test bool) int32 {
	var n int32
	for id, c := range f.inv {
		if item != -1 && id != item {
			continue
		}
		n += c
	}
	if test {
		return n
	}
	if limit >= 0 && n > limit {
		n = limit
	}
	for id := range f.inv {
		if item != -1 && id != item {
			continue
		}
		f.inv[id] = 0
	}
	return n
}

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
	chats   []string
	replies map[string][]Msg
	engine  *fakeEngine
}

func newEnv() *fakeEnv {
	a := &fakePlayer{name: "Alice", x: 1.5, y: 2, z: 3.25, mode: 1, uuidByte: 1, op: 4, inv: map[int32]int32{}}
	b := &fakePlayer{name: "Bob", x: 10, y: 64, z: -3, mode: 0, uuidByte: 2, inv: map[int32]int32{}}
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
func (e *fakeEnv) Disguised(s string, chat int32, name Msg) {
	e.chats = append(e.chats, s)
}
func (e *fakeEnv) Reply(to Player, m Msg) {
	e.replies[to.Name()] = append(e.replies[to.Name()], m)
}
func (e *fakeEnv) Op(name string, on bool) bool {
	if q := e.Find(name); q != nil {
		p := q.(*fakePlayer)
		want := 0
		if on {
			want = 4
		}
		if (p.op != 0) == on {
			return false
		}
		p.op = want
		return true
	}
	return false
}
func (e *fakeEnv) Engine() Engine { return e.engine }
func (e *fakeEnv) World() World   { return nil }

// last は Alice に最後に送った文言。
func (e *fakeEnv) last() Msg {
	r := e.replies["Alice"]
	return r[len(r)-1]
}

func js(m Msg) string {
	b, _ := json.Marshal(m)
	return string(b)
}

// key は文言の最初の翻訳キーを返す(extra や with の中も見る。無ければ空)。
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

func TestSayAndMeAreDisguised(t *testing.T) {
	e := newEnv()
	Run(e, "say hello there")
	if len(e.chats) != 1 || e.chats[0] != "hello there" {
		t.Fatalf("say: %v", e.chats)
	}
	Run(e, "me waves")
	if len(e.chats) != 2 || e.chats[1] != "waves" {
		t.Fatalf("me: %v", e.chats)
	}
}

func TestSayWithoutMessageIsIncomplete(t *testing.T) {
	e := newEnv()
	Run(e, "say")
	r := e.replies["Alice"]
	if len(r) != 2 || key(r[0]) != "command.unknown.command" {
		t.Fatalf("say の空の入力: %v", r)
	}
	if !strings.Contains(js(r[1]), `"text":"say"`) || strings.Contains(js(r[1]), `"underlined"`) {
		t.Fatalf("途中の入力の行: %s", js(r[1]))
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

func TestPermissionDeniedLooksUnknown(t *testing.T) {
	e := newEnv()
	e.self.op = 0
	Run(e, "say hello there")
	Run(e, "tp 1 2 3")
	Run(e, "op Bob")
	r := e.replies["Alice"]
	if len(e.chats) != 0 || len(r) != 6 {
		t.Fatalf("権限がないのに動いた: chats=%v replies=%d", e.chats, len(r))
	}
	if !strings.Contains(js(r[1]), `"underlined":1`) {
		t.Fatalf("権限なしは未知と同じ表示になるはず: %s", js(r[1]))
	}
	if e.self.x != 1.5 {
		t.Fatalf("権限がないのに tp した")
	}
	Run(e, "list")
	if key(e.bcast[len(e.bcast)-1]) != "commands.list.players" {
		t.Fatalf("list は全員が使える: %v", e.bcast)
	}
}

func TestSeed(t *testing.T) {
	e := newEnv()
	Run(e, "seed")
	if key(e.last()) != "commands.seed.success" || !strings.Contains(js(e.last()), `"text":"42"`) {
		t.Fatalf("seed: %s", js(e.last()))
	}
}

func TestListJoinsNamesInOrder(t *testing.T) {
	e := newEnv()
	Run(e, "list")
	s := js(e.bcast[len(e.bcast)-1])
	if key(e.bcast[len(e.bcast)-1]) != "commands.list.players" || strings.Index(s, "Alice") > strings.Index(s, "Bob") {
		t.Fatalf("list: %s", s)
	}
}

func TestTpCoordsCenterIntegers(t *testing.T) {
	e := newEnv()
	Run(e, "tp 1 2 3")
	if e.self.x != 1.5 || e.self.y != 2 || e.self.z != 3.5 {
		t.Fatalf("tp 1 2 3 の位置: %v %v %v", e.self.x, e.self.y, e.self.z)
	}
	if key(e.last()) != "commands.teleport.success.location.single" || !strings.Contains(js(e.last()), "3.500000") {
		t.Fatalf("tp の文言: %s", js(e.last()))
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

func TestTpToPlayerAndNotFound(t *testing.T) {
	e := newEnv()
	Run(e, "tp Bob")
	if e.self.x != 10 || e.self.y != 64 || e.self.z != -3 {
		t.Fatalf("プレイヤーへの tp: %v %v %v", e.self.x, e.self.y, e.self.z)
	}
	if key(e.last()) != "commands.teleport.success.entity.single" {
		t.Fatalf("tp の文言: %s", js(e.last()))
	}
	Run(e, "tp nobody")
	if key(e.last()) != "argument.entity.notfound.entity" {
		t.Fatalf("見つからない: %s", js(e.last()))
	}
	Run(e, "tp")
	if !strings.Contains(js(e.last()), `"text":"tp"`) {
		t.Fatalf("途中の入力の文脈が「tp」でない: %s", js(e.last()))
	}
}

func TestGamemodeSelfAndOther(t *testing.T) {
	e := newEnv()
	Run(e, "gamemode survival")
	if e.self.mode != 0 || key(e.last()) != "commands.gamemode.success.self" {
		t.Fatalf("自分のモード: %d %s", e.self.mode, js(e.last()))
	}
	Run(e, "gamemode creative Bob")
	if e.players[1].mode != 1 || key(e.last()) != "commands.gamemode.success.other" {
		t.Fatalf("相手のモード: %d", e.players[1].mode)
	}
	if key(e.replies["Bob"][0]) != "commands.gamemode.success.self" {
		t.Fatalf("相手への文言: %s", js(e.replies["Bob"][0]))
	}
}

func TestGamemodeErrors(t *testing.T) {
	e := newEnv()
	Run(e, "gamemode foo")
	r := e.replies["Alice"]
	if key(r[0]) != "argument.gamemode.invalid" || !strings.Contains(js(r[1]), "memode foo") {
		t.Fatalf("不正なモード: %v", r)
	}
	Run(e, "gamemode survival nobody")
	if key(e.last()) != "argument.entity.notfound.player" {
		t.Fatalf("相手がいない: %s", js(e.last()))
	}
}

func TestOpAndDeop(t *testing.T) {
	e := newEnv()
	Run(e, "op Bob")
	if key(e.last()) != "commands.op.success" || e.players[1].op == 0 {
		t.Fatalf("op: %s", js(e.last()))
	}
	Run(e, "op Bob")
	if key(e.last()) != "commands.op.failed" {
		t.Fatalf("二度目の op: %s", js(e.last()))
	}
	Run(e, "deop Bob")
	if key(e.last()) != "commands.deop.success" || e.players[1].op != 0 {
		t.Fatalf("deop: %s", js(e.last()))
	}
	Run(e, "deop Bob")
	if key(e.last()) != "commands.deop.failed" {
		t.Fatalf("二度目の deop: %s", js(e.last()))
	}
}

func TestOpNeedsLevelThree(t *testing.T) {
	e := newEnv()
	e.self.op = 2
	Run(e, "op Bob")
	if e.players[1].op != 0 {
		t.Fatalf("レベル 2 で op できた")
	}
	Run(e, "give Alice stone")
	if key(e.last()) != "commands.give.success.single" {
		t.Fatalf("レベル 2 の give: %s", js(e.last()))
	}
}

func TestGiveDefaultAndCount(t *testing.T) {
	e := newEnv()
	Run(e, "give Alice stone")
	if e.self.inv[itemID(t, "stone")] != 1 || !strings.Contains(js(e.last()), `"text":"1"`) {
		t.Fatalf("個数を省くと 1: %s", js(e.last()))
	}
	Run(e, "give Bob diamond_sword 2")
	if e.players[1].inv[itemID(t, "diamond_sword")] != 2 {
		t.Fatalf("give 個数: %v", e.players[1].inv)
	}
}

func TestGiveErrors(t *testing.T) {
	e := newEnv()
	Run(e, "give nobody stone")
	if key(e.last()) != "argument.entity.notfound.player" {
		t.Fatalf("相手がいない: %s", js(e.last()))
	}
	Run(e, "give Alice nonexistent_item 1")
	r := e.replies["Alice"]
	if key(r[len(r)-2]) != "argument.item.id.invalid" || !strings.Contains(js(r[len(r)-2]), "minecraft:nonexistent_item") {
		t.Fatalf("不明なアイテム: %s", js(r[len(r)-2]))
	}
	Run(e, "give Alice stone 0")
	r = e.replies["Alice"]
	if key(r[len(r)-2]) != "argument.integer.low" {
		t.Fatalf("個数 0: %s", js(r[len(r)-2]))
	}
	Run(e, "give Alice stone 6401")
	if key(e.last()) != "commands.give.failed.toomanyitems" || !strings.Contains(js(e.last()), `"text":"6400"`) {
		t.Fatalf("上限 100 スタック(石は 6400): %s", js(e.last()))
	}
	Run(e, "give Alice water_bucket 101")
	if key(e.last()) != "commands.give.failed.toomanyitems" || !strings.Contains(js(e.last()), `"text":"100"`) {
		t.Fatalf("水バケツは 1 個スタックなので上限 100: %s", js(e.last()))
	}
	Run(e, "give Alice ender_pearl 1600")
	if key(e.last()) != "commands.give.success.single" {
		t.Fatalf("エンダーパールは 16 個スタックで上限 1600 まで: %s", js(e.last()))
	}
}

func TestItemKeyBlockOrItem(t *testing.T) {
	if !strings.Contains(js(itemComp(itemID(t, "stone"))), "block.minecraft.stone") {
		t.Fatalf("石はブロックの名前")
	}
	if !strings.Contains(js(itemComp(itemID(t, "diamond_sword"))), "item.minecraft.diamond_sword") {
		t.Fatalf("剣はアイテムの名前")
	}
}

func TestClear(t *testing.T) {
	e := newEnv()
	Run(e, "give Bob stone 5")
	Run(e, "clear Bob stone")
	if key(e.last()) != "commands.clear.success.single" || !strings.Contains(js(e.last()), `"text":"5"`) {
		t.Fatalf("clear: %s", js(e.last()))
	}
	Run(e, "clear Bob")
	if key(e.last()) != "clear.failed.single" {
		t.Fatalf("空のインベントリ: %s", js(e.last()))
	}
	Run(e, "give Alice stone 9")
	Run(e, "clear Alice stone 0")
	if key(e.last()) != "commands.clear.test.single" {
		t.Fatalf("上限 0 は数えるだけ: %s", js(e.last()))
	}
	if e.self.inv[itemID(t, "stone")] != 9 {
		t.Fatalf("数えるだけなのに減った")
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
	Run(e, "engine cpu")
	if key(e.last()) != "command.unknown.command" && !strings.Contains(js(e.last()), "command.context.here") {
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

// itemID は名前から番号を引く(テスト用)。
func itemID(t *testing.T, name string) int32 {
	id, _, ok := itemLookup(name)
	if !ok {
		t.Fatalf("アイテムがない: %s", name)
	}
	return id
}
