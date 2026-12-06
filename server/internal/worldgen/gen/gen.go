// Package gen はバニラ 26.3 のオーバーワールド生成をまとめる入口。
// 今はバイオーム(ノイズバイオーム)まで。地形の塗り・地表・彫り・地物は順に足していく。
package gen

import (
	"encoding/json"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/biome"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/carve"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/density"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/surface"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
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

	terr   *terrain.Generator // 遅延(Surface を呼んだとき)
	surf   *surface.System
	stored map[[2]int32]*[Sections][64]string // 地表が読むチャンクごとの保存バイオーム

	carvers []carve.Carver // 彫りのバイオームの carvers(オーバーワールドの全バイオームで同じ。gen_test で確認)

	// beard はチャンクの地形に加える構造物の補正(Beardifier)。nil なら補正なし。
	beard func(cx, cz int32) density.Sampler
}

// SetBeard は構造物の地形補正(Beardifier.forStructuresInChunk)を返す関数を設定する。nil を返すと補正なし。
func (g *Generator) SetBeard(f func(cx, cz int32) density.Sampler) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.beard = f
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
	g.mu.Lock()
	defer g.mu.Unlock()
	g.noiseBiome(int32(cx*4), MinY>>2, int32(cz*4)) // 保存値(チャンクごとに直前の葉を空にして引いたもの)を作る
	return *g.stored[[2]int32{int32(cx), int32(cz)}]
}

// noiseBiome はクォート座標のノイズバイオーム名(g.mu を持っている間に呼ぶ)。
//
// バニラの地表はチャンクごとに保存されたバイオーム(BIOMES 段階で、区画 下→上・各区画 x→y→z の順に引いたもの)を読む。
// RTree の「直前の葉」は同点の勝敗に効くので、保存値はチャンクごとに直前の葉を空にして引き、覚える。
func (g *Generator) noiseBiome(qx, qy, qz int32) string {
	k := [2]int32{qx >> 2, qz >> 2}
	arr := g.stored[k]
	if arr == nil {
		if g.stored == nil || len(g.stored) >= 512 {
			g.stored = map[[2]int32]*[Sections][64]string{}
		}
		arr = new([Sections][64]string)
		g.list.ResetHint()
		qx0, qz0 := k[0]*4, k[1]*4
		for si := 0; si < Sections; si++ {
			qy0 := int32((MinY >> 2) + si*4)
			for x := int32(0); x < 4; x++ {
				for y := int32(0); y < 4; y++ {
					for z := int32(0); z < 4; z++ {
						arr[si][y<<4|z<<2|x] = g.list.Find(g.climate.Sample(qx0+x, qy0+y, qz0+z))
					}
				}
			}
		}
		g.stored[k] = arr
	}
	return arr[(qy-(MinY>>2))>>2][(qy&3)<<4|(qz&3)<<2|(qx&3)]
}

// Surface はチャンクの noise 段階(terrain.Fill)に地表の段階(MaterialSystem.buildSurface)をかけ、
// ブロック状態番号のチャンクを返す。バイオームは BiomeManager のズーム越しに引く。
func (g *Generator) Surface(cx, cz int32) *surface.Chunk {
	g.mu.Lock()
	defer g.mu.Unlock()
	sc, _ := g.surfaceLocked(cx, cz)
	return sc
}

func (g *Generator) surfaceLocked(cx, cz int32) (*surface.Chunk, *terrain.Chunk) {
	if g.terr == nil {
		g.terr = terrain.New(g.Seed)
		g.surf = surface.New(g.terr.Compiler(), g.Seed)
	}
	var beard density.Sampler
	if g.beard != nil {
		beard = g.beard(cx, cz)
	}
	tc := g.terr.FillWithBeard(cx, cz, beard)
	return g.surf.Build(tc, g.noiseBiome), tc
}

// Carved は carvers 段階を終えたチャンク。
type Carved struct {
	*surface.Chunk
	// Mask は CarvingMask(周囲 8 チャンクの洞窟・峡谷が彫った位置。彫らなかった(null の)位置も含む)。
	Mask *carve.Mask
}

// Carve は Surface の結果に洞窟・峡谷の彫り(NoiseBasedChunkGenerator.generateCarvers: 周囲 8 チャンクの
// carvers で CarvingMask を作り、applyCarvingMask で空気・水・溶岩に置き換え、草/菌糸の直下の土を地表の規則で置き直す)をかける。
func (g *Generator) Carve(cx, cz int32) *Carved {
	g.mu.Lock()
	defer g.mu.Unlock()
	sc, tc := g.surfaceLocked(cx, cz)
	if g.carvers == nil {
		for _, n := range carve.BiomeCarvers("plains") {
			g.carvers = append(g.carvers, carve.Load(n))
		}
	}
	m := carve.NewMask()
	carve.Generate(g.Seed, cx, cz, g.carvers, m)
	if !m.Empty() {
		g.surf.ApplyCarving(sc, tc, m.Visit)
	}
	return &Carved{Chunk: sc, Mask: m}
}
