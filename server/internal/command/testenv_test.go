package command

import (
	"fmt"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/gamerule"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lang"
)

// テスト用の環境(プレイヤー・エンティティなし。RCON で動いている専用サーバーと同じ立場)。

type testEnv struct {
	rules *gamerule.Rules
	sb    *Scoreboard
	world *testWorld
	admin *testAdmin
	out   []Msg
}

func newTestEnv() *testEnv {
	return &testEnv{rules: gamerule.New(), sb: NewScoreboard(), world: newTestWorld(), admin: &testAdmin{wl: &testWhitelist{}, saving: true}}
}

func (e *testEnv) Players() []Player            { return nil }
func (e *testEnv) Entities() []Entity           { return nil }
func (e *testEnv) PlayerByName(string) Player   { return nil }
func (e *testEnv) EntityByUUID([16]byte) Entity { return nil }
func (e *testEnv) Seed() int64                  { return 1 }
func (e *testEnv) MaxPlayers() int              { return 20 }
func (e *testEnv) Rules() *gamerule.Rules       { return e.rules }
func (e *testEnv) Scoreboard() *Scoreboard      { return e.sb }
func (e *testEnv) Broadcast(m Msg)              { e.out = append(e.out, m) }
func (e *testEnv) Tell(to Entity, m Msg)        { e.out = append(e.out, m) }
func (e *testEnv) Disguised(text Msg, chat int32, name Msg) {
}
func (e *testEnv) DisguisedTo(to Entity, text Msg, chat int32, name Msg, target Msg) {}
func (e *testEnv) ResolveProfile(name string) Profile                                { return Profile{Name: name} }
func (e *testEnv) Op(string, bool) bool                                              { return false }
func (e *testEnv) Engine() Engine                                                    { return nil }
func (e *testEnv) Admin() Admin                                                      { return e.admin }
func (e *testEnv) World() World                                                      { return e.world }
func (e *testEnv) TestPredicate(string, Entity) bool                                 { return false }
func (e *testEnv) Unimplemented(string)                                              {}

type testWorld struct {
	ticks      int64
	paused     bool
	rate       float32
	difficulty int
	gm         int
	spawn      [3]int
}

func newTestWorld() *testWorld { return &testWorld{rate: 1, difficulty: 1} }

func (w *testWorld) GameTime() int64 { return w.ticks }
func (w *testWorld) Clock(id string) (int64, bool, float32, bool) {
	return w.ticks, w.paused, w.rate, id == "minecraft:overworld" || id == "minecraft:the_end"
}
func (w *testWorld) SetClockTicks(id string, t int64)              { w.ticks = t }
func (w *testWorld) SetClockPaused(id string, p bool)              { w.paused = p }
func (w *testWorld) SetClockRate(id string, r float32)             { w.rate = r }
func (w *testWorld) SetWeather(clearTime, rainTime int, r, t bool) {}
func (w *testWorld) SampleWeather(string) int                      { return 6000 }
func (w *testWorld) Difficulty() int                               { return w.difficulty }
func (w *testWorld) SetDifficulty(d int)                           { w.difficulty = d }
func (w *testWorld) DefaultGameMode() int                          { return w.gm }
func (w *testWorld) SetDefaultGameMode(m int)                      { w.gm = m }
func (w *testWorld) WorldSpawn() (x, y, z int, yaw, pitch float32) { return 0, 64, 0, 0, 0 }
func (w *testWorld) SetWorldSpawn(x, y, z int, yaw, pitch float32) {}
func (w *testWorld) Loaded(x, z int) bool                          { return false }
func (w *testWorld) InWorld(x, y, z int) bool                      { return y >= -64 && y < 320 }
func (w *testWorld) InSpawnableBounds(x, y, z int) bool            { return w.InWorld(x, y, z) }
func (w *testWorld) BlockState(x, y, z int) (int32, bool)          { return 0, false }
func (w *testWorld) SetBlockState(x, y, z int, state int32) bool   { return false }
func (w *testWorld) BreakBlock(x, y, z int, drop bool) bool        { return false }

type testAdmin struct {
	ips    []string
	wl     *testWhitelist
	saving bool
}

func (a *testAdmin) BanPlayer(Profile, string, string) bool { return true }
func (a *testAdmin) PardonPlayer(string) bool               { return false }
func (a *testAdmin) BanIP(ip, source, reason string) bool {
	for _, x := range a.ips {
		if x == ip {
			return false
		}
	}
	a.ips = append(a.ips, ip)
	return true
}
func (a *testAdmin) PardonIP(ip string) bool {
	for i, x := range a.ips {
		if x == ip {
			a.ips = append(a.ips[:i], a.ips[i+1:]...)
			return true
		}
	}
	return false
}
func (a *testAdmin) IsIPBanned(ip string) bool {
	for _, x := range a.ips {
		if x == ip {
			return true
		}
	}
	return false
}
func (a *testAdmin) IsPlayerBanned(string) bool { return false }
func (a *testAdmin) BanList(ips, players bool) []BanInfo {
	var out []BanInfo
	if ips {
		for _, x := range a.ips {
			out = append(out, BanInfo{Name: Msg{"text": x}, Source: "Rcon", Reason: Msg{"text": "test"}})
		}
	}
	return out
}
func (a *testAdmin) Whitelist() Whitelist { return a.wl }
func (a *testAdmin) SaveAll(bool) bool    { return true }
func (a *testAdmin) SetSaving(on bool) bool {
	if a.saving == on {
		return false
	}
	a.saving = on
	return true
}
func (a *testAdmin) Stop() {}

type testWhitelist struct{ on bool }

func (w *testWhitelist) Enabled() bool       { return w.on }
func (w *testWhitelist) SetEnabled(on bool)  { w.on = on }
func (w *testWhitelist) Add(Profile) bool    { return true }
func (w *testWhitelist) Remove(Profile) bool { return false }
func (w *testWhitelist) Names() []string     { return nil }
func (w *testWhitelist) Reload()             {}

// langPlain は翻訳キーを en_us の文言にして平文にする(サーバーのコンソールと同じ)。
func langPlain(m any) string {
	switch v := m.(type) {
	case string:
		return v
	case float32:
		return javaFloat(v)
	case float64:
		return javaDouble(v)
	case int8, int16, int32, int64:
		return fmt.Sprint(v)
	case Msg:
		var b strings.Builder
		if t, ok := v["text"].(string); ok {
			b.WriteString(t)
		}
		if k, ok := v["translate"].(string); ok {
			var parts []string
			if args, ok := v["with"].([]any); ok {
				for _, a := range args {
					parts = append(parts, langPlain(a))
				}
			}
			fb, _ := v["fallback"].(string)
			b.WriteString(lang.Format(k, fb, parts))
		}
		if ex, ok := v["extra"].([]any); ok {
			for _, e := range ex {
				b.WriteString(langPlain(e))
			}
		}
		return b.String()
	case []any:
		var b strings.Builder
		for _, e := range v {
			b.WriteString(langPlain(e))
		}
		return b.String()
	}
	return fmt.Sprint(m)
}

// rconOutput は RCON の返答の形(メッセージは改行でつなぎ、「ここ」の行は直後につなぐ)。
func rconOutput(out []Msg) string {
	var b strings.Builder
	for _, m := range out {
		b.WriteString(langPlain(m))
	}
	return b.String()
}

// testBorder は Border の最小の実装(テスト用。動く境界は即時に目標へ)。
type testBorder struct {
	cx, cz, size, dmg, buf float64
	wt, wb                 int
}

func (b *testBorder) Size() float64                   { return b.size }
func (b *testBorder) LerpTime() int64                 { return 0 }
func (b *testBorder) Center() (x, z float64)          { return b.cx, b.cz }
func (b *testBorder) Damage() float64                 { return b.dmg }
func (b *testBorder) Buffer() float64                 { return b.buf }
func (b *testBorder) WarningTime() int                { return b.wt }
func (b *testBorder) WarningBlocks() int              { return b.wb }
func (b *testBorder) SetCenter(x, z float64)          { b.cx, b.cz = x, z }
func (b *testBorder) SetSize(s float64)               { b.size = s }
func (b *testBorder) LerpSize(_, to float64, _ int64) { b.size = to }
func (b *testBorder) SetDamage(v float64)             { b.dmg = v }
func (b *testBorder) SetBuffer(v float64)             { b.buf = v }
func (b *testBorder) SetWarningTime(t int)            { b.wt = t }
func (b *testBorder) SetWarningBlocks(n int)          { b.wb = n }

var tb = &testBorder{size: 5.9999968e7, dmg: 0.2, buf: 5, wt: 300, wb: 5}

func (w *testWorld) Border() Border { return tb }

func (w *testWorld) ForceChunk(string, int, int, bool) bool { return false }
func (w *testWorld) ForcedChunks(string) []int64            { return nil }
