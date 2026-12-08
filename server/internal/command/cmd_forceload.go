package command

import (
	"fmt"
	"math"
	"strings"
)

// /forceload(ForceLoadCommand を javap で確認)。
func init() {
	chunkStr := func(x, z int) string { return fmt.Sprintf("[%d, %d]", x, z) }
	unpack := func(l int64) (int, int) { return int(int32(l)), int(int32(l >> 32)) }
	xz := func(c *Ctx, name string) (int, int) {
		v := c.Vec3(name)
		return int(math.Floor(v.X)), int(math.Floor(v.Z))
	}

	change := func(c *Ctx, add bool) (int, error) {
		fx, fz := xz(c, "from")
		tx, tz := fx, fz
		if _, ok := c.args["to"]; ok {
			tx, tz = xz(c, "to")
		}
		minX, minZ := min(fx, tx), min(fz, tz)
		maxX, maxZ := max(fx, tx), max(fz, tz)
		if minX < -30000000 || minZ < -30000000 || maxX >= 30000000 || maxZ >= 30000000 {
			return 0, fail("argument.pos.outofworld")
		}
		x0, z0, x1, z1 := minX>>4, minZ>>4, maxX>>4, maxZ>>4
		n := int64(x1-x0+1) * int64(z1-z0+1)
		if n > 256 {
			return 0, fail("commands.forceload.toobig", int32(256), n)
		}
		w := c.Src.Env.World()
		dim := c.Src.Dim
		var t tracker
		for x := x0; x <= x1; x++ {
			for z := z0; z <= z1; z++ {
				t.trackBool(chunkStr(x, z), w.ForceChunk(dim, x, z, add))
			}
		}
		kind, zeroKey := "removed", "commands.forceload.removed.failure"
		if add {
			kind, zeroKey = "added", "commands.forceload.added.failure"
		}
		return t.feedback(c,
			func(el any, v int) Msg {
				return translate("commands.forceload."+kind+".single", el.(string), dim)
			},
			func(cnt, v int) Msg {
				return translate("commands.forceload."+kind+".multiple", cnt, dim, chunkStr(x0, z0), chunkStr(x1, z1))
			}, fail(zeroKey))
	}
	register("forceload add <from>", func(c *Ctx) (int, error) { return change(c, true) })
	register("forceload add <from> <to>", func(c *Ctx) (int, error) { return change(c, true) })
	register("forceload remove <from>", func(c *Ctx) (int, error) { return change(c, false) })
	register("forceload remove <from> <to>", func(c *Ctx) (int, error) { return change(c, false) })
	register("forceload remove all", func(c *Ctx) (int, error) {
		w := c.Src.Env.World()
		for _, l := range w.ForcedChunks(c.Src.Dim) {
			x, z := unpack(l)
			w.ForceChunk(c.Src.Dim, x, z, false)
		}
		c.Src.SendSuccess(translate("commands.forceload.removed.all", c.Src.Dim), true)
		return 0, nil
	})
	register("forceload query", func(c *Ctx) (int, error) {
		w := c.Src.Env.World()
		list := w.ForcedChunks(c.Src.Dim)
		if len(list) > 0 {
			var parts []string
			for _, l := range list {
				x, z := unpack(l)
				parts = append(parts, chunkStr(x, z))
			}
			j := strings.Join(parts, ", ")
			if len(list) == 1 {
				c.Src.SendSuccess(translate("commands.forceload.list.single", c.Src.Dim, j), false)
			} else {
				c.Src.SendSuccess(translate("commands.forceload.list.multiple", len(list), c.Src.Dim, j), false)
			}
		} else {
			c.Src.SendFailure(translate("commands.forceload.added.none", c.Src.Dim))
		}
		return len(list), nil
	})
	register("forceload query <pos>", func(c *Ctx) (int, error) {
		x, z := xz(c, "pos")
		cx, cz := x>>4, z>>4
		w := c.Src.Env.World()
		for _, l := range w.ForcedChunks(c.Src.Dim) {
			if lx, lz := unpack(l); lx == cx && lz == cz {
				c.Src.SendSuccess(translate("commands.forceload.query.success", chunkStr(cx, cz), c.Src.Dim), false)
				return 1, nil
			}
		}
		return 0, fail("commands.forceload.query.failure", chunkStr(cx, cz), c.Src.Dim)
	})
}
