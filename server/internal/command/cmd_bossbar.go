package command

import (
	"crypto/rand"
	"reflect"
	"strings"
	"sync"
)

// /bossbar(BossBarCommands・CustomBossEvent・ServerBossEvent を javap で確認して移植)。
// 状態は BossBars が持つ。サーバーは World が BossBarHost を実装して OnEvent でパケットを送る。
// 未対応: 保存(custom_boss_events)、サーバー再起動をまたぐ状態。

var bossColors = []string{"pink", "blue", "red", "green", "yellow", "purple", "white"}
var bossStyles = []string{"progress", "notched_6", "notched_10", "notched_12", "notched_20"}

// BossBar は CustomBossEvent。
type BossBar struct {
	ID      string
	UUID    [16]byte
	Name    Msg
	Color   string
	Style   string
	Value   int
	Max     int
	Visible bool
	Players map[[16]byte]bool
	// flags(ボスバーの追加フラグ。コマンドでは変えられないが、パケットに載る)
	DarkenScreen, PlayMusic, CreateFog bool
}

// Progress は ServerBossEvent.progress(Mth.clamp(value / max, 0, 1) を float で)。
func (b *BossBar) Progress() float32 {
	p := float32(b.Value) / float32(b.Max)
	if p != p || p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// BossBars はボスバーの一覧(CustomBossEvents)。
type BossBars struct {
	mu   sync.Mutex
	Bars map[string]*BossBar
	// OnEvent は op(add / remove / progress / name / style / flags)と、そのパケットを受けるプレイヤーの UUID。
	OnEvent func(b *BossBar, op string, to [][16]byte)
}

func NewBossBars() *BossBars { return &BossBars{Bars: map[string]*BossBar{}} }

// BossBarHost はボスバーの一覧を持つ World。
type BossBarHost interface{ BossBars() *BossBars }

var fallbackBossBars = NewBossBars()

func bossBars(c *Ctx) *BossBars {
	if h, ok := c.Src.Env.World().(BossBarHost); ok {
		return h.BossBars()
	}
	return fallbackBossBars
}

func (bb *BossBars) emit(b *BossBar, op string) {
	if bb.OnEvent == nil || !b.Visible {
		return
	}
	bb.OnEvent(b, op, b.playerList())
}

func (b *BossBar) playerList() [][16]byte {
	var out [][16]byte
	for u := range b.Players {
		out = append(out, u)
	}
	return out
}

func idHash(id string) int32 {
	ns, p := "minecraft", id
	if i := strings.IndexByte(id, ':'); i >= 0 {
		ns, p = id[:i], id[i+1:]
	}
	return 31*javaStringHash(ns) + javaStringHash(p)
}

// ordered は HashMap<Identifier, _>.values() の順。
func (bb *BossBars) ordered() []*BossBar {
	keys := make([]string, 0, len(bb.Bars))
	for k := range bb.Bars {
		keys = append(keys, k)
	}
	var out []*BossBar
	for _, k := range javaHashOrderFn(keys, idHash) {
		out = append(out, bb.Bars[k])
	}
	return out
}

func (b *BossBar) displayName() Msg {
	color := b.Color
	return Msg{"translate": "chat.square_brackets", "with": []any{b.Name}, "color": color,
		"hover_event": Msg{"action": "show_text", "value": text(b.ID)}, "insertion": b.ID}
}

// onlinePlayers は UUID 集合のうち接続中のプレイヤー(CustomBossEvent.getPlayers)。
func (b *BossBar) onlinePlayers(c *Ctx) []Player {
	var out []Player
	for u := range b.Players {
		if e := c.Src.Env.EntityByUUID(u); e != nil {
			if p := e.AsPlayer(); p != nil {
				out = append(out, p)
			}
		}
	}
	return out
}

func formatList(items []Msg) Msg {
	if len(items) == 0 {
		return Msg{"text": ""}
	}
	if len(items) == 1 {
		return items[0]
	}
	var parts []any
	for i, m := range items {
		if i > 0 {
			parts = append(parts, Msg{"text": ", ", "color": "gray"})
		}
		parts = append(parts, m)
	}
	return Msg{"text": "", "extra": parts}
}

func getBossBar(c *Ctx) (*BossBars, *BossBar, error) {
	bb := bossBars(c)
	id := c.Str("id")
	b := bb.Bars[id]
	if b == nil {
		return nil, nil, fail("commands.bossbar.unknown", id)
	}
	return bb, b, nil
}

func (bb *BossBars) setValue(b *BossBar, v int) {
	b.Value = v
	bb.emit(b, "progress")
}

func (bb *BossBars) setMax(b *BossBar, v int) {
	b.Max = v
	bb.emit(b, "progress")
}

func init() {
	register("bossbar add <id> <name>", func(c *Ctx) (int, error) {
		bb := bossBars(c)
		id := c.Str("id")
		if bb.Bars[id] != nil {
			return 0, fail("commands.bossbar.create.failed", id)
		}
		b := &BossBar{ID: id, Name: c.Arg("name").(Msg), Color: "white", Style: "progress", Max: 100, Visible: true, Players: map[[16]byte]bool{}}
		// UUID は ID から決まる値ではないので乱数でよい(クライアントには見せない用途)
		b.UUID = newBossUUID()
		bb.Bars[id] = b
		c.Src.SendSuccess(translate("commands.bossbar.create.success", b.displayName()), true)
		return len(bb.Bars), nil
	})
	register("bossbar remove <id>", func(c *Ctx) (int, error) {
		bb, b, err := getBossBar(c)
		if err != nil {
			return 0, err
		}
		bb.emit(b, "remove")
		b.Players = map[[16]byte]bool{}
		delete(bb.Bars, b.ID)
		c.Src.SendSuccess(translate("commands.bossbar.remove.success", b.displayName()), true)
		return len(bb.Bars), nil
	})
	register("bossbar list", func(c *Ctx) (int, error) {
		bb := bossBars(c)
		if len(bb.Bars) == 0 {
			c.Src.SendSuccess(translate("commands.bossbar.list.bars.none"), false)
		} else {
			var items []Msg
			for _, b := range bb.ordered() {
				items = append(items, b.displayName())
			}
			c.Src.SendSuccess(translate("commands.bossbar.list.bars.some", len(bb.Bars), formatList(items)), false)
		}
		return len(bb.Bars), nil
	})

	// get
	register("bossbar get <id> value", func(c *Ctx) (int, error) {
		_, b, err := getBossBar(c)
		if err != nil {
			return 0, err
		}
		c.Src.SendSuccess(translate("commands.bossbar.get.value", b.displayName(), b.Value), true)
		return b.Value, nil
	})
	register("bossbar get <id> max", func(c *Ctx) (int, error) {
		_, b, err := getBossBar(c)
		if err != nil {
			return 0, err
		}
		c.Src.SendSuccess(translate("commands.bossbar.get.max", b.displayName(), b.Max), true)
		return b.Max, nil
	})
	register("bossbar get <id> visible", func(c *Ctx) (int, error) {
		_, b, err := getBossBar(c)
		if err != nil {
			return 0, err
		}
		if b.Visible {
			c.Src.SendSuccess(translate("commands.bossbar.get.visible.visible", b.displayName()), true)
			return 1, nil
		}
		c.Src.SendSuccess(translate("commands.bossbar.get.visible.hidden", b.displayName()), true)
		return 0, nil
	})
	register("bossbar get <id> players", func(c *Ctx) (int, error) {
		_, b, err := getBossBar(c)
		if err != nil {
			return 0, err
		}
		ps := b.onlinePlayers(c)
		if len(ps) == 0 {
			c.Src.SendSuccess(translate("commands.bossbar.get.players.none", b.displayName()), true)
		} else {
			var items []Msg
			for _, p := range ps {
				items = append(items, p.DisplayName())
			}
			c.Src.SendSuccess(translate("commands.bossbar.get.players.some", b.displayName(), len(ps), formatList(items)), true)
		}
		return len(ps), nil
	})

	// set
	register("bossbar set <id> name <name>", func(c *Ctx) (int, error) {
		bb, b, err := getBossBar(c)
		if err != nil {
			return 0, err
		}
		n := c.Arg("name").(Msg)
		if reflect.DeepEqual(b.Name, n) {
			return 0, fail("commands.bossbar.set.name.unchanged")
		}
		b.Name = n
		bb.emit(b, "name")
		c.Src.SendSuccess(translate("commands.bossbar.set.name.success", b.displayName()), true)
		return 0, nil
	})
	for _, col := range bossColors {
		col := col
		register("bossbar set <id> color "+col, func(c *Ctx) (int, error) {
			bb, b, err := getBossBar(c)
			if err != nil {
				return 0, err
			}
			if b.Color == col {
				return 0, fail("commands.bossbar.set.color.unchanged")
			}
			b.Color = col
			bb.emit(b, "style")
			c.Src.SendSuccess(translate("commands.bossbar.set.color.success", b.displayName()), true)
			return 0, nil
		})
	}
	for _, st := range bossStyles {
		st := st
		register("bossbar set <id> style "+st, func(c *Ctx) (int, error) {
			bb, b, err := getBossBar(c)
			if err != nil {
				return 0, err
			}
			if b.Style == st {
				return 0, fail("commands.bossbar.set.style.unchanged")
			}
			b.Style = st
			bb.emit(b, "style")
			c.Src.SendSuccess(translate("commands.bossbar.set.style.success", b.displayName()), true)
			return 0, nil
		})
	}
	register("bossbar set <id> value <value>", func(c *Ctx) (int, error) {
		bb, b, err := getBossBar(c)
		if err != nil {
			return 0, err
		}
		v := c.Int("value")
		if b.Value == v {
			return 0, fail("commands.bossbar.set.value.unchanged")
		}
		bb.setValue(b, v)
		c.Src.SendSuccess(translate("commands.bossbar.set.value.success", b.displayName(), v), true)
		return v, nil
	})
	register("bossbar set <id> max <max>", func(c *Ctx) (int, error) {
		bb, b, err := getBossBar(c)
		if err != nil {
			return 0, err
		}
		v := c.Int("max")
		if b.Max == v {
			return 0, fail("commands.bossbar.set.max.unchanged")
		}
		bb.setMax(b, v)
		c.Src.SendSuccess(translate("commands.bossbar.set.max.success", b.displayName(), v), true)
		return v, nil
	})
	register("bossbar set <id> visible <visible>", func(c *Ctx) (int, error) {
		bb, b, err := getBossBar(c)
		if err != nil {
			return 0, err
		}
		v := c.Bool("visible")
		if b.Visible == v {
			if v {
				return 0, fail("commands.bossbar.set.visibility.unchanged.visible")
			}
			return 0, fail("commands.bossbar.set.visibility.unchanged.hidden")
		}
		b.Visible = v
		if bb.OnEvent != nil {
			if v {
				bb.OnEvent(b, "add", b.playerList())
			} else {
				bb.OnEvent(b, "remove", b.playerList())
			}
		}
		if v {
			c.Src.SendSuccess(translate("commands.bossbar.set.visible.success.visible", b.displayName()), true)
		} else {
			c.Src.SendSuccess(translate("commands.bossbar.set.visible.success.hidden", b.displayName()), true)
		}
		return 0, nil
	})
	setPlayers := func(c *Ctx) (int, error) {
		bb, b, err := getBossBar(c)
		if err != nil {
			return 0, err
		}
		var targets []Player
		if c.Has("targets") {
			targets, err = c.OptPlayers("targets")
			if err != nil {
				return 0, err
			}
		}
		want := map[[16]byte]bool{}
		for _, p := range targets {
			want[p.UUID()] = true
		}
		var toRemove, toAdd [][16]byte
		for u := range b.Players {
			if !want[u] {
				toRemove = append(toRemove, u)
			}
		}
		for u := range want {
			if !b.Players[u] {
				toAdd = append(toAdd, u)
			}
		}
		if len(toRemove) == 0 && len(toAdd) == 0 {
			return 0, fail("commands.bossbar.set.players.unchanged")
		}
		if bb.OnEvent != nil && b.Visible {
			if len(toRemove) > 0 {
				bb.OnEvent(b, "remove", toRemove)
			}
			if len(toAdd) > 0 {
				bb.OnEvent(b, "add", toAdd)
			}
		}
		b.Players = want
		ps := b.onlinePlayers(c)
		if len(ps) == 0 {
			c.Src.SendSuccess(translate("commands.bossbar.set.players.success.none", b.displayName()), true)
		} else {
			var items []Msg
			for _, p := range ps {
				items = append(items, p.DisplayName())
			}
			c.Src.SendSuccess(translate("commands.bossbar.set.players.success.some", b.displayName(), len(ps), formatList(items)), true)
		}
		return len(ps), nil
	}
	register("bossbar set <id> players", setPlayers)
	register("bossbar set <id> players <targets>", setPlayers)

	// execute store (result|success) bossbar <id> (value|max)
	storeBar := func(isValue bool) Modifier {
		return func(c *Ctx) ([]*Source, error) {
			bb, b, err := getBossBar(c)
			if err != nil {
				return nil, err
			}
			result := c.Literal(2) == "result"
			return c.Src.with(func(n *Source) {
				old := n.Callback
				n.Callback = func(ok bool, res int) {
					v := res
					if !result {
						v = 0
						if ok {
							v = 1
						}
					}
					if isValue {
						bb.setValue(b, v)
					} else {
						bb.setMax(b, v)
					}
					if old != nil {
						old(ok, res)
					}
				}
			}), nil
		}
	}
	registerMod("execute store success bossbar <id> value", storeBar(true))
	registerMod("execute store success bossbar <id> max", storeBar(false))
}

func newBossUUID() [16]byte {
	var u [16]byte
	_, _ = rand.Read(u[:])
	u[6] = u[6]&0x0f | 0x40
	u[8] = u[8]&0x3f | 0x80
	return u
}
