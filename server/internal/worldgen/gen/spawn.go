package gen

import (
	"encoding/json"
	"math"
	"strconv"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/biome"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/density"
)

type spawnParam struct {
	fn       density.Sampler
	min, max int64
}

// SpawnOrigin は NoiseSpawnFinder.findSpawnPosition(noise_settings の spawn_target を使う)。
// バニラはこのブロック座標を含むチャンクを出発点に、そのチャンク内で立てる場所を探す。
func (g *Generator) SpawnOrigin() (x, z int32) {
	raw, _ := data.Get("noise_settings/overworld")
	var ns struct {
		T []map[string][2]json.Number `json:"spawn_target"`
	}
	if err := json.Unmarshal(raw, &ns); err != nil || len(ns.T) == 0 {
		return 0, 0
	}
	c := density.NewCompiler(g.Seed, false)
	var targets [][]spawnParam
	for _, t := range ns.T {
		var ps []spawnParam
		for name, r := range t {
			lo, _ := strconv.ParseFloat(string(r[0]), 32)
			hi, _ := strconv.ParseFloat(string(r[1]), 32)
			ps = append(ps, spawnParam{c.Ref(name), biome.Quantize(float32(lo)), biome.Quantize(float32(hi))})
		}
		targets = append(targets, ps)
	}
	fitness := func(bx, bz int32) int64 {
		qx, qz := (bx>>2)<<2, (bz>>2)<<2
		best := int64(math.MaxInt64)
		for _, ps := range targets {
			var f int64
			for _, p := range ps {
				v := biome.Quantize(p.fn.Sample(qx, 0, qz))
				d := int64(0)
				if a := v - p.max; a > 0 {
					d = a
				} else if b := p.min - v; b > 0 {
					d = b
				}
				f += d * d
			}
			best = min(best, f)
		}
		return best*2048*2048 + int64(bx)*int64(bx) + int64(bz)*int64(bz)
	}
	bx, bz := int32(0), int32(0)
	bf := fitness(0, 0)
	radial := func(maxR, step float32) {
		var ang float32
		r := step
		ox, oz := bx, bz
		for r <= maxR {
			x := ox + int32(math.Sin(float64(ang))*float64(r))
			z := oz + int32(math.Cos(float64(ang))*float64(r))
			if f := fitness(x, z); f < bf {
				bx, bz, bf = x, z, f
			}
			ang += step / r
			if float64(ang) > 6.283185307179586 {
				ang = 0
				r += step
			}
		}
	}
	radial(2048, 512)
	radial(512, 32)
	return bx, bz
}
