package server

import (
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/biome"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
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
