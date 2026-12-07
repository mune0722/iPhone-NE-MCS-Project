package command

import "strings"

// /schedule(ScheduleCommand を javap で確認)と /function <name> with <source>。
// 関数はデータパックにしかなく、このサーバーには存在しないので、関数の解決(FunctionArgument.getFunctionOrTag)は
// 必ず失敗する。TimerQueue も空なので clear は常に失敗。
func normFn(id string) string {
	if !strings.Contains(id, ":") {
		return "minecraft:" + id
	}
	return id
}

func init() {
	norm := normFn
	// 関数はデータパックにしかなく存在しない。タグは常に存在し中身は空(FunctionArgument.getFunctionOrTag)。
	sched := func(replace bool) Handler {
		return func(c *Ctx) (int, error) {
			raw := c.Str("function")
			tag := strings.HasPrefix(raw, "#")
			id := norm(strings.TrimPrefix(raw, "#"))
			if !tag {
				return 0, fail("arguments.function.unknown", id)
			}
			t := c.Int("time")
			if t == 0 {
				return 0, fail("commands.schedule.same_tick")
			}
			now := c.Src.Env.World().GameTime()
			trigger := now + int64(t)
			key := "#" + id
			if replace {
				Timers.Remove(key)
			}
			Timers.Schedule(key, trigger, true, id)
			c.Src.SendSuccess(translate("commands.schedule.created.tag", text(id), int32(t), trigger), true)
			return int(trigger % 2147483647), nil
		}
	}
	register("schedule function <function> <time>", sched(true))
	register("schedule function <function> <time> append", sched(false))
	register("schedule function <function> <time> replace", sched(true))
	unknown := func(c *Ctx) (int, error) {
		id := c.Str("name")
		if strings.HasPrefix(id, "#") {
			return 0, fail("commands.function.scheduled.no_functions", norm(id[1:]))
		}
		return 0, fail("arguments.function.unknown", norm(id))
	}
	for _, p := range []string{"function <name> with entity <source>", "function <name> with block <source>", "function <name> with storage <source>"} {
		register(p, unknown)
	}
	register("schedule clear <function>", func(c *Ctx) (int, error) {
		id := c.Str("function")
		if strings.HasPrefix(id, "#") {
			id = "#" + norm(id[1:])
		} else {
			id = norm(id)
		}
		n := Timers.Remove(id)
		if n == 0 {
			return 0, fail("commands.schedule.cleared.failure", id)
		}
		c.Src.SendSuccess(translate("commands.schedule.cleared.success", int32(n), id), true)
		return n, nil
	})
}
