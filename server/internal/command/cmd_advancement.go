package command

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/advancement"
)

// /advancement(AdvancementCommands と CommandResponseTracker を javap で確認)。
// 各プレイヤーの結果(変わった数)を集め、成功は「0 でないプレイヤー」、失敗は「対象全員」の数で
// 1 人なら one 版、複数なら many 版のメッセージを選ぶ。結果は合計。

// AdvPlayer は進捗を持つプレイヤー。
type AdvPlayer interface {
	Advancements() *advancement.Player
}

// AdvancementName は Advancement.name(holder)([タイトル] にホバーで説明、表示がなければ id そのまま)。
func AdvancementName(a *advancement.Advancement) Msg {
	d := a.Display
	if d == nil {
		return Msg{"text": a.ID}
	}
	color := "green"
	if d.Type() == 1 {
		color = "dark_purple"
	}
	cp := func(m map[string]any) Msg {
		o := Msg{}
		for k, v := range m {
			o[k] = v
		}
		return o
	}
	body := cp(d.Title)
	if _, ok := body["color"]; !ok {
		body["color"] = color
	}
	body["extra"] = []any{Msg{"text": "\n"}, cp(d.Description)}
	hover := cp(d.Title)
	hover["hover_event"] = Msg{"action": "show_text", "value": body}
	return Msg{"translate": "chat.square_brackets", "with": []any{hover}, "color": color}
}

type advResult struct {
	p Player
	n int
}

func advElem(rs []advResult, nonZero bool) []Player {
	var out []Player
	for _, r := range rs {
		if !nonZero || r.n != 0 {
			out = append(out, r.p)
		}
	}
	return out
}

func advTotal(rs []advResult) int {
	t := 0
	for _, r := range rs {
		t += r.n
	}
	return t
}

func advHolder(c *Ctx) (*advancement.Node, error) {
	ra, _ := c.Arg("advancement").(*ResourceArg)
	id := ""
	if ra != nil {
		id = ra.ID
	}
	n := advancement.Default().Nodes[id]
	if n == nil {
		return nil, fail("advancement.advancementNotFound", text(id))
	}
	return n, nil
}

func init() {
	for _, act := range []string{"grant", "revoke"} {
		act := act
		grant := act == "grant"
		prefix := "commands.advancement." + act
		perform := func(p Player, advs []*advancement.Advancement) int {
			ap, ok := p.(AdvPlayer)
			if !ok {
				return 0
			}
			pa := ap.Advancements()
			n := 0
			for _, a := range advs {
				pr := pa.GetOrStart(a)
				if grant {
					if pr.IsDone() {
						continue
					}
					for _, c := range a.Order {
						if pr.Criteria[c] == nil {
							if _, has := pr.Criteria[c]; has {
								pa.Award(a, c)
							}
						}
					}
					n++
				} else {
					if !pr.HasProgress() {
						continue
					}
					for _, c := range a.Order {
						if pr.Done(c) {
							pa.Revoke(a, c)
						}
					}
					n++
				}
			}
			return n
		}
		run := func(c *Ctx, advs []*advancement.Advancement) (int, error) {
			ps, err := c.Players("targets")
			if err != nil {
				return 0, err
			}
			var rs []advResult
			for _, p := range ps {
				rs = append(rs, advResult{p, perform(p, advs)})
			}
			total := advTotal(rs)
			if len(advs) == 1 {
				name := AdvancementName(advs[0])
				if total == 0 {
					all := advElem(rs, false)
					if len(all) == 1 {
						return 0, fail(prefix+".one.to.one.failure", name, all[0].DisplayName())
					}
					return 0, fail(prefix+".one.to.many.failure", name, len(all))
				}
				nz := advElem(rs, true)
				if len(nz) == 1 {
					c.Src.SendSuccess(translate(prefix+".one.to.one.success", name, nz[0].DisplayName()), true)
				} else {
					c.Src.SendSuccess(translate(prefix+".one.to.many.success", name, len(nz)), true)
				}
				return total, nil
			}
			if total == 0 {
				all := advElem(rs, false)
				if len(all) == 1 {
					return 0, fail(prefix+".many.to.one.failure", len(advs), all[0].DisplayName())
				}
				return 0, fail(prefix+".many.to.many.failure", len(advs), len(all))
			}
			nz := advElem(rs, true)
			if len(nz) == 1 {
				c.Src.SendSuccess(translate(prefix+".many.to.one.success", len(advs), nz[0].DisplayName()), true)
			} else {
				c.Src.SendSuccess(translate(prefix+".many.to.many.success", len(advs), len(nz)), true)
			}
			return total, nil
		}
		collect := func(c *Ctx, parents, children bool) ([]*advancement.Advancement, error) {
			n, err := advHolder(c)
			if err != nil {
				return nil, err
			}
			var out []*advancement.Advancement
			if parents {
				for p := n.Parent; p != nil; p = p.Parent {
					out = append(out, p.Adv)
				}
			}
			out = append(out, n.Adv)
			if children {
				var add func(*advancement.Node)
				add = func(x *advancement.Node) {
					for _, ch := range x.Children {
						out = append(out, ch.Adv)
						add(ch)
					}
				}
				add(n)
			}
			return out, nil
		}
		base := "advancement " + act + " <targets> "
		for _, m := range []struct {
			lit      string
			par, chi bool
		}{{"only", false, false}, {"from", false, true}, {"until", true, false}, {"through", true, true}} {
			m := m
			register(base+m.lit+" <advancement>", func(c *Ctx) (int, error) {
				// Java の引数評価順: getPlayers → getAdvancement
				if _, err := c.Players("targets"); err != nil {
					return 0, err
				}
				advs, err := collect(c, m.par, m.chi)
				if err != nil {
					return 0, err
				}
				return run(c, advs)
			})
		}
		register(base+"only <advancement> <criterion>", func(c *Ctx) (int, error) {
			ps, err := c.Players("targets") // Java の引数評価順: getPlayers が先
			if err != nil {
				return 0, err
			}
			n, err := advHolder(c)
			if err != nil {
				return 0, err
			}
			crit := c.Str("criterion")
			if _, ok := n.Adv.Criteria[crit]; !ok {
				return 0, fail("commands.advancement.criterionNotFound", AdvancementName(n.Adv), crit)
			}
			var rs []advResult
			for _, p := range ps {
				v := 0
				if ap, ok := p.(AdvPlayer); ok {
					pa := ap.Advancements()
					var ch bool
					if grant {
						ch = pa.Award(n.Adv, crit)
					} else {
						ch = pa.Revoke(n.Adv, crit)
					}
					if ch {
						v = 1
					}
				}
				rs = append(rs, advResult{p, v})
			}
			total := advTotal(rs)
			name := AdvancementName(n.Adv)
			if total == 0 {
				all := advElem(rs, false)
				if len(all) == 1 {
					return 0, fail(prefix+".criterion.to.one.failure", crit, name, all[0].DisplayName())
				}
				return 0, fail(prefix+".criterion.to.many.failure", crit, name, len(all))
			}
			nz := advElem(rs, true)
			if len(nz) == 1 {
				c.Src.SendSuccess(translate(prefix+".criterion.to.one.success", crit, name, nz[0].DisplayName()), true)
			} else {
				c.Src.SendSuccess(translate(prefix+".criterion.to.many.success", crit, name, len(nz)), true)
			}
			return total, nil
		})
		register(base+"everything", func(c *Ctx) (int, error) {
			var advs []*advancement.Advancement
			for _, n := range advancement.Default().All {
				advs = append(advs, n.Adv)
			}
			return run(c, advs)
		})
	}
}
