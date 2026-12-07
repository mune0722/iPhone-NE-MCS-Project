package server

import (
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/biome"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/surface"
)

var (
	locGen   *gen.Generator
	locGenMu sync.Mutex
)

// locateGen は /locate 用の地形生成器(使うときに作る)。
func (s *Server) locateGen() *gen.Generator {
	locGenMu.Lock()
	defer locGenMu.Unlock()
	if locGen == nil {
		locGen = gen.New(s.cfg.Seed)
	}
	return locGen
}

// outFromOrigin は Mth.outFromOrigin(center, lower, upper, step): center → center+step → center-step → center+2step …
func outFromOrigin(center, lower, upper, step int) []int {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	c := min(max(center, lower), upper)
	var out []int
	for cur := c; ; {
		d := abs(c - cur)
		if !(c-d >= lower || c+d <= upper) {
			return out
		}
		out = append(out, cur)
		below := cur <= c
		if below && c+d+step <= upper {
			cur = c + d + step
			continue
		}
		sub := 0
		if below {
			sub = step
		}
		if prev := c - d - sub; prev >= lower {
			cur = prev
		} else {
			cur = c + d + step
		}
	}
}

// spiral は BlockPos.spiralAround(ZERO, radius, EAST, SOUTH) が返す (x, z) の順。
func spiral(radius int) [][2]int {
	dirs := [4][2]int{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}
	last := [2]int{0, 1}
	leg, legIndex, legSize, legs := -1, 0, 0, 4*radius
	var out [][2]int
	for {
		d := dirs[(leg+4)%4]
		last = [2]int{last[0] + d[0], last[1] + d[1]}
		if legIndex >= legSize {
			if leg >= legs {
				return out
			}
			leg++
			legIndex = 0
			legSize = leg/2 + 1
		}
		legIndex++
		out = append(out, last)
	}
}

// LocateBiome は BiomeSource.findClosestBiome3d(原点から外へ螺旋、各点で高さを原点の近くから)。
func (c cmdWorld) LocateBiome(match func(string) bool, ox, oy, oz, radius, hStep, vStep int) (int, int, int, string, bool) {
	possible := map[string]bool{}
	for _, n := range biome.Overworld().Names() {
		if match(n) {
			possible[n] = true
		}
	}
	if len(possible) == 0 {
		return 0, 0, 0, "", false
	}
	g := c.s.locateGen()
	ys := outFromOrigin(oy, -63, 320, vStep)
	steps := floorDiv(radius, hStep)
	for _, p := range spiral(steps) {
		x, z := ox+p[0]*hStep, oz+p[1]*hStep
		for _, y := range ys {
			b := g.SampleBiome(int32(x>>2), int32(y>>2), int32(z>>2))
			if possible[b] {
				return x, y, z, b, true
			}
		}
	}
	return 0, 0, 0, "", false
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

var (
	hmOnce sync.Once
	hmBM   []bool
	hmBMNL []bool
)

// Height は ServerLevel.getHeight(Heightmap.Types, x, z)(読み込み済みの柱を上から見て、該当するブロックの最上の y+1。なければ世界の底)。
// 該当するブロックは Heightmap.Types の述語どおり(world_surface は空気でない・ocean_floor は blocks_motion_in_heightmap タグ・
// motion_blocking はそれか流体・motion_blocking_no_leaves は blocks_motion_in_heightmap_no_leaves タグか流体)。
func (c cmdWorld) Height(kind string, x, z int) int {
	hmOnce.Do(func() {
		hmBM = feature.BlockTag("blocks_motion_in_heightmap")
		hmBMNL = feature.BlockTag("blocks_motion_in_heightmap_no_leaves")
	})
	pred := func(id int) bool {
		s := &blockstate.States[id]
		switch kind {
		case "world_surface":
			return !s.Air
		case "ocean_floor":
			return hmBM[id]
		case "motion_blocking":
			return hmBM[id] || s.Fluid != nil
		default: // motion_blocking_no_leaves
			return hmBMNL[id] || s.Fluid != nil
		}
	}
	for y := chunk.MinY + chunk.Height - 1; y >= chunk.MinY; y-- {
		if pred(int(c.s.level.Get(x, y, z))) {
			return y + 1
		}
	}
	return chunk.MinY
}

// BiomeAt は BiomeManager.getBiome(ブロック座標 → 揺らぎ付きのクォート座標 → ノイズバイオーム。高さは世界の範囲に収める)。
func (c cmdWorld) BiomeAt(x, y, z int) string {
	qx, qy, qz := surface.ZoomQuart(c.s.cfg.Seed, int32(x), int32(y), int32(z))
	if lo := int32(chunk.MinY >> 2); qy < lo {
		qy = lo
	} else if hi := int32((chunk.MinY+chunk.Height)>>2 - 1); qy > hi {
		qy = hi
	}
	return c.s.locateGen().SampleBiome(qx, qy, qz)
}
