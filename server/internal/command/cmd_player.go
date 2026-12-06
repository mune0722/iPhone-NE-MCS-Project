package command

import (
	"math"
	"strconv"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

// Living は体力・状態効果をもつ実体(プレイヤーや、これから入るモブ)。
type Living interface {
	Entity
	// AddEffect は MobEffectInstance を加える(効いたら true)。duration -1 は無限。
	AddEffect(id string, duration, amplifier int32, ambient, visible bool) bool
	RemoveEffect(id string) bool
	ClearEffects() bool
	Hurt(damageType string, amount float32) bool
}

// Experienced は経験値をもつ実体(プレイヤー)。
type Experienced interface {
	XPLevel() int32
	XPPoints() int32 // いまのレベルの中の経験値
	GiveXPPoints(n int32)
	GiveXPLevels(n int32)
	// SetXPPoints は points をそのレベルの上限以下なら入れて true。
	SetXPPoints(n int32) bool
	SetXPLevels(n int32)
}

// 取り出しの補助
func asLiving(e Entity) Living {
	l, _ := e.(Living)
	return l
}

func ptr[T any](v T) *T { return &v }

func init() {
	// --- gamemode ---
	register("gamemode <gamemode>", func(c *Ctx) (int, error) {
		p, err := c.SelfPlayer()
		if err != nil {
			return 0, err
		}
		return setGameModes(c, []Player{p}, c.gamemode("gamemode")), nil
	})
	register("gamemode <gamemode> <target>", func(c *Ctx) (int, error) {
		ps, err := c.Players("target")
		if err != nil {
			return 0, err
		}
		return setGameModes(c, ps, c.gamemode("gamemode")), nil
	})

	// --- give ---
	register("give <targets> <item>", func(c *Ctx) (int, error) { return give(c, 1) })
	register("give <targets> <item> <count>", func(c *Ctx) (int, error) { return give(c, c.Int("count")) })

	// --- clear ---
	register("clear", func(c *Ctx) (int, error) {
		p, err := c.SelfPlayer()
		if err != nil {
			return 0, err
		}
		return clearItems(c, []Player{p}, nil, -1)
	})
	register("clear <targets>", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		return clearItems(c, ps, nil, -1)
	})
	register("clear <targets> <item>", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		return clearItems(c, ps, c.Arg("item").(*ItemArg), -1)
	})
	register("clear <targets> <item> <maxCount>", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		return clearItems(c, ps, c.Arg("item").(*ItemArg), c.Int("maxCount"))
	})

	// --- kill ---
	register("kill", func(c *Ctx) (int, error) {
		e, err := c.SelfEntity()
		if err != nil {
			return 0, err
		}
		return kill(c, []Entity{e}), nil
	})
	register("kill <targets>", func(c *Ctx) (int, error) {
		es, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		return kill(c, es), nil
	})

	// --- effect ---
	register("effect clear", func(c *Ctx) (int, error) {
		e, err := c.SelfEntity()
		if err != nil {
			return 0, err
		}
		return effectClear(c, []Entity{e}, "")
	})
	register("effect clear <targets>", func(c *Ctx) (int, error) {
		es, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		return effectClear(c, es, "")
	})
	register("effect clear <targets> <effect>", func(c *Ctx) (int, error) {
		es, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		id, err := c.resourceID("effect", "minecraft:mob_effect")
		if err != nil {
			return 0, err
		}
		return effectClear(c, es, id)
	})
	give1 := func(c *Ctx, secs int, infinite bool, amp int, hide bool, hasSecs bool) (int, error) {
		es, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		id, err := c.resourceID("effect", "minecraft:mob_effect")
		if err != nil {
			return 0, err
		}
		return effectGive(c, es, id, secs, infinite, hasSecs, amp, !hide)
	}
	register("effect give <targets> <effect>", func(c *Ctx) (int, error) { return give1(c, 0, false, 0, false, false) })
	register("effect give <targets> <effect> <seconds>", func(c *Ctx) (int, error) {
		return give1(c, c.Int("seconds"), false, 0, false, true)
	})
	register("effect give <targets> <effect> <seconds> <amplifier>", func(c *Ctx) (int, error) {
		return give1(c, c.Int("seconds"), false, c.Int("amplifier"), false, true)
	})
	register("effect give <targets> <effect> <seconds> <amplifier> <hideParticles>", func(c *Ctx) (int, error) {
		return give1(c, c.Int("seconds"), false, c.Int("amplifier"), c.Bool("hideParticles"), true)
	})
	register("effect give <targets> <effect> infinite", func(c *Ctx) (int, error) { return give1(c, 0, true, 0, false, true) })
	register("effect give <targets> <effect> infinite <amplifier>", func(c *Ctx) (int, error) {
		return give1(c, 0, true, c.Int("amplifier"), false, true)
	})
	register("effect give <targets> <effect> infinite <amplifier> <hideParticles>", func(c *Ctx) (int, error) {
		return give1(c, 0, true, c.Int("amplifier"), c.Bool("hideParticles"), true)
	})

	// --- experience ---
	for _, kind := range []string{"points", "levels"} {
		k := kind
		register("experience add <target> <amount>", func(c *Ctx) (int, error) { return xpAdd(c, "points") })
		register("experience add <target> <amount> "+k, func(c *Ctx) (int, error) { return xpAdd(c, k) })
		register("experience set <target> <amount>", func(c *Ctx) (int, error) { return xpSet(c, "points") })
		register("experience set <target> <amount> "+k, func(c *Ctx) (int, error) { return xpSet(c, k) })
		register("experience query <target> "+k, func(c *Ctx) (int, error) { return xpQuery(c, k) })
	}
}

// resourceID は resource 引数の ID を取り出し、登録簿になければ「Can't find element」。
func (c *Ctx) resourceID(name, reg string) (string, error) {
	r := c.args[name].(*ResourceArg)
	if !registryHas(reg, r.ID) {
		return "", fail("argument.resource.not_found", r.ID, reg)
	}
	return r.ID, nil
}

func setGameModes(c *Ctx, ps []Player, mode int) int {
	n := 0
	for _, p := range ps {
		if p.GameMode() == mode {
			continue
		}
		p.SetGameMode(mode)
		gm := translate("gameMode." + modeNames[mode])
		if Entity(p) == c.Src.Entity {
			c.Src.SendSuccess(translate("commands.gamemode.success.self", gm), true)
		} else {
			if c.Src.Env.Rules().Bool("minecraft:send_command_feedback") {
				c.Src.Env.Tell(p, translate("gameMode.changed", gm))
			}
			c.Src.SendSuccess(translate("commands.gamemode.success.other", p.DisplayName(), gm), true)
		}
		n++
	}
	return n
}

func give(c *Ctx, count int) (int, error) {
	ps, err := c.Players("targets")
	if err != nil {
		return 0, err
	}
	it := c.Arg("item").(*ItemArg)
	ms := maxStack(it.ID)
	limit := int(ms) * 100
	if count > limit {
		return 0, fail("commands.give.failed.toomanyitems", int32(limit), itemComp(it.ID))
	}
	for _, p := range ps {
		p.Give(it.ID, ms, int32(count))
	}
	if len(ps) == 1 {
		c.Src.SendSuccess(translate("commands.give.success.single", int32(count), itemComp(it.ID), ps[0].DisplayName()), true)
	} else {
		c.Src.SendSuccess(translate("commands.give.success.multiple", int32(count), itemComp(it.ID), int32(len(ps))), true)
	}
	return len(ps), nil
}

func (it *ItemArg) matches(id int32) bool {
	switch {
	case it == nil || it.Any:
		return true
	case it.Tag != "":
		return item.InTag(it.Tag, id)
	}
	return it.ID == id
}

func clearItems(c *Ctx, ps []Player, it *ItemArg, maxCount int) (int, error) {
	total := int32(0)
	for _, p := range ps {
		total += p.Clear(it.matches, int32(maxCount), maxCount == 0)
	}
	if total == 0 {
		if len(ps) == 1 {
			return 0, fail("clear.failed.single", ps[0].DisplayName())
		}
		return 0, fail("clear.failed.multiple", int32(len(ps)))
	}
	if maxCount == 0 {
		if len(ps) == 1 {
			c.Src.SendSuccess(translate("commands.clear.test.single", total, ps[0].DisplayName()), true)
		} else {
			c.Src.SendSuccess(translate("commands.clear.test.multiple", total, int32(len(ps))), true)
		}
	} else {
		if len(ps) == 1 {
			c.Src.SendSuccess(translate("commands.clear.success.single", total, ps[0].DisplayName()), true)
		} else {
			c.Src.SendSuccess(translate("commands.clear.success.multiple", total, int32(len(ps))), true)
		}
	}
	return int(total), nil
}

func kill(c *Ctx, es []Entity) int {
	for _, e := range es {
		e.Kill()
	}
	if len(es) == 1 {
		c.Src.SendSuccess(translate("commands.kill.success.single", es[0].DisplayName()), true)
	} else {
		c.Src.SendSuccess(translate("commands.kill.success.multiple", int32(len(es))), true)
	}
	return len(es)
}

// --- effect ---

func effectName(id string) Msg { return translate("effect." + strings.Replace(id, ":", ".", 1)) }

func instantEffect(id string) bool {
	switch id {
	case "minecraft:instant_health", "minecraft:instant_damage", "minecraft:saturation":
		return true
	}
	return false
}

func effectGive(c *Ctx, es []Entity, id string, secs int, infinite, hasSecs bool, amp int, particles bool) (int, error) {
	var duration int32
	switch {
	case infinite:
		duration = -1
	case hasSecs:
		if instantEffect(id) {
			duration = int32(secs)
		} else {
			d := int64(secs) * 20
			if d > math.MaxInt32 {
				d = math.MaxInt32
			}
			duration = int32(d)
		}
	case instantEffect(id):
		duration = 1
	default:
		duration = 600
	}
	n := 0
	var first Entity
	for _, e := range es {
		l := asLiving(e)
		if l == nil {
			continue
		}
		if l.AddEffect(id, duration, int32(amp), false, particles) {
			n++
			if first == nil {
				first = e
			}
		}
	}
	if n == 0 {
		return 0, fail("commands.effect.give.failed")
	}
	if len(es) == 1 {
		c.Src.SendSuccess(translate("commands.effect.give.success.single", effectName(id), es[0].DisplayName(), duration/20), true)
	} else {
		c.Src.SendSuccess(translate("commands.effect.give.success.multiple", effectName(id), int32(len(es))), true)
	}
	return n, nil
}

func effectClear(c *Ctx, es []Entity, id string) (int, error) {
	n := 0
	for _, e := range es {
		l := asLiving(e)
		if l == nil {
			continue
		}
		if id == "" {
			if l.ClearEffects() {
				n++
			}
		} else if l.RemoveEffect(id) {
			n++
		}
	}
	if id == "" {
		if n == 0 {
			return 0, fail("commands.effect.clear.everything.failed")
		}
		if len(es) == 1 {
			c.Src.SendSuccess(translate("commands.effect.clear.everything.success.single", es[0].DisplayName()), true)
		} else {
			c.Src.SendSuccess(translate("commands.effect.clear.everything.success.multiple", int32(len(es))), true)
		}
		return n, nil
	}
	if n == 0 {
		return 0, fail("commands.effect.clear.specific.failed")
	}
	if len(es) == 1 {
		c.Src.SendSuccess(translate("commands.effect.clear.specific.success.single", effectName(id), es[0].DisplayName()), true)
	} else {
		c.Src.SendSuccess(translate("commands.effect.clear.specific.success.multiple", effectName(id), int32(len(es))), true)
	}
	return n, nil
}

// --- experience ---

func xpTargets(c *Ctx) ([]Player, error) { return c.Players("target") }

func xpAdd(c *Ctx, kind string) (int, error) {
	ps, err := xpTargets(c)
	if err != nil {
		return 0, err
	}
	amount := c.Int32("amount")
	for _, p := range ps {
		x, _ := p.(Experienced)
		if x == nil {
			continue
		}
		if kind == "points" {
			x.GiveXPPoints(amount)
		} else {
			x.GiveXPLevels(amount)
		}
	}
	key := "commands.experience.add." + kind + ".success."
	if len(ps) == 1 {
		c.Src.SendSuccess(translate(key+"single", amount, ps[0].DisplayName()), true)
	} else {
		c.Src.SendSuccess(translate(key+"multiple", amount, int32(len(ps))), true)
	}
	return len(ps), nil
}

func xpSet(c *Ctx, kind string) (int, error) {
	ps, err := xpTargets(c)
	if err != nil {
		return 0, err
	}
	amount := c.Int32("amount")
	n := 0
	for _, p := range ps {
		x, _ := p.(Experienced)
		if x == nil {
			continue
		}
		if kind == "points" {
			if x.SetXPPoints(amount) {
				n++
			}
		} else {
			x.SetXPLevels(amount)
			n++
		}
	}
	if n == 0 {
		return 0, fail("commands.experience.set.points.invalid")
	}
	key := "commands.experience.set." + kind + ".success."
	if len(ps) == 1 {
		c.Src.SendSuccess(translate(key+"single", amount, ps[0].DisplayName()), true)
	} else {
		c.Src.SendSuccess(translate(key+"multiple", amount, int32(len(ps))), true)
	}
	return len(ps), nil
}

func xpQuery(c *Ctx, kind string) (int, error) {
	p, err := c.Player("target")
	if err != nil {
		return 0, err
	}
	x, _ := p.(Experienced)
	if x == nil {
		return 0, nil
	}
	var v int32
	if kind == "points" {
		v = x.XPPoints()
	} else {
		v = x.XPLevel()
	}
	c.Src.SendSuccess(translate("commands.experience.query."+kind, p.DisplayName(), v), false)
	return int(v), nil
}

var _ = strconv.Itoa
