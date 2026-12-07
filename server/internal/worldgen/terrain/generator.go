// Package terrain はバニラ 26.3 のチャンク地形生成の「noise 段階」
// (NoiseBasedChunkGenerator.doFill: 各ブロックが 空気/石/水/溶岩 のどれか)をビット単位で再現する。
// 地表の材質・洞窟彫り・地物は対象外。
package terrain

import (
	"encoding/json"
	"fmt"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/density"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// Block は noise 段階で決まるブロックの種類。
type Block uint8

const (
	Air Block = iota
	Stone
	Water
	Lava
)

func (b Block) String() string { return [...]string{"air", "stone", "water", "lava"}[b] }

// Chunk の寸法(オーバーワールド)。
const (
	MinY   = -64
	Height = 384
)

// Chunk は 1 チャンクぶんの noise 段階の結果。
type Chunk struct {
	CX, CZ int32
	// Blocks は [(y-MinY)*256 + z*16 + x]。
	Blocks []Block
	// Scheduled は流体の更新を予約すべきブロックの Blocks 添字
	// (doFill の shouldScheduleFluidUpdate && 流体あり → markPosForPostProcessing)。
	Scheduled []int32

	aq *aquifer // NoiseChunk.aquifer()(彫りの段階が computeSubstance(x, y, z, 0.0) を引く)
}

// Substance は applyCarvingMask の Aquifer.computeSubstance(x, y, z, 0.0)(x,z は絶対座標)。
// 第 2 戻り値が false なら null(彫らない)。直後に ScheduleFluid で流体の更新予約の要否を読む。
func (c *Chunk) Substance(x, y, z int32) (Block, bool) { return c.aq.computeSubstance(x, y, z, 0.0) }

// ScheduleFluid は直前の Substance の Aquifer.shouldScheduleFluidUpdate。
func (c *Chunk) ScheduleFluid() bool { return c.aq.schedule }

// At は チャンク内座標 (x,z は 0..15、y は絶対座標)のブロック。
func (c *Chunk) At(x, y, z int) Block { return c.Blocks[(y-MinY)*256+z*16+x] }

// Generator は 1 つのシードのオーバーワールド地形生成器。
// 内部のキャッシュのため複数の goroutine から同時には使えない(goroutine ごとに作る)。
type Generator struct {
	comp *density.Compiler

	final, barrier, floodedness, spread, lava, exclusion, surface density.Sampler
	aquiferRandom                                                 rng.Positional

	heights      map[[3]int32]int32 // BaseHeight の結果(列・種類ごと。純関数なので結果は変わらない)
	seaLevel     int32
	defaultFluid Block
	minY, height int32
}

// New はシード seed のオーバーワールド(noise_settings/overworld)の生成器を作る。
func New(seed int64) *Generator {
	raw, ok := data.Get("noise_settings/overworld")
	if !ok {
		panic("terrain: noise_settings/overworld がない")
	}
	var ns struct {
		Noise struct {
			MinY   int32 `json:"min_y"`
			Height int32 `json:"height"`
		} `json:"noise"`
		SeaLevel     int32                      `json:"sea_level"`
		DefaultBlock string                     `json:"default_block"`
		DefaultFluid string                     `json:"default_fluid"`
		Legacy       bool                       `json:"legacy_random_source"`
		Router       map[string]json.RawMessage `json:"noise_router"`
		Aquifers     map[string]json.RawMessage `json:"aquifers"`
	}
	if err := json.Unmarshal(raw, &ns); err != nil {
		panic(err)
	}
	if ns.DefaultBlock != "minecraft:stone" {
		panic(fmt.Sprintf("terrain: default_block %s は未対応", ns.DefaultBlock))
	}
	if ns.Noise.MinY != MinY || ns.Noise.Height != Height {
		panic("terrain: 高さの設定が想定と違う")
	}
	g := &Generator{seaLevel: ns.SeaLevel, minY: ns.Noise.MinY, height: ns.Noise.Height}
	switch ns.DefaultFluid {
	case "minecraft:water":
		g.defaultFluid = Water
	case "minecraft:lava":
		g.defaultFluid = Lava
	default:
		panic("terrain: default_fluid " + ns.DefaultFluid)
	}
	c := density.NewCompiler(seed, ns.Legacy)
	g.comp = c
	g.final = c.Compile(ns.Router["final_density"])
	g.barrier = c.Compile(ns.Aquifers["barrier"])
	g.floodedness = c.Compile(ns.Aquifers["fluid_level_floodedness"])
	g.spread = c.Compile(ns.Aquifers["fluid_level_spread"])
	g.lava = c.Compile(ns.Aquifers["lava"])
	g.exclusion = c.Compile(ns.Aquifers["exclusion"])
	g.surface = c.Compile(ns.Aquifers["surface_level"])
	g.aquiferRandom = c.PositionalFactory("minecraft:aquifer")
	return g
}

// Compiler はこの生成器が使っている密度関数コンパイラ(地表の段階が同じ RandomState を共有するため)。
func (g *Generator) Compiler() *density.Compiler { return g.comp }

// Fill は doFill 相当: チャンク (cx,cz) の全ブロックを求める。
func (g *Generator) Fill(cx, cz int32) *Chunk { return g.FillWithBeard(cx, cz, nil) }

// FillWithBeard は Fill に構造物の地形補正(Beardifier)を加える。beard が nil なら補正なし。
func (g *Generator) FillWithBeard(cx, cz int32, beard density.Sampler) *Chunk {
	g.comp.Beard = beard
	defer func() { g.comp.Beard = nil }()
	minX, minZ := cx*16, cz*16
	// 密度は先にチャンク全体を求める(バニラも sampleVolume で全体を先に求めてから帯水層を引く)。
	g.comp.BeginVolume(minX, g.minY, minZ, 16, g.height, 16)
	dens := make([]float32, 16*int(g.height)*16)
	for y := int32(0); y < g.height; y++ {
		for z := int32(0); z < 16; z++ {
			for x := int32(0); x < 16; x++ {
				dens[int(y)*256+int(z)*16+int(x)] = g.final.Sample(minX+x, g.minY+y, minZ+z)
			}
		}
	}
	g.comp.EndVolume()

	aq := newAquifer(g, minX, g.minY, minZ, g.height)
	ch := &Chunk{CX: cx, CZ: cz, Blocks: make([]Block, len(dens)), aq: aq}
	for z := int32(0); z < 16; z++ {
		for x := int32(0); x < 16; x++ {
			for y := g.height - 1; y >= 0; y-- {
				i := int(y)*256 + int(z)*16 + int(x)
				b, ok := aq.computeSubstance(minX+x, g.minY+y, minZ+z, float64(dens[i]))
				if !ok {
					b = Stone
				}
				ch.Blocks[i] = b
				if aq.schedule && (b == Water || b == Lava) {
					ch.Scheduled = append(ch.Scheduled, int32(i))
				}
			}
		}
	}
	return ch
}
