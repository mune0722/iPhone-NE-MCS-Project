package command

// /team /tag /trigger。

func teamFmt(t *Team) Msg {
	name := t.DisplayName
	if name == nil {
		name = text(t.Name)
	}
	m := Msg{"text": "[", "extra": []any{name, text("]")}, "hover_event": Msg{"action": "show_text", "value": text(t.Name)}}
	if t.Color != "" && t.Color != "reset" {
		m["color"] = t.Color
	}
	return m
}

func (c *Ctx) team(name string) (*Team, error) {
	n := c.Str(name)
	t := c.Src.Env.Scoreboard().Teams[n]
	if t == nil {
		return nil, fail("team.notFound", n)
	}
	return t, nil
}

func init() {
	register("team list", func(c *Ctx) (int, error) {
		ts := c.Src.Env.Scoreboard().TeamList()
		if len(ts) == 0 {
			c.Src.SendSuccess(translate("commands.team.list.teams.empty"), false)
			return 0, nil
		}
		var ms []Msg
		for _, t := range ts {
			ms = append(ms, teamFmt(t))
		}
		c.Src.SendSuccess(translate("commands.team.list.teams.success", len(ts), joinMsgs(ms)), false)
		return len(ts), nil
	})
	register("team list <team>", func(c *Ctx) (int, error) {
		t, err := c.team("team")
		if err != nil {
			return 0, err
		}
		if len(t.Members) == 0 {
			c.Src.SendSuccess(translate("commands.team.list.members.empty", teamFmt(t)), false)
			return 0, nil
		}
		var ms []Msg
		for _, m := range t.MembersInOrder() {
			ms = append(ms, text(m))
		}
		c.Src.SendSuccess(translate("commands.team.list.members.success", teamFmt(t), len(t.Members), joinMsgs(ms)), false)
		return len(t.Members), nil
	})
	add := func(c *Ctx) (int, error) {
		sb := c.Src.Env.Scoreboard()
		n := c.Str("team")
		if sb.Teams[n] != nil {
			return 0, fail("commands.team.add.duplicate")
		}
		t := &Team{Name: n, Color: "reset", NametagVis: "always", DeathMsgVis: "always", Collision: "always", SeeInvisibles: true, FriendlyFire: true}
		if c.Has("displayName") {
			t.DisplayName = c.Arg("displayName").(Msg)
		}
		sb.AddTeam(t)
		c.Src.SendSuccess(translate("commands.team.add.success", teamFmt(t)), true)
		return len(sb.Teams), nil
	}
	register("team add <team>", add)
	register("team add <team> <displayName>", add)
	register("team remove <team>", func(c *Ctx) (int, error) {
		t, err := c.team("team")
		if err != nil {
			return 0, err
		}
		sb := c.Src.Env.Scoreboard()
		sb.RemoveTeam(t.Name)
		c.Src.SendSuccess(translate("commands.team.remove.success", teamFmt(t)), true)
		return len(sb.Teams), nil
	})
	register("team empty <team>", func(c *Ctx) (int, error) {
		t, err := c.team("team")
		if err != nil {
			return 0, err
		}
		if len(t.Members) == 0 {
			return 0, fail("commands.team.empty.unchanged")
		}
		n := len(t.Members)
		for _, m := range append([]string(nil), t.Members...) {
			c.Src.Env.Scoreboard().LeaveTeam(m)
		}
		c.Src.SendSuccess(translate("commands.team.empty.success", n, teamFmt(t)), true)
		return n, nil
	})
	join := func(c *Ctx) (int, error) {
		t, err := c.team("team")
		if err != nil {
			return 0, err
		}
		var hs []string
		if c.Has("members") {
			hs, err = c.holders("members", false)
			if err != nil {
				return 0, err
			}
		} else {
			e, err := c.SelfEntity()
			if err != nil {
				return 0, err
			}
			hs = []string{scoreHolderName(e)}
		}
		var tr tracker
		for _, h := range hs {
			c.Src.Env.Scoreboard().JoinTeam(h, t.Name)
			tr.track(h, 1)
		}
		return tr.feedback(c, func(el any, _ int) Msg {
			return translate("commands.team.join.success.single", text(el.(string)), teamFmt(t))
		}, func(n, _ int) Msg { return translate("commands.team.join.success.multiple", n, teamFmt(t)) }, nil)
	}
	register("team join <team>", join)
	register("team join <team> <members>", join)
	register("team leave <members>", func(c *Ctx) (int, error) {
		hs, err := c.holders("members", false)
		if err != nil {
			return 0, err
		}
		var tr tracker
		for _, h := range hs {
			tr.trackBool(h, c.Src.Env.Scoreboard().LeaveTeam(h))
		}
		return tr.feedback(c, func(el any, _ int) Msg {
			return translate("commands.team.leave.success.single", text(el.(string)))
		}, func(n, _ int) Msg { return translate("commands.team.leave.success.multiple", n) }, nil)
	})

	// --- modify ---
	register("team modify <team> displayName <displayName>", func(c *Ctx) (int, error) {
		t, err := c.team("team")
		if err != nil {
			return 0, err
		}
		m := c.Arg("displayName").(Msg)
		if t.DisplayName != nil && plainText(t.DisplayName) == plainText(m) || t.DisplayName == nil && t.Name == plainText(m) {
			return 0, fail("commands.team.option.name.unchanged")
		}
		t.DisplayName = m
		c.Src.Env.Scoreboard().Dirty = true
		c.Src.SendSuccess(translate("commands.team.option.name.success", teamFmt(t)), true)
		return 1, nil
	})
	setColor := func(c *Ctx, col string) (int, error) {
		t, err := c.team("team")
		if err != nil {
			return 0, err
		}
		if t.Color == col {
			return 0, fail("commands.team.option.color.unchanged")
		}
		t.Color = col
		c.Src.Env.Scoreboard().Dirty = true
		if col == "reset" {
			c.Src.SendSuccess(translate("commands.team.option.color.clear.success", teamFmt(t)), true)
		} else {
			c.Src.SendSuccess(translate("commands.team.option.color.success", teamFmt(t), col), true)
		}
		return 0, nil
	}
	register("team modify <team> color reset", func(c *Ctx) (int, error) { return setColor(c, "reset") })
	register("team modify <team> color <value>", func(c *Ctx) (int, error) { return setColor(c, c.Str("value")) })
	flag := func(name, key string, get func(t *Team) *bool) {
		register("team modify <team> "+name+" <allowed>", func(c *Ctx) (int, error) {
			t, err := c.team("team")
			if err != nil {
				return 0, err
			}
			v := c.Bool("allowed")
			p := get(t)
			if *p == v {
				k := "alreadyDisabled"
				if v {
					k = "alreadyEnabled"
				}
				return 0, fail("commands.team.option." + key + "." + k)
			}
			*p = v
			c.Src.Env.Scoreboard().Dirty = true
			k := "disabled"
			if v {
				k = "enabled"
			}
			c.Src.SendSuccess(translate("commands.team.option."+key+"."+k, teamFmt(t)), true)
			return 1, nil
		})
	}
	flag("friendlyFire", "friendlyfire", func(t *Team) *bool { return &t.FriendlyFire })
	flag("seeFriendlyInvisibles", "seeFriendlyInvisibles", func(t *Team) *bool { return &t.SeeInvisibles })
	enum := func(name, key string, vals []string, tr string, get func(t *Team) *string) {
		for _, v := range vals {
			v := v
			register("team modify <team> "+name+" "+v, func(c *Ctx) (int, error) {
				t, err := c.team("team")
				if err != nil {
					return 0, err
				}
				p := get(t)
				if *p == v {
					return 0, fail("commands.team.option." + key + ".unchanged")
				}
				*p = v
				c.Src.Env.Scoreboard().Dirty = true
				c.Src.SendSuccess(translate("commands.team.option."+key+".success", teamFmt(t), translate(tr+"."+v)), true)
				return 0, nil
			})
		}
	}
	vis := []string{"never", "hideForOtherTeams", "hideForOwnTeam", "always"}
	enum("nametagVisibility", "nametagVisibility", vis, "team.visibility", func(t *Team) *string { return &t.NametagVis })
	enum("deathMessageVisibility", "deathMessageVisibility", vis, "team.visibility", func(t *Team) *string { return &t.DeathMsgVis })
	enum("collisionRule", "collisionRule", []string{"never", "pushOwnTeam", "pushOtherTeams", "always"}, "team.collision", func(t *Team) *string { return &t.Collision })
	register("team modify <team> prefix <prefix>", func(c *Ctx) (int, error) {
		t, err := c.team("team")
		if err != nil {
			return 0, err
		}
		t.Prefix = c.Arg("prefix").(Msg)
		c.Src.Env.Scoreboard().Dirty = true
		c.Src.SendSuccess(translate("commands.team.option.prefix.success", t.Prefix), true)
		return 1, nil
	})
	register("team modify <team> suffix <suffix>", func(c *Ctx) (int, error) {
		t, err := c.team("team")
		if err != nil {
			return 0, err
		}
		t.Suffix = c.Arg("suffix").(Msg)
		c.Src.Env.Scoreboard().Dirty = true
		c.Src.SendSuccess(translate("commands.team.option.suffix.success", t.Suffix), true)
		return 1, nil
	})

	// --- tag ---
	register("tag <targets> list", func(c *Ctx) (int, error) {
		es, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		seen := map[string]bool{}
		var all []string
		for _, e := range es {
			for _, t := range e.Tags() {
				if !seen[t] {
					seen[t] = true
					all = append(all, t)
				}
			}
		}
		var ms []Msg
		for _, t := range all {
			ms = append(ms, text(t))
		}
		total := len(all)
		if len(es) == 1 {
			if total == 0 {
				c.Src.SendSuccess(translate("commands.tag.list.single.empty", es[0].DisplayName()), false)
			} else {
				c.Src.SendSuccess(translate("commands.tag.list.single.success", es[0].DisplayName(), total, joinMsgs(ms)), false)
			}
		} else {
			if total == 0 {
				c.Src.SendSuccess(translate("commands.tag.list.multiple.empty", len(es)), false)
			} else {
				c.Src.SendSuccess(translate("commands.tag.list.multiple.success", len(es), total, joinMsgs(ms)), false)
			}
		}
		return total, nil
	})
	tagOp := func(add bool) Handler {
		return func(c *Ctx) (int, error) {
			es, err := c.Entities("targets")
			if err != nil {
				return 0, err
			}
			tag := c.Str("name")
			var tr tracker
			for _, e := range es {
				if add {
					tr.trackBool(e, e.AddTag(tag))
				} else {
					tr.trackBool(e, e.RemoveTag(tag))
				}
			}
			k, fk := "remove", "commands.tag.remove.failed"
			if add {
				k, fk = "add", "commands.tag.add.failed"
			}
			return tr.feedback(c, func(el any, _ int) Msg {
				return translate("commands.tag."+k+".success.single", tag, el.(Entity).DisplayName())
			}, func(n, _ int) Msg { return translate("commands.tag."+k+".success.multiple", tag, n) }, fail(fk))
		}
	}
	register("tag <targets> add <name>", tagOp(true))
	register("tag <targets> remove <name>", tagOp(false))

	// --- trigger ---
	trig := func(mode string) Handler {
		return func(c *Ctx) (int, error) {
			e := c.Src.Entity
			if e == nil || e.AsPlayer() == nil {
				return 0, fail("permissions.requires.player")
			}
			sb := c.Src.Env.Scoreboard()
			o := sb.Objectives[c.Str("objective")]
			if o == nil {
				return 0, fail("arguments.objective.notFound", c.Str("objective"))
			}
			if o.Criteria != "trigger" {
				return 0, fail("commands.trigger.failed.invalid")
			}
			h := scoreHolderName(e)
			sc := sb.Scores[h][o.Name]
			if sc == nil || sc.Locked {
				return 0, fail("commands.trigger.failed.unprimed")
			}
			v, _ := sb.Get(h, o.Name)
			switch mode {
			case "add":
				v += c.Int32("value")
			case "set":
				v = c.Int32("value")
			default:
				v++
			}
			sb.Set(h, o.Name, v)
			sb.Scores[h][o.Name].Locked = true
			switch mode {
			case "add":
				c.Src.SendSuccess(translate("commands.trigger.add.success", objFmt(o), c.Int32("value")), true)
			case "set":
				c.Src.SendSuccess(translate("commands.trigger.set.success", objFmt(o), c.Int32("value")), true)
			default:
				c.Src.SendSuccess(translate("commands.trigger.simple.success", objFmt(o)), true)
			}
			return int(v), nil
		}
	}
	register("trigger <objective>", trig(""))
	register("trigger <objective> add <value>", trig("add"))
	register("trigger <objective> set <value>", trig("set"))
}
