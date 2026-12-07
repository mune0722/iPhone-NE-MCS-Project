package command

import (
	"fmt"
	"time"
)

// IdleEnv は Env が実装すると /setidletimeout が値を保存する。
type IdleEnv interface{ SetPlayerIdleTimeout(minutes int) }

// /version(VersionCommand.dumpVersion を javap で確認。値は 26.3 の version.json)。
// build_time は Date.toString(JVM の既定タイムゾーン。こちらは time.Local)。
func init() {
	register("version", func(c *Ctx) (int, error) {
		c.Src.SendSystemMessage(translate("commands.version.header"))
		for _, m := range []Msg{
			translate("commands.version.id", "26.3"),
			translate("commands.version.name", "26.3"),
			translate("commands.version.data", int32(5023)),
			translate("commands.version.series", "main"),
			translate("commands.version.protocol", int32(777), fmt.Sprintf("0x%x", 777)),
			{"translate": "commands.version.build_time", "with": []any{Msg{"text": time.Date(2026, 9, 15, 11, 20, 48, 0, time.UTC).In(time.Local).Format("Mon Jan 02 15:04:05 MST 2006")}}},
			translate("commands.version.pack.resource", "97.1"),
			translate("commands.version.pack.data", "121.0"),
			translate("commands.version.stable.yes"),
		} {
			c.Src.SendSystemMessage(m)
		}
		return 1, nil
	})
	// /setidletimeout(SetPlayerIdleTimeoutCommand)。戻り値は分。
	register("setidletimeout <minutes>", func(c *Ctx) (int, error) {
		n := c.Int("minutes")
		if ie, ok := c.Src.Env.(IdleEnv); ok {
			ie.SetPlayerIdleTimeout(n)
		}
		if n > 0 {
			c.Src.SendSuccess(translate("commands.setidletimeout.success", int32(n)), true)
		} else {
			c.Src.SendSuccess(translate("commands.setidletimeout.success.disabled"), true)
		}
		return n, nil
	})
}
