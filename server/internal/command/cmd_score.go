package command

import (
	"math"
	"sort"
	"strings"
)

// /scoreboard と /team と /tag と /trigger。

// readOnlyCriteria は値をコマンドで書けない基準(ObjectiveCriteria.isReadOnly)。
func readOnlyCriteria(c string) bool {
	switch c {
	case "health", "food", "air", "armor", "xp", "level":
		return true
	}
	return false
}

func objFmt(o *Objective) Msg {
	name := o.DisplayName
	if name == nil {
		name = text(o.Name)
	}
	return Msg{"text": "[", "extra": []any{name, text("]")}, "hover_event": Msg{"action": "show_text", "value": text(o.Name)}}
}

func (c *Ctx) objective(name string) (*Objective, error) {
	s := c.Str(name)
	o := c.Src.Env.Scoreboard().Objectives[s]
	if o == nil {
		return nil, fail("arguments.objective.notFound", s)
	}
	return o, nil
}

func (c *Ctx) writableObjective(name string) (*Objective, error) {
	o, err := c.objective(name)
	if err != nil {
		return nil, err
	}
	if readOnlyCriteria(o.Criteria) {
		return nil, fail("arguments.objective.readonly", o.Name)
	}
	return o, nil
}

// holders は score_holder 引数から保持者の名前を集める(getNames)。
func (c *Ctx) holders(name string, wildcardTracked bool) ([]string, error) {
	a := c.args[name].(*ScoreHolderArg)
	switch {
	case a.Sel != nil:
		es, err := a.Sel.Find(c.Src)
		if err != nil {
			return nil, err
		}
		if len(es) == 0 {
			return nil, fail("argument.scoreHolder.empty")
		}
		var out []string
		for _, e := range es {
			out = append(out, scoreHolderName(e))
		}
		return out, nil
	case a.Wildcard && !wildcardTracked:
		return nil, fail("argument.scoreHolder.empty")
	case a.Wildcard:
		hs := c.Src.Env.Scoreboard().Holders()
		if len(hs) == 0 {
			return nil, fail("argument.scoreHolder.empty")
		}
		return hs, nil
	}
	return []string{a.Name}, nil
}

func holderMsg(h string) Msg { return text(h) }

func joinMsgs(items []Msg) Msg {
	var parts []any
	for i, m := range items {
		if i > 0 {
			parts = append(parts, text(", "))
		}
		parts = append(parts, m)
	}
	return Msg{"text": "", "extra": parts}
}

// tracker は CommandResponseTracker(結果を数えて、1 件なら個別の文言、それ以外は件数の文言を出す)。
// 数えるのは値が 0 でないもの(NON_ZERO)。値は合計して返す。
type tracker struct {
	total, nz int
	onlyNZ    any
}

func (t *tracker) track(el any, v int) {
	t.total += v
	if v != 0 {
		t.nz++
		if t.nz == 1 {
			t.onlyNZ = el
		} else {
			t.onlyNZ = nil
		}
	}
}

func (t *tracker) trackBool(el any, b bool) {
	if b {
		t.track(el, 1)
	} else {
		t.track(el, 0)
	}
}

// feedback は sendFeedback。zero が nil でなく、数えたものが 0 件ならそのエラー。
func (t *tracker) feedback(c *Ctx, single func(el any, v int) Msg, multiple func(n, v int) Msg, zero *SyntaxError) (int, error) {
	if zero != nil && t.nz == 0 {
		return 0, zero
	}
	if t.onlyNZ != nil {
		c.Src.SendSuccess(single(t.onlyNZ, t.total), true)
	} else {
		c.Src.SendSuccess(multiple(t.nz, t.total), true)
	}
	return t.total, nil
}

func init() {
	// --- objectives ---
	register("scoreboard objectives list", func(c *Ctx) (int, error) {
		os := c.Src.Env.Scoreboard().ObjectiveList()
		if len(os) == 0 {
			c.Src.SendSuccess(translate("commands.scoreboard.objectives.list.empty"), false)
			return 0, nil
		}
		var ms []Msg
		for _, o := range os {
			ms = append(ms, objFmt(o))
		}
		c.Src.SendSuccess(translate("commands.scoreboard.objectives.list.success", len(os), joinMsgs(ms)), false)
		return len(os), nil
	})
	addObj := func(c *Ctx) (int, error) {
		sb := c.Src.Env.Scoreboard()
		n := c.Str("objective")
		if sb.Objectives[n] != nil {
			return 0, fail("commands.scoreboard.objectives.add.duplicate")
		}
		o := &Objective{Name: n, Criteria: c.Arg("criteria").(string), RenderType: "integer", AutoUpdate: false}
		if c.Has("displayName") {
			o.DisplayName = c.Arg("displayName").(Msg)
		}
		if o.Criteria == "health" {
			o.RenderType = "hearts"
		}
		sb.AddObjective(o)
		c.Src.SendSuccess(translate("commands.scoreboard.objectives.add.success", objFmt(o)), true)
		return 1, nil
	}
	register("scoreboard objectives add <objective> <criteria>", addObj)
	register("scoreboard objectives add <objective> <criteria> <displayName>", addObj)
	register("scoreboard objectives remove <objective>", func(c *Ctx) (int, error) {
		o, err := c.objective("objective")
		if err != nil {
			return 0, err
		}
		c.Src.Env.Scoreboard().RemoveObjective(o.Name)
		c.Src.SendSuccess(translate("commands.scoreboard.objectives.remove.success", objFmt(o)), true)
		return len(c.Src.Env.Scoreboard().Objectives), nil
	})
	register("scoreboard objectives setdisplay <slot>", func(c *Ctx) (int, error) {
		sb := c.Src.Env.Scoreboard()
		slot := c.Str("slot")
		if _, ok := sb.Slots[slot]; !ok {
			return 0, fail("commands.scoreboard.objectives.display.alreadyEmpty")
		}
		delete(sb.Slots, slot)
		sb.Dirty = true
		c.Src.SendSuccess(translate("commands.scoreboard.objectives.display.cleared", slot), true)
		return 0, nil
	})
	register("scoreboard objectives setdisplay <slot> <objective>", func(c *Ctx) (int, error) {
		sb := c.Src.Env.Scoreboard()
		slot := c.Str("slot")
		o, err := c.objective("objective")
		if err != nil {
			return 0, err
		}
		if sb.Slots[slot] == o.Name {
			return 0, fail("commands.scoreboard.objectives.display.alreadySet")
		}
		sb.Slots[slot] = o.Name
		sb.Dirty = true
		c.Src.SendSuccess(translate("commands.scoreboard.objectives.display.set", slot, o.DisplayOrName()), true)
		return 0, nil
	})
	register("scoreboard objectives modify <objective> displayname <displayName>", func(c *Ctx) (int, error) {
		o, err := c.objective("objective")
		if err != nil {
			return 0, err
		}
		o.DisplayName = c.Arg("displayName").(Msg)
		c.Src.Env.Scoreboard().Dirty = true
		c.Src.SendSuccess(translate("commands.scoreboard.objectives.modify.displayname", o.Name, objFmt(o)), true)
		return 0, nil
	})
	for _, rt := range []string{"integer", "hearts"} {
		rt := rt
		register("scoreboard objectives modify <objective> rendertype "+rt, func(c *Ctx) (int, error) {
			o, err := c.objective("objective")
			if err != nil {
				return 0, err
			}
			o.RenderType = rt
			c.Src.Env.Scoreboard().Dirty = true
			c.Src.SendSuccess(translate("commands.scoreboard.objectives.modify.rendertype", objFmt(o)), true)
			return 0, nil
		})
	}
	register("scoreboard objectives modify <objective> displayautoupdate <value>", func(c *Ctx) (int, error) {
		o, err := c.objective("objective")
		if err != nil {
			return 0, err
		}
		o.AutoUpdate = c.Bool("value")
		c.Src.Env.Scoreboard().Dirty = true
		k := "disable"
		if o.AutoUpdate {
			k = "enable"
		}
		c.Src.SendSuccess(translate("commands.scoreboard.objectives.modify.displayAutoUpdate."+k, o.Name), true)
		return 0, nil
	})
	register("scoreboard objectives modify <objective> numberformat", func(c *Ctx) (int, error) {
		o, err := c.objective("objective")
		if err != nil {
			return 0, err
		}
		o.NumberFmt = nil
		c.Src.Env.Scoreboard().Dirty = true
		c.Src.SendSuccess(translate("commands.scoreboard.objectives.modify.objectiveFormat.clear", o.Name), true)
		return 0, nil
	})
	setFmt := func(kind string) Handler {
		return func(c *Ctx) (int, error) {
			o, err := c.objective("objective")
			if err != nil {
				return 0, err
			}
			f := Msg{"type": "minecraft:" + kind}
			switch kind {
			case "fixed":
				f["value"] = c.Arg("contents")
			case "styled":
				f["style"] = c.Arg("style")
			}
			o.NumberFmt = f
			c.Src.Env.Scoreboard().Dirty = true
			c.Src.SendSuccess(translate("commands.scoreboard.objectives.modify.objectiveFormat.set", o.Name), true)
			return 0, nil
		}
	}
	register("scoreboard objectives modify <objective> numberformat blank", setFmt("blank"))
	register("scoreboard objectives modify <objective> numberformat fixed <contents>", setFmt("fixed"))
	register("scoreboard objectives modify <objective> numberformat styled <style>", setFmt("styled"))

	// --- players ---
	register("scoreboard players list", func(c *Ctx) (int, error) {
		hs := c.Src.Env.Scoreboard().Holders()
		if len(hs) == 0 {
			c.Src.SendSuccess(translate("commands.scoreboard.players.list.empty"), false)
			return 0, nil
		}
		var ms []Msg
		for _, h := range hs {
			ms = append(ms, holderMsg(h))
		}
		c.Src.SendSuccess(translate("commands.scoreboard.players.list.success", len(hs), joinMsgs(ms)), false)
		return len(hs), nil
	})
	register("scoreboard players list <target>", func(c *Ctx) (int, error) {
		hs, err := c.holders("target", true)
		if err != nil {
			return 0, err
		}
		if len(hs) != 1 {
			return 0, fail("argument.entity.toomany")
		}
		sb := c.Src.Env.Scoreboard()
		h := hs[0]
		m := sb.Scores[h]
		if len(m) == 0 {
			c.Src.SendSuccess(translate("commands.scoreboard.players.list.entity.empty", holderMsg(h)), false)
			return 0, nil
		}
		c.Src.SendSuccess(translate("commands.scoreboard.players.list.entity.success", holderMsg(h), len(m)), false)
		var names []string
		for n := range m {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			o := sb.Objectives[n]
			if o == nil {
				continue
			}
			c.Src.SendSuccess(translate("commands.scoreboard.players.list.entity.entry", objFmt(o), m[n].Value), false)
		}
		return len(m), nil
	})
	register("scoreboard players get <target> <objective>", func(c *Ctx) (int, error) {
		hs, err := c.holders("target", false)
		if err != nil {
			return 0, err
		}
		if len(hs) != 1 {
			return 0, fail("argument.entity.toomany")
		}
		o, err := c.objective("objective")
		if err != nil {
			return 0, err
		}
		v, ok := c.Src.Env.Scoreboard().Get(hs[0], o.Name)
		if !ok {
			return 0, fail("commands.scoreboard.players.get.null", o.Name, holderMsg(hs[0]))
		}
		c.Src.SendSuccess(translate("commands.scoreboard.players.get.success", holderMsg(hs[0]), v, objFmt(o)), false)
		return int(v), nil
	})
	register("scoreboard players set <targets> <objective> <score>", func(c *Ctx) (int, error) {
		hs, err := c.holders("targets", true)
		if err != nil {
			return 0, err
		}
		o, err := c.writableObjective("objective")
		if err != nil {
			return 0, err
		}
		v := c.Int32("score")
		sb := c.Src.Env.Scoreboard()
		var tr tracker
		for _, h := range hs {
			sb.Set(h, o.Name, v)
			tr.track(h, int(v))
		}
		return tr.feedback(c, func(el any, n int) Msg {
			return translate("commands.scoreboard.players.set.success.single", objFmt(o), holderMsg(el.(string)), v)
		}, func(n, _ int) Msg {
			return translate("commands.scoreboard.players.set.success.multiple", objFmt(o), n, v)
		}, nil)
	})
	addRemove := func(sign int32, key string) Handler {
		return func(c *Ctx) (int, error) {
			hs, err := c.holders("targets", true)
			if err != nil {
				return 0, err
			}
			o, err := c.writableObjective("objective")
			if err != nil {
				return 0, err
			}
			a := c.Int32("score")
			sb := c.Src.Env.Scoreboard()
			var tr tracker
			for _, h := range hs {
				cur, _ := sb.Get(h, o.Name)
				nv := cur + a*sign
				sb.Set(h, o.Name, nv)
				tr.track(h, int(nv))
			}
			return tr.feedback(c, func(el any, v int) Msg {
				return translate("commands.scoreboard.players."+key+".success.single", a, objFmt(o), holderMsg(el.(string)), int32(v))
			}, func(n, _ int) Msg {
				return translate("commands.scoreboard.players."+key+".success.multiple", a, objFmt(o), n)
			}, nil)
		}
	}
	register("scoreboard players add <targets> <objective> <score>", addRemove(1, "add"))
	register("scoreboard players remove <targets> <objective> <score>", addRemove(-1, "remove"))
	register("scoreboard players reset <targets>", func(c *Ctx) (int, error) {
		hs, err := c.holders("targets", true)
		if err != nil {
			return 0, err
		}
		var tr tracker
		for _, h := range hs {
			c.Src.Env.Scoreboard().ResetHolder(h)
			tr.track(h, 1)
		}
		return tr.feedback(c, func(el any, _ int) Msg {
			return translate("commands.scoreboard.players.reset.all.single", holderMsg(el.(string)))
		}, func(n, _ int) Msg { return translate("commands.scoreboard.players.reset.all.multiple", n) }, nil)
	})
	register("scoreboard players reset <targets> <objective>", func(c *Ctx) (int, error) {
		hs, err := c.holders("targets", true)
		if err != nil {
			return 0, err
		}
		o, err := c.objective("objective")
		if err != nil {
			return 0, err
		}
		var tr tracker
		for _, h := range hs {
			c.Src.Env.Scoreboard().ResetScore(h, o.Name)
			tr.track(h, 1)
		}
		return tr.feedback(c, func(el any, _ int) Msg {
			return translate("commands.scoreboard.players.reset.specific.single", objFmt(o), holderMsg(el.(string)))
		}, func(n, _ int) Msg {
			return translate("commands.scoreboard.players.reset.specific.multiple", objFmt(o), n)
		}, nil)
	})
	register("scoreboard players enable <targets> <objective>", func(c *Ctx) (int, error) {
		hs, err := c.holders("targets", true)
		if err != nil {
			return 0, err
		}
		o, err := c.objective("objective")
		if err != nil {
			return 0, err
		}
		if o.Criteria != "trigger" {
			return 0, fail("commands.scoreboard.players.enable.invalid")
		}
		sb := c.Src.Env.Scoreboard()
		var tr tracker
		for _, h := range hs {
			if sb.Scores[h] == nil || sb.Scores[h][o.Name] == nil {
				sb.Set(h, o.Name, 0)
			}
			sc := sb.Scores[h][o.Name]
			ch := sc.Locked
			sc.Locked = false
			sb.Dirty = true
			tr.trackBool(h, ch)
		}
		return tr.feedback(c, func(el any, _ int) Msg {
			return translate("commands.scoreboard.players.enable.success.single", objFmt(o), holderMsg(el.(string)))
		}, func(n, _ int) Msg {
			return translate("commands.scoreboard.players.enable.success.multiple", objFmt(o), n)
		},
			fail("commands.scoreboard.players.enable.failed"))
	})
	register("scoreboard players operation <targets> <targetObjective> <operation> <source> <sourceObjective>", func(c *Ctx) (int, error) {
		ts, err := c.holders("targets", true)
		if err != nil {
			return 0, err
		}
		to, err := c.writableObjective("targetObjective")
		if err != nil {
			return 0, err
		}
		ss, err := c.holders("source", true)
		if err != nil {
			return 0, err
		}
		so, err := c.objective("sourceObjective")
		if err != nil {
			return 0, err
		}
		op := c.Str("operation")
		sb := c.Src.Env.Scoreboard()
		var tr tracker
		sum := 0
		var lastVal int32
		for _, t := range ts {
			var last int32
			for _, s := range ss {
				a, _ := sb.Get(t, to.Name)
				b, _ := sb.Get(s, so.Name)
				na, nb := a, b
				switch op {
				case "=":
					na = b
				case "+=":
					na = a + b
				case "-=":
					na = a - b
				case "*=":
					na = a * b
				case "/=":
					if b == 0 {
						return 0, fail("arguments.operation.div0")
					}
					na = floorDiv(a, b)
				case "%=":
					if b == 0 {
						return 0, fail("arguments.operation.div0")
					}
					na = floorMod(a, b)
				case "<":
					na = min(a, b)
				case ">":
					na = max(a, b)
				case "><":
					na, nb = b, a
				}
				sb.Set(t, to.Name, na)
				if op == "><" {
					sb.Set(s, so.Name, nb)
				}
				last = na
			}
			tr.track(t, 1)
			sum += int(last)
			lastVal = last
		}
		_, err = tr.feedback(c, func(el any, v int) Msg {
			return translate("commands.scoreboard.players.operation.success.single", objFmt(to), holderMsg(el.(string)), lastVal)
		}, func(n, _ int) Msg {
			return translate("commands.scoreboard.players.operation.success.multiple", objFmt(to), n)
		}, nil)
		return sum, err
	})
	displayName := func(clear bool) Handler {
		return func(c *Ctx) (int, error) {
			hs, err := c.holders("targets", true)
			if err != nil {
				return 0, err
			}
			o, err := c.objective("objective")
			if err != nil {
				return 0, err
			}
			sb := c.Src.Env.Scoreboard()
			var tr tracker
			for _, h := range hs {
				if sb.Scores[h] == nil || sb.Scores[h][o.Name] == nil {
					sb.Set(h, o.Name, 0)
				}
				if clear {
					sb.Scores[h][o.Name].Display = nil
				} else {
					sb.Scores[h][o.Name].Display = c.Arg("name").(Msg)
				}
				tr.track(h, 1)
			}
			sb.Dirty = true
			k := "set"
			if clear {
				k = "clear"
			}
			key := "commands.scoreboard.players.display.name." + k + ".success."
			return tr.feedback(c, func(el any, _ int) Msg {
				if clear {
					return translate(key+"single", holderMsg(el.(string)), objFmt(o))
				}
				return translate(key+"single", c.Arg("name"), holderMsg(el.(string)), objFmt(o))
			}, func(n, _ int) Msg {
				if clear {
					return translate(key+"multiple", n, objFmt(o))
				}
				return translate(key+"multiple", c.Arg("name"), n, objFmt(o))
			}, nil)
		}
	}
	register("scoreboard players display name <targets> <objective>", displayName(true))
	register("scoreboard players display name <targets> <objective> <name>", displayName(false))
	numFmt := func(kind string) Handler {
		return func(c *Ctx) (int, error) {
			hs, err := c.holders("targets", true)
			if err != nil {
				return 0, err
			}
			o, err := c.objective("objective")
			if err != nil {
				return 0, err
			}
			sb := c.Src.Env.Scoreboard()
			var f Msg
			switch kind {
			case "blank":
				f = Msg{"type": "minecraft:blank"}
			case "fixed":
				f = Msg{"type": "minecraft:fixed", "value": c.Arg("contents")}
			case "styled":
				f = Msg{"type": "minecraft:styled", "style": c.Arg("style")}
			}
			var tr tracker
			for _, h := range hs {
				if sb.Scores[h] == nil || sb.Scores[h][o.Name] == nil {
					sb.Set(h, o.Name, 0)
				}
				sb.Scores[h][o.Name].NumberFmt = f
				tr.track(h, 1)
			}
			sb.Dirty = true
			k := "set"
			if kind == "" {
				k = "clear"
			}
			key := "commands.scoreboard.players.display.numberFormat." + k + ".success."
			return tr.feedback(c, func(el any, _ int) Msg {
				return translate(key+"single", holderMsg(el.(string)), objFmt(o))
			}, func(n, _ int) Msg { return translate(key+"multiple", n, objFmt(o)) }, nil)
		}
	}
	register("scoreboard players display numberformat <targets> <objective>", numFmt(""))
	register("scoreboard players display numberformat <targets> <objective> blank", numFmt("blank"))
	register("scoreboard players display numberformat <targets> <objective> fixed <contents>", numFmt("fixed"))
	register("scoreboard players display numberformat <targets> <objective> styled <style>", numFmt("styled"))
}

// DisplayOrName は表示名(なければ名前)。
func (o *Objective) DisplayOrName() Msg {
	if o.DisplayName != nil {
		return o.DisplayName
	}
	return text(o.Name)
}

func floorDiv(a, b int32) int32 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func floorMod(a, b int32) int32 {
	m := a % b
	if m != 0 && ((m < 0) != (b < 0)) {
		m += b
	}
	return m
}

var _ = math.MaxInt32
var _ = strings.TrimSpace
