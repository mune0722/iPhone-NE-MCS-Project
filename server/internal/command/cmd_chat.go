package command

import (
	"math"
	"strings"
)

// Profile はゲームプロファイル(名前と UUID)。
type Profile struct {
	Name string
	UUID [16]byte
}

// Titled は画面中央の文字を出せるプレイヤー。
type Titled interface {
	// SendTitle は kind が title / subtitle / actionbar。
	SendTitle(kind string, m Msg)
	SetTitleTimes(fadeIn, stay, fadeOut int32)
	ClearTitle(reset bool)
}

// Kickable は切断できるプレイヤー。
type Kickable interface{ Kick(reason Msg) }

// Profiles は game_profile 引数を解決する(オンラインでなくても名前だけで可)。
func (c *Ctx) Profiles(name string) ([]Profile, error) {
	a := c.args[name].(*ProfileArg)
	if a.Sel != nil {
		es, err := a.Sel.Find(c.Src)
		if err != nil {
			return nil, err
		}
		var out []Profile
		for _, e := range es {
			if p := e.AsPlayer(); p != nil {
				out = append(out, Profile{p.Name(), p.UUID()})
			}
		}
		if len(out) == 0 {
			return nil, fail("argument.entity.notfound.player")
		}
		return out, nil
	}
	return []Profile{c.Src.Env.ResolveProfile(a.Name)}, nil
}

func init() {
	// --- msg / tell / w ---
	register("msg <targets> <message>", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		m, err := c.Arg("message").(*MessageArg).Resolve(c.Src, c.Src.Perm >= 2)
		if err != nil {
			return 0, err
		}
		for _, p := range ps {
			c.Src.Env.DisguisedTo(c.Src.Entity, m, ChatMsgOutgoing, c.Src.DisplayName(), p.DisplayName())
			c.Src.Env.DisguisedTo(p, m, ChatMsgIncoming, c.Src.DisplayName(), nil)
		}
		return len(ps), nil
	})

	// --- teammsg ---
	register("teammsg <message>", func(c *Ctx) (int, error) {
		e, err := c.SelfEntity()
		if err != nil {
			return 0, err
		}
		sb := c.Src.Env.Scoreboard()
		tn, ok := sb.TeamOf[scoreHolderName(e)]
		if !ok {
			return 0, fail("commands.teammsg.failed.noteam")
		}
		team := sb.Teams[tn]
		m, err := c.Arg("message").(*MessageArg).Resolve(c.Src, c.Src.Perm >= 2)
		if err != nil {
			return 0, err
		}
		tname := teamDisplay(team)
		n := 0
		for _, p := range c.Src.Env.Players() {
			if sb.TeamOf[scoreHolderName(p)] != tn {
				continue
			}
			if Entity(p) == e {
				c.Src.Env.DisguisedTo(p, m, ChatTeamOutgoing, c.Src.DisplayName(), tname)
			} else {
				c.Src.Env.DisguisedTo(p, m, ChatTeamIncoming, c.Src.DisplayName(), tname)
			}
			n++
		}
		return n, nil
	})

	// --- tellraw ---
	register("tellraw <targets> <message>", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		m := c.Arg("message").(Msg)
		for _, p := range ps {
			r, err := resolveComponent(c.Src, m, p, 0)
			if err != nil {
				return 0, err
			}
			c.Src.Env.Tell(p, r)
		}
		return len(ps), nil
	})

	// --- title ---
	titleShow := func(kind, show string) {
		register("title <targets> "+kind+" <title>", func(c *Ctx) (int, error) {
			ps, err := c.Players("targets")
			if err != nil {
				return 0, err
			}
			m := c.Arg("title").(Msg)
			for _, p := range ps {
				r, err := resolveComponent(c.Src, m, p, 0)
				if err != nil {
					return 0, err
				}
				if t, ok := p.(Titled); ok {
					t.SendTitle(kind, r)
				}
			}
			titleFeedback(c, "commands.title.show."+show, ps)
			return len(ps), nil
		})
	}
	titleShow("title", "title")
	titleShow("subtitle", "subtitle")
	titleShow("actionbar", "actionbar")
	register("title <targets> clear", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		for _, p := range ps {
			if t, ok := p.(Titled); ok {
				t.ClearTitle(false)
			}
		}
		titleFeedback(c, "commands.title.cleared", ps)
		return len(ps), nil
	})
	register("title <targets> reset", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		for _, p := range ps {
			if t, ok := p.(Titled); ok {
				t.ClearTitle(true)
			}
		}
		titleFeedback(c, "commands.title.reset", ps)
		return len(ps), nil
	})
	register("title <targets> times <fadeIn> <stay> <fadeOut>", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		for _, p := range ps {
			if t, ok := p.(Titled); ok {
				t.SetTitleTimes(c.Int32("fadeIn"), c.Int32("stay"), c.Int32("fadeOut"))
			}
		}
		titleFeedback(c, "commands.title.times", ps)
		return len(ps), nil
	})

	// --- teleport ---
	register("teleport <location>", func(c *Ctx) (int, error) {
		e, err := c.SelfEntity()
		if err != nil {
			return 0, err
		}
		return teleportToPos(c, []Entity{e}, c.Coords("location"), nil, nil)
	})
	register("teleport <destination>", func(c *Ctx) (int, error) {
		e, err := c.SelfEntity()
		if err != nil {
			return 0, err
		}
		d, err := c.Entity("destination")
		if err != nil {
			return 0, err
		}
		return teleportToEntity(c, []Entity{e}, d)
	})
	register("teleport <targets> <destination>", func(c *Ctx) (int, error) {
		es, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		d, err := c.Entity("destination")
		if err != nil {
			return 0, err
		}
		return teleportToEntity(c, es, d)
	})
	register("teleport <targets> <location>", func(c *Ctx) (int, error) {
		es, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		return teleportToPos(c, es, c.Coords("location"), nil, nil)
	})
	register("teleport <targets> <location> <rotation>", func(c *Ctx) (int, error) {
		es, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		return teleportToPos(c, es, c.Coords("location"), c.Coords("rotation"), nil)
	})
	register("teleport <targets> <location> facing <facingLocation>", func(c *Ctx) (int, error) {
		es, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		v := c.Vec3("facingLocation")
		return teleportToPos(c, es, c.Coords("location"), nil, &lookAt{pos: &v})
	})
	facingEntity := func(c *Ctx, anchor int) (int, error) {
		es, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		f, err := c.Entity("facingEntity")
		if err != nil {
			return 0, err
		}
		return teleportToPos(c, es, c.Coords("location"), nil, &lookAt{entity: f, anchor: anchor})
	}
	register("teleport <targets> <location> facing entity <facingEntity>", func(c *Ctx) (int, error) { return facingEntity(c, 0) })
	register("teleport <targets> <location> facing entity <facingEntity> <facingAnchor>", func(c *Ctx) (int, error) {
		return facingEntity(c, c.args["facingAnchor"].(int))
	})
}

type lookAt struct {
	pos    *Vec3
	entity Entity
	anchor int
}

func titleFeedback(c *Ctx, key string, ps []Player) {
	if len(ps) == 1 {
		c.Src.SendSuccess(translate(key+".single", ps[0].DisplayName()), true)
	} else {
		c.Src.SendSuccess(translate(key+".multiple", int32(len(ps))), true)
	}
}

func teamDisplay(t *Team) Msg {
	if t.DisplayName != nil {
		return Msg{"text": "", "extra": []any{t.DisplayName}}
	}
	return Msg{"text": t.Name}
}

// チャットの種類(disguised_chat で送る値。chat_type 登録簿の番号+1)。
const (
	ChatMsgIncoming  int32 = 3
	ChatMsgOutgoing  int32 = 4
	ChatTeamIncoming int32 = 6
	ChatTeamOutgoing int32 = 7
)

// resolveComponent は ComponentUtils.updateForEntity(selector・score・translate の引数などを実際の値にする)。
func resolveComponent(src *Source, m Msg, e Entity, depth int) (Msg, error) {
	if depth > 100 {
		return m, nil
	}
	out := Msg{}
	for k, v := range m {
		out[k] = v
	}
	if sel, ok := m["selector"].(string); ok {
		r := NewReader(sel)
		s, err := parseSelector(r, false, false, src)
		if err != nil {
			return nil, fail("argument.entity.invalid")
		}
		es, ferr := s.Find(src)
		if ferr != nil {
			return nil, ferr
		}
		delete(out, "selector")
		delete(out, "separator")
		names := joinNames(es)
		if len(es) == 0 {
			names = Msg{"text": ""}
		}
		out["text"] = ""
		out["extra"] = append([]any{names}, asSlice(out["extra"])...)
	}
	if sc, ok := m["score"].(map[string]any); ok {
		name, _ := sc["name"].(string)
		obj, _ := sc["objective"].(string)
		holder := name
		if strings.HasPrefix(name, "@") {
			r := NewReader(name)
			s, err := parseSelector(r, true, false, src)
			if err == nil {
				es, ferr := s.Find(src)
				if ferr != nil {
					return nil, ferr
				}
				if len(es) > 0 {
					holder = scoreHolderName(es[0])
				}
			}
		} else if name == "*" && e != nil {
			holder = scoreHolderName(e)
		}
		v, _ := src.Env.Scoreboard().Get(holder, obj)
		delete(out, "score")
		out["text"] = itoa(int(v))
	}
	if w, ok := m["with"].([]any); ok {
		nw := make([]any, len(w))
		for i, a := range w {
			if am, ok := a.(map[string]any); ok {
				r, err := resolveComponent(src, am, e, depth+1)
				if err != nil {
					return nil, err
				}
				nw[i] = r
			} else {
				nw[i] = a
			}
		}
		out["with"] = nw
	}
	if ex, ok := m["extra"].([]any); ok {
		ne := make([]any, len(ex))
		for i, a := range ex {
			if am, ok := a.(map[string]any); ok {
				r, err := resolveComponent(src, am, e, depth+1)
				if err != nil {
					return nil, err
				}
				ne[i] = r
			} else {
				ne[i] = a
			}
		}
		out["extra"] = ne
	}
	return out, nil
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// --- teleport の実体 ---

func lookAngles(from, to Vec3) (yaw, pitch float32) {
	dx, dy, dz := to.X-from.X, to.Y-from.Y, to.Z-from.Z
	h := math.Sqrt(dx*dx + dz*dz)
	yaw = float32(wrapDegrees(float64(float32(math.Atan2(dz, dx)*180/math.Pi)) - 90))
	pitch = float32(wrapDegrees(float64(float32(-(math.Atan2(dy, h) * 180 / math.Pi)))))
	return
}

func teleportTo(c *Ctx, e Entity, x, y, z float64, yaw, pitch float32, la *lookAt) error {
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	if !c.Src.Env.World().InSpawnableBounds(bx, by, bz) {
		return fail("commands.teleport.invalidPosition")
	}
	if la != nil {
		from := Vec3{x, y, z}
		if c.Src.Anchor == 1 {
			from.Y += e.EyeHeight()
		}
		var to Vec3
		if la.pos != nil {
			to = *la.pos
		} else {
			p := la.entity.Pos()
			to = p
			if la.anchor == 1 {
				to.Y += la.entity.EyeHeight()
			}
		}
		yaw, pitch = lookAngles(from, to)
	}
	e.TeleportTo(x, y, z, yaw, pitch)
	return nil
}

func teleportToEntity(c *Ctx, es []Entity, d Entity) (int, error) {
	p := d.Pos()
	yaw, pitch := d.Rot()
	for _, e := range es {
		if err := teleportTo(c, e, p.X, p.Y, p.Z, yaw, pitch, nil); err != nil {
			return 0, err
		}
	}
	if len(es) == 1 {
		c.Src.SendSuccess(translate("commands.teleport.success.entity.single", es[0].DisplayName(), d.DisplayName()), true)
	} else {
		c.Src.SendSuccess(translate("commands.teleport.success.entity.multiple", int32(len(es)), d.DisplayName()), true)
	}
	return len(es), nil
}

func teleportToPos(c *Ctx, es []Entity, loc, rot *Coordinates, la *lookAt) (int, error) {
	pos := loc.Position(c.Src)
	for _, e := range es {
		yaw, pitch := e.Rot()
		if rot != nil {
			if rot.x.relative {
				yaw = float32(wrapDegrees(float64(yaw) + rot.x.value))
			} else {
				yaw = float32(wrapDegrees(rot.x.value))
			}
			if rot.y.relative {
				pitch = float32(math.Max(-90, math.Min(90, float64(pitch)+rot.y.value)))
			} else {
				pitch = float32(math.Max(-90, math.Min(90, rot.y.value)))
			}
		}
		if err := teleportTo(c, e, pos.X, pos.Y, pos.Z, yaw, pitch, la); err != nil {
			return 0, err
		}
	}
	if len(es) == 1 {
		c.Src.SendSuccess(translate("commands.teleport.success.location.single", es[0].DisplayName(),
			fmt6(pos.X), fmt6(pos.Y), fmt6(pos.Z)), true)
	} else {
		c.Src.SendSuccess(translate("commands.teleport.success.location.multiple", int32(len(es)),
			fmt6(pos.X), fmt6(pos.Y), fmt6(pos.Z)), true)
	}
	return len(es), nil
}
