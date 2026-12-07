package command

import (
	"fmt"
	"sort"
)

// TickManager は ServerTickRateManager(と MinecraftServer の tick 時間の集計)。
type TickManager interface {
	TickRate() float32
	NanosPerTick() int64
	IsFrozen() bool
	IsSprinting() bool
	IsSteppingForward() bool
	SetTickRate(r float32)
	SetFrozen(b bool)
	StepIfPaused(n int) bool
	StopStepping() bool
	StopSprinting() bool
	RequestSprint(n int) bool
	AverageTickNanos() int64
	TickTimesNanos() []int64
}

// TickEnv は Env が実装すると /tick が使える。
type TickEnv interface{ TickManager() TickManager }

func tickMgr(c *Ctx) TickManager {
	if te, ok := c.Src.Env.(TickEnv); ok {
		return te.TickManager()
	}
	return nil
}

// /tick(TickCommand を javap で確認)。
func init() {
	ms := func(n int64) string { return fmt.Sprintf("%.1f", float32(n)/float32(1000000)) }
	needMgr := func(c *Ctx, f func(m TickManager) (int, error)) (int, error) {
		m := tickMgr(c)
		if m == nil {
			return 0, fail("command.failed")
		}
		return f(m)
	}
	register("tick query", func(c *Ctx) (int, error) {
		return needMgr(c, func(m TickManager) (int, error) {
			avg := ms(m.AverageTickNanos())
			rate := fmt.Sprintf("%.1f", m.TickRate())
			if m.IsSprinting() {
				c.Src.SendSuccess(translate("commands.tick.status.sprinting"), false)
				c.Src.SendSuccess(translate("commands.tick.query.rate.sprinting", rate, avg), false)
			} else {
				switch {
				case m.IsFrozen():
					c.Src.SendSuccess(translate("commands.tick.status.frozen"), false)
				case m.NanosPerTick() < m.AverageTickNanos():
					c.Src.SendSuccess(translate("commands.tick.status.lagging"), false)
				default:
					c.Src.SendSuccess(translate("commands.tick.status.running"), false)
				}
				c.Src.SendSuccess(translate("commands.tick.query.rate.running", rate, avg, ms(m.NanosPerTick())), false)
			}
			ts := m.TickTimesNanos()
			sorted := append([]int64(nil), ts...)
			sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
			n := len(sorted)
			c.Src.SendSuccess(translate("commands.tick.query.percentiles",
				ms(sorted[n/2]), ms(sorted[int(float64(n)*0.95)]), ms(sorted[int(float64(n)*0.99)]), int32(n)), false)
			return int(m.TickRate()), nil
		})
	})
	register("tick rate <rate>", func(c *Ctx) (int, error) {
		return needMgr(c, func(m TickManager) (int, error) {
			r := c.Float("rate")
			m.SetTickRate(r)
			c.Src.SendSuccess(translate("commands.tick.rate.success", fmt.Sprintf("%.1f", r)), true)
			return int(r), nil
		})
	})
	freeze := func(on bool) Handler {
		return func(c *Ctx) (int, error) {
			return needMgr(c, func(m TickManager) (int, error) {
				if on {
					if m.IsSprinting() {
						m.StopSprinting()
					}
					if m.IsSteppingForward() {
						m.StopStepping()
					}
				}
				m.SetFrozen(on)
				if on {
					c.Src.SendSuccess(translate("commands.tick.status.frozen"), true)
					return 1, nil
				}
				c.Src.SendSuccess(translate("commands.tick.status.running"), true)
				return 0, nil
			})
		}
	}
	register("tick freeze", freeze(true))
	register("tick unfreeze", freeze(false))
	step := func(c *Ctx, n int) (int, error) {
		return needMgr(c, func(m TickManager) (int, error) {
			if !m.StepIfPaused(n) {
				return 0, fail("commands.tick.step.fail")
			}
			c.Src.SendSuccess(translate("commands.tick.step.success", int32(n)), true)
			return 1, nil
		})
	}
	register("tick step", func(c *Ctx) (int, error) { return step(c, 1) })
	register("tick step <time>", func(c *Ctx) (int, error) { return step(c, c.Int("time")) })
	register("tick step stop", func(c *Ctx) (int, error) {
		return needMgr(c, func(m TickManager) (int, error) {
			if !m.StopStepping() {
				return 0, fail("commands.tick.step.stop.fail")
			}
			c.Src.SendSuccess(translate("commands.tick.step.stop.success"), true)
			return 1, nil
		})
	})
	register("tick sprint <time>", func(c *Ctx) (int, error) {
		return needMgr(c, func(m TickManager) (int, error) {
			if m.RequestSprint(c.Int("time")) {
				c.Src.SendSuccess(translate("commands.tick.sprint.stop.success"), true)
			}
			c.Src.SendSuccess(translate("commands.tick.status.sprinting"), true)
			return 1, nil
		})
	})
	register("tick sprint stop", func(c *Ctx) (int, error) {
		return needMgr(c, func(m TickManager) (int, error) {
			if !m.StopSprinting() {
				return 0, fail("commands.tick.sprint.stop.fail")
			}
			c.Src.SendSuccess(translate("commands.tick.sprint.stop.success"), true)
			return 1, nil
		})
	})
}
