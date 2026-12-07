package command

import (
	"sync"
	"time"
)

// /stopwatch(StopwatchCommand / Stopwatches を javap で確認)。時刻は Util.getMillis(実時間)。
// 保存(stopwatches のセーブデータ)は未対応で、再起動で消える。
var (
	stopwatchMu sync.Mutex
	stopwatches = map[string]int64{}
)

func nowMillis() int64 { return time.Now().UnixMilli() }

func init() {
	register("stopwatch create <id>", func(c *Ctx) (int, error) {
		id := c.Str("id")
		stopwatchMu.Lock()
		defer stopwatchMu.Unlock()
		if _, ok := stopwatches[id]; ok {
			return 0, fail("commands.stopwatch.already_exists", id)
		}
		stopwatches[id] = nowMillis()
		c.Src.SendSuccess(translate("commands.stopwatch.create.success", id), true)
		return 1, nil
	})
	query := func(c *Ctx, scale float64) (int, error) {
		id := c.Str("id")
		stopwatchMu.Lock()
		start, ok := stopwatches[id]
		stopwatchMu.Unlock()
		if !ok {
			return 0, fail("commands.stopwatch.does_not_exist", id)
		}
		secs := float64(nowMillis()-start) / 1000.0
		c.Src.SendSuccess(translate("commands.stopwatch.query", id, javaDouble(secs)), true)
		return int(secs * scale), nil
	}
	register("stopwatch query <id>", func(c *Ctx) (int, error) { return query(c, 1) })
	register("stopwatch query <id> <scale>", func(c *Ctx) (int, error) { return query(c, c.Double("scale")) })
	register("stopwatch restart <id>", func(c *Ctx) (int, error) {
		id := c.Str("id")
		stopwatchMu.Lock()
		defer stopwatchMu.Unlock()
		if _, ok := stopwatches[id]; !ok {
			return 0, fail("commands.stopwatch.does_not_exist", id)
		}
		stopwatches[id] = nowMillis()
		c.Src.SendSuccess(translate("commands.stopwatch.restart.success", id), true)
		return 1, nil
	})
	register("stopwatch remove <id>", func(c *Ctx) (int, error) {
		id := c.Str("id")
		stopwatchMu.Lock()
		defer stopwatchMu.Unlock()
		if _, ok := stopwatches[id]; !ok {
			return 0, fail("commands.stopwatch.does_not_exist", id)
		}
		delete(stopwatches, id)
		c.Src.SendSuccess(translate("commands.stopwatch.remove.success", id), true)
		return 1, nil
	})
}
