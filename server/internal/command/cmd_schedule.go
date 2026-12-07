package command

import "strings"

// /schedule(ScheduleCommand を javap で確認)と /function <name> with <source>。
// 関数はデータパックにしかなく、このサーバーには存在しないので、関数の解決(FunctionArgument.getFunctionOrTag)は
// 必ず失敗する。TimerQueue も空なので clear は常に失敗。
func init() {
	unknown := func(arg string) Handler {
		return func(c *Ctx) (int, error) {
			id := c.Str(arg)
			if strings.HasPrefix(id, "#") {
				return 0, fail("arguments.function.tag.unknown", id[1:])
			}
			return 0, fail("arguments.function.unknown", id)
		}
	}
	for _, p := range []string{"schedule function <function> <time>", "schedule function <function> <time> append", "schedule function <function> <time> replace"} {
		register(p, unknown("function"))
	}
	for _, p := range []string{"function <name> with entity <source>", "function <name> with block <source>", "function <name> with storage <source>"} {
		register(p, unknown("name"))
	}
	register("schedule clear <function>", func(c *Ctx) (int, error) {
		return 0, fail("commands.schedule.cleared.failure", c.Str("function"))
	})
}
