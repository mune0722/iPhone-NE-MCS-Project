package command

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// /clone(CloneCommands を javap で確認)。
// 同じ次元の中だけ複製できる(別の次元の指定は commands.clone.failed にする。推測)。
// ブロックエンティティ・ブロックの予約 tick の複製は未対応(ブロックの状態だけ)。
func init() {
	clone := func(c *Ctx, mode string, strict bool, filter func(state int32) bool) (int, error) {
		srcDim, dstDim := c.Src.Dim, c.Src.Dim
		if v, ok := c.Arg("sourceDimension").(string); ok {
			srcDim = v
		}
		if v, ok := c.Arg("targetDimension").(string); ok {
			dstDim = v
		}
		// getLoadedDimensionAndPosition(begin → end → destination の順)
		begin, err := loadedPos(c, "begin")
		if err != nil {
			return 0, err
		}
		end, err := loadedPos(c, "end")
		if err != nil {
			return 0, err
		}
		dest, err := loadedPos(c, "destination")
		if err != nil {
			return 0, err
		}
		var lo, hi, dlo, dhi [3]int
		for i := 0; i < 3; i++ {
			lo[i], hi[i] = min(begin[i], end[i]), max(begin[i], end[i])
			dlo[i] = dest[i]
			dhi[i] = dest[i] + (hi[i] - lo[i])
		}
		if mode == "normal" && srcDim == dstDim {
			overlap := true
			for i := 0; i < 3; i++ {
				if lo[i] > dhi[i] || dlo[i] > hi[i] {
					overlap = false
				}
			}
			if overlap {
				return 0, fail("commands.clone.overlap")
			}
		}
		volume := int64(hi[0]-lo[0]+1) * int64(hi[1]-lo[1]+1) * int64(hi[2]-lo[2]+1)
		limit := int32(c.Src.Env.Rules().Int("minecraft:max_block_modifications"))
		if int64(limit) < volume {
			return 0, fail("commands.clone.toobig", limit, volume)
		}
		w := c.Src.Env.World()
		loaded := func(l, h [3]int) bool {
			for cx := l[0] >> 4; cx <= h[0]>>4; cx++ {
				for cz := l[2] >> 4; cz <= h[2]>>4; cz++ {
					if !w.Loaded(cx, cz) {
						return false
					}
				}
			}
			return true
		}
		if !loaded(lo, hi) || !loaded(dlo, dhi) {
			return 0, fail("argument.pos.unloaded")
		}
		if srcDim != "minecraft:overworld" || dstDim != "minecraft:overworld" {
			return 0, fail("commands.clone.failed")
		}
		type blk struct {
			pos   [3]int
			state int32
		}
		var list, sources []blk
		// z → y → x の順に集める(バニラの走査順)
		for z := lo[2]; z <= hi[2]; z++ {
			for y := lo[1]; y <= hi[1]; y++ {
				for x := lo[0]; x <= hi[0]; x++ {
					st, _ := w.BlockState(x, y, z)
					if !filter(st) {
						continue
					}
					p := [3]int{x - lo[0] + dlo[0], y - lo[1] + dlo[1], z - lo[2] + dlo[2]}
					list = append(list, blk{p, st})
					sources = append(sources, blk{[3]int{x, y, z}, st})
				}
			}
		}
		if mode == "move" {
			air := airState()
			for _, s := range sources {
				w.SetBlockState(s.pos[0], s.pos[1], s.pos[2], air)
			}
		}
		n := 0
		for _, b := range list {
			if w.SetBlockState(b.pos[0], b.pos[1], b.pos[2], b.state) {
				n++
			}
		}
		_ = strict // strict は隣への更新を省く(この実装の SetBlockState は常に更新する)
		if n == 0 {
			return 0, fail("commands.clone.failed")
		}
		c.Src.SendSuccess(translate("commands.clone.success", n), true)
		return n, nil
	}
	notAir := func(st int32) bool { return !blockstate.States[st].Air }
	all := func(int32) bool { return true }

	for _, head := range []string{"clone <begin> <end>", "clone from <sourceDimension> <begin> <end>"} {
		for _, to := range []string{"", " to <targetDimension>"} {
			base := head + to + " <destination>"
			for _, strictSfx := range []string{"", " strict"} {
				strict := strictSfx != ""
				p := base + strictSfx
				type form struct {
					suffix string
					filter func(c *Ctx) func(int32) bool
				}
				forms := []form{
					{"", func(*Ctx) func(int32) bool { return all }},
					{" replace", func(*Ctx) func(int32) bool { return all }},
					{" masked", func(*Ctx) func(int32) bool { return notAir }},
					{" filtered <filter>", func(c *Ctx) func(int32) bool {
						b := c.Arg("filter").(*BlockArg)
						return b.matchesPred
					}},
				}
				for _, f := range forms {
					f := f
					path := p + f.suffix
					register(path, func(c *Ctx) (int, error) { return clone(c, "normal", strict, f.filter(c)) })
					if strings.TrimSpace(f.suffix) == "" {
						continue
					}
					for _, m := range []string{"force", "move", "normal"} {
						m := m
						register(path+" "+m, func(c *Ctx) (int, error) { return clone(c, m, strict, f.filter(c)) })
					}
				}
			}
		}
	}
}
