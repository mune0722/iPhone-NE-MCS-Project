package command

import "math"

// /worldborder(WorldBorderCommand を javap で確認)。
func init() {
	secs := func(ticks int64) string { return formatFixed(float64(ticks)/20.0, 2) } // formatTicksToSeconds

	setSize := func(c *Ctx, size float64, ticks int64) (int, error) {
		b := c.Src.Env.World().Border()
		cur := b.Size()
		if cur == size {
			return 0, fail("commands.worldborder.set.failed.nochange")
		}
		if size < 1 {
			return 0, fail("commands.worldborder.set.failed.small")
		}
		if size > 5.9999968e7 {
			return 0, fail("commands.worldborder.set.failed.big", "59999968")
		}
		d := formatFixed(size, 1)
		switch {
		case ticks > 0:
			b.LerpSize(cur, size, ticks)
			if size > cur {
				c.Src.SendSuccess(translate("commands.worldborder.set.grow", d, secs(ticks)), true)
			} else {
				c.Src.SendSuccess(translate("commands.worldborder.set.shrink", d, secs(ticks)), true)
			}
		default:
			b.SetSize(size)
			c.Src.SendSuccess(translate("commands.worldborder.set.immediate", d), true)
		}
		return int(size - cur), nil
	}
	register("worldborder add <distance>", func(c *Ctx) (int, error) {
		b := c.Src.Env.World().Border()
		return setSize(c, b.Size()+c.Double("distance"), 0)
	})
	register("worldborder add <distance> <time>", func(c *Ctx) (int, error) {
		b := c.Src.Env.World().Border()
		return setSize(c, b.Size()+c.Double("distance"), b.LerpTime()+int64(c.Int("time")))
	})
	register("worldborder set <distance>", func(c *Ctx) (int, error) {
		return setSize(c, c.Double("distance"), 0)
	})
	register("worldborder set <distance> <time>", func(c *Ctx) (int, error) {
		return setSize(c, c.Double("distance"), int64(c.Int("time")))
	})
	register("worldborder center <pos>", func(c *Ctx) (int, error) {
		b := c.Src.Env.World().Border()
		v := c.Vec3("pos")
		x, z := float32(v.X), float32(v.Z)
		cx, cz := b.Center()
		if cx == float64(x) && cz == float64(z) {
			return 0, fail("commands.worldborder.center.failed")
		}
		if math.Abs(float64(x)) > 2.9999984e7 || math.Abs(float64(z)) > 2.9999984e7 {
			return 0, fail("commands.worldborder.set.failed.far", "29999984")
		}
		b.SetCenter(float64(x), float64(z))
		c.Src.SendSuccess(translate("commands.worldborder.center.success", formatFixed(float64(x), 2), formatFixed(float64(z), 2)), true)
		return 0, nil
	})
	register("worldborder damage amount <damagePerBlock>", func(c *Ctx) (int, error) {
		b := c.Src.Env.World().Border()
		f := c.Float("damagePerBlock")
		if b.Damage() == float64(f) {
			return 0, fail("commands.worldborder.damage.amount.failed")
		}
		b.SetDamage(float64(f))
		c.Src.SendSuccess(translate("commands.worldborder.damage.amount.success", formatFixed(float64(f), 2)), true)
		return int(f), nil
	})
	register("worldborder damage buffer <distance>", func(c *Ctx) (int, error) {
		b := c.Src.Env.World().Border()
		f := c.Float("distance")
		if b.Buffer() == float64(f) {
			return 0, fail("commands.worldborder.damage.buffer.failed")
		}
		b.SetBuffer(float64(f))
		c.Src.SendSuccess(translate("commands.worldborder.damage.buffer.success", formatFixed(float64(f), 2)), true)
		return int(f), nil
	})
	register("worldborder warning distance <distance>", func(c *Ctx) (int, error) {
		b := c.Src.Env.World().Border()
		n := c.Int("distance")
		if b.WarningBlocks() == n {
			return 0, fail("commands.worldborder.warning.distance.failed")
		}
		b.SetWarningBlocks(n)
		c.Src.SendSuccess(translate("commands.worldborder.warning.distance.success", int32(n)), true)
		return n, nil
	})
	register("worldborder warning time <time>", func(c *Ctx) (int, error) {
		b := c.Src.Env.World().Border()
		n := c.Int("time")
		if b.WarningTime() == n {
			return 0, fail("commands.worldborder.warning.time.failed")
		}
		b.SetWarningTime(n)
		c.Src.SendSuccess(translate("commands.worldborder.warning.time.success", secs(int64(n))), true)
		return n, nil
	})
	register("worldborder get", func(c *Ctx) (int, error) {
		size := c.Src.Env.World().Border().Size()
		c.Src.SendSuccess(translate("commands.worldborder.get", formatFixed(math.Floor(size+0.5), 0)), false)
		return int(math.Floor(size + 0.5)), nil
	})
}
