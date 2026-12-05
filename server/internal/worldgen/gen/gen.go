// Package gen はバニラ 26.3 のオーバーワールド生成をまとめる入口。
// 今はバイオーム(ノイズバイオーム)まで。地形の塗り・地表・彫り・地物は順に足していく。
package gen

import (
	"encoding/json"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/biome"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/density"
)

const (
	MinY     = -64
	Sections = 24
)

// Generator はシードごとのワールド生成器(RandomState 相当)。同時に使ってよい。
type Generator struct {
	Seed    int64
	mu      sync.Mutex
	climate *biome.Climate
	list    *biome.List
}

func New(seed int64) *Generator {
	c := density.NewCompiler(seed, false)
	raw, ok := data.Get("noise_settings/overworld")
	if !ok {
		panic("gen: noise_settings/overworld がない")
	}
	var ns struct {
		R map[string]json.RawMessage `json:"noise_router"`
	}
	if err := json.Unmarshal(raw, &ns); err != nil {
		panic(err)
	}
	return &Generator{
		Seed: seed,
		climate: &biome.Climate{
			Temperature: c.Compile(ns.R["temperature"]), Humidity: c.Compile(ns.R["vegetation"]),
			Continentalness: c.Compile(ns.R["continents"]), Erosion: c.Compile(ns.R["erosion"]),
			Depth: c.Compile(ns.R["depth"]), Weirdness: c.Compile(ns.R["ridges"]),
		},
		list: biome.Overworld(),
	}
}

// Biomes はチャンクの全区画のノイズバイオーム(区画ごと 4×4×4、並びは y<<4|z<<2|x)。
// バニラの ChunkAccess.fillBiomesFromNoise と同じく、各クォート位置で climate を引いて表を探す。
func (g *Generator) Biomes(cx, cz int) [Sections][64]string {
	var out [Sections][64]string
	g.mu.Lock() // density の Sampler と RTree の直前結果は共有状態を持たないが、念のため順序を固定する
	defer g.mu.Unlock()
	qx0, qz0 := int32(cx*4), int32(cz*4)
	for si := 0; si < Sections; si++ {
		qy0 := int32((MinY >> 2) + si*4)
		// LevelChunkSection.fillBiomesFromNoise と同じ x→y→z の順(RTree の直前結果からの探索に効く)
		for qx := int32(0); qx < 4; qx++ {
			for qy := int32(0); qy < 4; qy++ {
				for qz := int32(0); qz < 4; qz++ {
					out[si][qy<<4|qz<<2|qx] = g.list.Find(g.climate.Sample(qx0+qx, qy0+qy, qz0+qz))
				}
			}
		}
	}
	return out
}
