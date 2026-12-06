package command

import (
	"math"
	"strconv"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/gamerule"
)

func clockArg(c *Ctx) (string, error) {
	if !c.Has("clock") {
		return "minecraft:overworld", nil
	}
	return c.args["clock"].(*ResourceArg).ID, nil
}

func init() {
	for _, pre := range []string{"time", "time of <clock>"} {
		pre := pre
		register(pre+" set <time>", func(c *Ctx) (int, error) { return timeSetTicks(c, int64(c.Int32("time"))) })
		register(pre+" set <timemarker>", timeSetMarker)
		register(pre+" add <time>", func(c *Ctx) (int, error) {
			clock, _ := clockArg(c)
			ticks, _, _, _ := c.Src.Env.World().Clock(clock)
			v := ticks + int64(c.Int32("time"))
			c.Src.Env.World().SetClockTicks(clock, v)
			c.Src.SendSuccess(translate("commands.time.set.absolute", clock, v), true)
			return int(v), nil
		})
		register(pre+" pause", func(c *Ctx) (int, error) { return timePause(c, true) })
		register(pre+" resume", func(c *Ctx) (int, error) { return timePause(c, false) })
		register(pre+" rate <rate>", func(c *Ctx) (int, error) {
			clock, _ := clockArg(c)
			w := c.Src.Env.World()
			_, _, rate, _ := w.Clock(clock)
			r := c.Float("rate")
			if r == rate {
				return 0, fail("commands.time.rate.already_same", clock, javaFloat(r))
			}
			w.SetClockRate(clock, r)
			c.Src.SendSuccess(translate("commands.time.rate", clock, javaFloat(r)), true)
			return 1, nil
		})
		register(pre+" query time", func(c *Ctx) (int, error) {
			clock, _ := clockArg(c)
			ticks, _, _, _ := c.Src.Env.World().Clock(clock)
			c.Src.SendSuccess(translate("commands.time.query.absolute", clock, ticks), false)
			return int(ticks), nil
		})
		register(pre+" query <timeline>", func(c *Ctx) (int, error) { return timeQueryTimeline(c, false) })
		register(pre+" query <timeline> repetition", func(c *Ctx) (int, error) { return timeQueryTimeline(c, true) })
	}
	register("time query gametime", func(c *Ctx) (int, error) {
		t := c.Src.Env.World().GameTime()
		c.Src.SendSuccess(translate("commands.time.query.gametime", t), false)
		return int(t), nil
	})
	register("time of <clock> query gametime", func(c *Ctx) (int, error) {
		t := c.Src.Env.World().GameTime()
		c.Src.SendSuccess(translate("commands.time.query.gametime", t), false)
		return int(t), nil
	})

	// weather
	weather := func(kind string) {
		set := func(c *Ctx, dur int) (int, error) {
			w := c.Src.Env.World()
			pick := func(k string) int {
				if dur == -1 {
					return w.SampleWeather(k)
				}
				return dur
			}
			switch kind {
			case "clear":
				w.SetWeather(pick("rain_delay"), 0, false, false)
			case "rain":
				w.SetWeather(0, pick("rain_duration"), true, false)
			case "thunder":
				w.SetWeather(0, pick("thunder_duration"), true, true)
			}
			c.Src.SendSuccess(translate("commands.weather.set."+kind), true)
			return dur, nil
		}
		register("weather "+kind, func(c *Ctx) (int, error) { return set(c, -1) })
		register("weather "+kind+" <duration>", func(c *Ctx) (int, error) { return set(c, int(c.Int32("duration"))) })
	}
	weather("clear")
	weather("rain")
	weather("thunder")

	// difficulty
	register("difficulty", func(c *Ctx) (int, error) {
		d := c.Src.Env.World().Difficulty()
		c.Src.SendSuccess(translate("commands.difficulty.query", difficultyName(d)), false)
		return d, nil
	})
	for i, n := range difficultyNames {
		i := i
		register("difficulty "+n, func(c *Ctx) (int, error) {
			w := c.Src.Env.World()
			if w.Difficulty() == i {
				return 0, fail("commands.difficulty.failure", difficultyName(i))
			}
			w.SetDifficulty(i)
			c.Src.SendSuccess(translate("commands.difficulty.success", difficultyName(i)), true)
			return 0, nil
		})
	}

	// gamerule
	register("gamerule <rule>", func(c *Ctx) (int, error) {
		d := gamerule.Lookup(c.Literal(1))
		v := c.Src.Env.Rules().Int(d.Name)
		c.Src.SendSuccess(translate("commands.gamerule.query", d.Name, ruleText(d, v)), false)
		return int(v), nil
	})
	register("gamerule <rule> <value>", func(c *Ctx) (int, error) {
		d := gamerule.Lookup(c.Literal(1))
		var nv int32
		if d.IsInt {
			nv = c.Int32("value")
		} else if c.Bool("value") {
			nv = 1
		}
		rules := c.Src.Env.Rules()
		if rules.Int(d.Name) == nv {
			c.Src.SendSuccess(translate("commands.gamerule.not_set", d.Name, ruleText(d, nv)), true)
			return 0, nil
		}
		rules.Set(d.Name, nv)
		c.Src.SendSuccess(translate("commands.gamerule.set", d.Name, ruleText(d, nv)), true)
		return int(nv), nil
	})

	register("defaultgamemode <gamemode>", func(c *Ctx) (int, error) {
		m := c.Int("gamemode")
		c.Src.Env.World().SetDefaultGameMode(m)
		c.Src.SendSuccess(translate("commands.defaultgamemode.success", translate("gameMode."+modeNames[m])), true)
		return m, nil
	})

	// setworldspawn / spawnpoint
	register("setworldspawn", func(c *Ctx) (int, error) {
		p := c.Src.Pos
		return setWorldSpawn(c, [3]int{int(math.Floor(p.X)), int(math.Floor(p.Y)), int(math.Floor(p.Z))}, 0, 0)
	})
	register("setworldspawn <pos>", func(c *Ctx) (int, error) {
		pos, err := spawnablePos(c, "pos")
		if err != nil {
			return 0, err
		}
		return setWorldSpawn(c, pos, 0, 0)
	})
	register("setworldspawn <pos> <rotation>", func(c *Ctx) (int, error) {
		pos, err := spawnablePos(c, "pos")
		if err != nil {
			return 0, err
		}
		yaw, pitch := c.Coords("rotation").Rotation(c.Src)
		return setWorldSpawn(c, pos, yaw, pitch)
	})
	register("spawnpoint", func(c *Ctx) (int, error) {
		p, err := c.SelfPlayer()
		if err != nil {
			return 0, err
		}
		s := c.Src.Pos
		return setSpawnPoint(c, []Player{p}, [3]int{int(math.Floor(s.X)), int(math.Floor(s.Y)), int(math.Floor(s.Z))}, 0, 0)
	})
	register("spawnpoint <targets>", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		s := c.Src.Pos
		return setSpawnPoint(c, ps, [3]int{int(math.Floor(s.X)), int(math.Floor(s.Y)), int(math.Floor(s.Z))}, 0, 0)
	})
	register("spawnpoint <targets> <pos>", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		pos, err := spawnablePos(c, "pos")
		if err != nil {
			return 0, err
		}
		return setSpawnPoint(c, ps, pos, 0, 0)
	})
	register("spawnpoint <targets> <pos> <rotation>", func(c *Ctx) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		pos, err := spawnablePos(c, "pos")
		if err != nil {
			return 0, err
		}
		yaw, pitch := c.Coords("rotation").Rotation(c.Src)
		return setSpawnPoint(c, ps, pos, yaw, pitch)
	})
}

func difficultyName(d int) Msg { return translate("options.difficulty." + difficultyNames[d]) }

func ruleText(d *gamerule.Def, v int32) string {
	if d.IsInt {
		return strconv.Itoa(int(v))
	}
	if v != 0 {
		return "true"
	}
	return "false"
}

func timeSetTicks(c *Ctx, v int64) (int, error) {
	clock, _ := clockArg(c)
	w := c.Src.Env.World()
	ticks, _, _, _ := w.Clock(clock)
	if v == ticks {
		return 0, fail("commands.time.set.already_at_time", clock, v)
	}
	w.SetClockTicks(clock, v)
	c.Src.SendSuccess(translate("commands.time.set.absolute", clock, v), true)
	return int(v), nil
}

func timeSetMarker(c *Ctx) (int, error) {
	clock, _ := clockArg(c)
	w := c.Src.Env.World()
	ticks, _, _, _ := w.Clock(clock)
	marker := c.Str("timemarker")
	marker = ns(marker)
	for _, tl := range timelines {
		if tl.clock != clock {
			continue
		}
		if t, ok := tl.markers[marker]; ok {
			if tl.period > 0 && ticks%tl.period == t {
				return 0, fail("commands.time.set.already_at_time_marker", clock, marker)
			}
			nt := moveToMarker(ticks, t, tl.period)
			w.SetClockTicks(clock, nt)
			c.Src.SendSuccess(translate("commands.time.set.time_marker", clock, marker), true)
			return int(nt), nil
		}
	}
	return 0, fail("commands.time.no_time_marker_found", marker, clock)
}

func timePause(c *Ctx, pause bool) (int, error) {
	clock, _ := clockArg(c)
	w := c.Src.Env.World()
	_, paused, _, _ := w.Clock(clock)
	if paused == pause {
		key := "commands.time.pause.already_running"
		if pause {
			key = "commands.time.pause.already_paused"
		}
		return 0, fail(key, clock)
	}
	w.SetClockPaused(clock, pause)
	key := "commands.time.resume"
	if pause {
		key = "commands.time.pause"
	}
	c.Src.SendSuccess(translate(key, clock), true)
	return 1, nil
}

func timeQueryTimeline(c *Ctx, rep bool) (int, error) {
	clock, _ := clockArg(c)
	w := c.Src.Env.World()
	name := c.args["timeline"].(*ResourceArg).ID
	tl, ok := timelines[name]
	if !ok {
		return 0, fail("commands.time.wrong_timeline_for_clock", name, clock)
	}
	if tl.clock != clock {
		return 0, fail("commands.time.wrong_timeline_for_clock", name, clock)
	}
	ticks, _, _, _ := w.Clock(clock)
	if rep {
		var n int64
		if tl.period > 0 {
			n = ticks / tl.period
		}
		c.Src.SendSuccess(translate("commands.time.query.timeline.repetitions", name, n), false)
		return int(n), nil
	}
	v := ticks
	if tl.period > 0 {
		v = ticks % tl.period
	}
	c.Src.SendSuccess(translate("commands.time.query.timeline", name, v), false)
	return int(v), nil
}

// spawnablePos は BlockPosArgument.getSpawnablePos(世界の範囲内であること)。
func spawnablePos(c *Ctx, name string) ([3]int, error) {
	p := c.BlockPos(name)
	if !c.Src.Env.World().InWorld(p[0], p[1], p[2]) {
		return p, fail("argument.pos.outofworld")
	}
	return p, nil
}

// loadedPos は BlockPosArgument.getLoadedBlockPos(読み込み済みで世界の範囲内)。
func loadedPos(c *Ctx, name string) ([3]int, error) {
	p := c.BlockPos(name)
	w := c.Src.Env.World()
	if !w.Loaded(p[0]>>4, p[2]>>4) {
		return p, fail("argument.pos.unloaded")
	}
	if !w.InWorld(p[0], p[1], p[2]) {
		return p, fail("argument.pos.outofworld")
	}
	return p, nil
}

func setWorldSpawn(c *Ctx, pos [3]int, yaw, pitch float32) (int, error) {
	w := c.Src.Env.World()
	yaw = float32(wrapDegrees(float64(yaw)))
	pitch = float32(math.Max(-90, math.Min(90, float64(pitch))))
	w.SetWorldSpawn(pos[0], pos[1], pos[2], yaw, pitch)
	c.Src.SendSuccess(translate("commands.setworldspawn.success", int32(pos[0]), int32(pos[1]), int32(pos[2]), yaw, pitch, c.Src.Dim), true)
	return 1, nil
}

func setSpawnPoint(c *Ctx, ps []Player, pos [3]int, yaw, pitch float32) (int, error) {
	yaw = float32(wrapDegrees(float64(yaw)))
	pitch = float32(math.Max(-90, math.Min(90, float64(pitch))))
	n := 0
	for _, p := range ps {
		if sp, ok := p.(interface {
			SetSpawn(dim string, x, y, z int, yaw, pitch float32)
		}); ok {
			sp.SetSpawn(c.Src.Dim, pos[0], pos[1], pos[2], yaw, pitch)
			n++
		}
	}
	if n == 0 {
		return 0, fail("commands.spawnpoint.failed")
	}
	args := []any{int32(pos[0]), int32(pos[1]), int32(pos[2]), yaw, pitch, Msg{"translate": ""}}
	_ = args
	if len(ps) == 1 {
		c.Src.SendSuccess(translate("commands.spawnpoint.success.single", int32(pos[0]), int32(pos[1]), int32(pos[2]), yaw, pitch,
			c.Src.Dim, ps[0].DisplayName()), true)
	} else {
		c.Src.SendSuccess(translate("commands.spawnpoint.success.multiple", int32(pos[0]), int32(pos[1]), int32(pos[2]), yaw, pitch,
			c.Src.Dim, int32(len(ps))), true)
	}
	return n, nil
}

// --- setblock / fill ---

func blockPlace(c *Ctx, b *BlockArg, x, y, z int) bool {
	w := c.Src.Env.World()
	return w.SetBlockState(x, y, z, b.State)
}

func (b *BlockArg) matches(state int32) bool {
	if b.Tag != "" {
		return false
	}
	st := &blockstate.States[state]
	if st.Block != b.Name {
		return false
	}
	for k, v := range b.Props {
		if st.Props[k] != v {
			return false
		}
	}
	return true
}

func init() {
	setblock := func(c *Ctx, mode string) (int, error) {
		p, err := loadedPos(c, "pos")
		if err != nil {
			return 0, err
		}
		w := c.Src.Env.World()
		b := c.Arg("block").(*BlockArg)
		old, _ := w.BlockState(p[0], p[1], p[2])
		switch mode {
		case "keep":
			if !blockstate.States[old].Air {
				return 0, fail("commands.setblock.failed")
			}
		case "destroy":
			w.BreakBlock(p[0], p[1], p[2], true)
		}
		ok := w.SetBlockState(p[0], p[1], p[2], b.State)
		if !ok && mode != "destroy" {
			return 0, fail("commands.setblock.failed")
		}
		c.Src.SendSuccess(translate("commands.setblock.success", int32(p[0]), int32(p[1]), int32(p[2])), true)
		return 1, nil
	}
	register("setblock <pos> <block>", func(c *Ctx) (int, error) { return setblock(c, "replace") })
	for _, m := range []string{"destroy", "keep", "replace", "strict"} {
		m := m
		register("setblock <pos> <block> "+m, func(c *Ctx) (int, error) { return setblock(c, m) })
	}

	fill := func(c *Ctx, mode string, filter *BlockArg) (int, error) {
		from, err := loadedPos(c, "from")
		if err != nil {
			return 0, err
		}
		to, err := loadedPos(c, "to")
		if err != nil {
			return 0, err
		}
		var lo, hi [3]int
		for i := 0; i < 3; i++ {
			lo[i], hi[i] = from[i], to[i]
			if lo[i] > hi[i] {
				lo[i], hi[i] = hi[i], lo[i]
			}
		}
		w := c.Src.Env.World()
		count := int64(hi[0]-lo[0]+1) * int64(hi[1]-lo[1]+1) * int64(hi[2]-lo[2]+1)
		limit := int64(c.Src.Env.Rules().Int("minecraft:max_block_modifications"))
		if count > limit {
			return 0, fail("commands.fill.toobig", int32(limit), int32(count))
		}
		// 範囲のチャンクがすべて読み込まれているか
		for cx := lo[0] >> 4; cx <= hi[0]>>4; cx++ {
			for cz := lo[2] >> 4; cz <= hi[2]>>4; cz++ {
				if !w.Loaded(cx, cz) {
					return 0, fail("argument.pos.unloaded")
				}
			}
		}
		b := c.Arg("block").(*BlockArg)
		changed := 0
		for y := lo[1]; y <= hi[1]; y++ {
			for z := lo[2]; z <= hi[2]; z++ {
				for x := lo[0]; x <= hi[0]; x++ {
					edge := x == lo[0] || x == hi[0] || y == lo[1] || y == hi[1] || z == lo[2] || z == hi[2]
					place := b.State
					old, _ := w.BlockState(x, y, z)
					switch mode {
					case "outline":
						if !edge {
							continue
						}
					case "hollow":
						if !edge {
							place = airState()
						}
					case "keep":
						if !blockstate.States[old].Air {
							continue
						}
					case "destroy":
						w.BreakBlock(x, y, z, true)
					case "replace":
						if filter != nil {
							if !filter.matchesPred(old) {
								continue
							}
						}
					}
					if w.SetBlockState(x, y, z, place) {
						changed++
					}
				}
			}
		}
		if changed == 0 {
			return 0, fail("commands.fill.failed")
		}
		c.Src.SendSuccess(translate("commands.fill.success", int32(changed)), true)
		return changed, nil
	}
	register("fill <from> <to> <block>", func(c *Ctx) (int, error) { return fill(c, "replace", nil) })
	for _, m := range []string{"outline", "hollow", "destroy", "strict", "keep"} {
		m := m
		register("fill <from> <to> <block> "+m, func(c *Ctx) (int, error) { return fill(c, m, nil) })
	}
	register("fill <from> <to> <block> replace", func(c *Ctx) (int, error) { return fill(c, "replace", nil) })
	register("fill <from> <to> <block> replace <filter>", func(c *Ctx) (int, error) {
		return fill(c, "replace", c.Arg("filter").(*BlockArg))
	})
}

func airState() int32 { return blockstate.Blocks["minecraft:air"].Default }

func (b *BlockArg) matchesPred(state int32) bool {
	st := &blockstate.States[state]
	if b.Tag != "" {
		return blockTagContains(b.Tag, st.Block)
	}
	return b.matches(state)
}

func blockTagContains(tag, block string) bool { return false }

var _ = strings.TrimSpace
