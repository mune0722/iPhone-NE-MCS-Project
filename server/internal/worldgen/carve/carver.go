// Package carve はバニラ 26.3 の洞窟・峡谷の彫り(carvers 段階の前半: WorldCarver 群と、周囲 8 チャンクからの
// CarvingMask の生成)を移植する。彫った印を実際のブロックに反映する後半(applyCarvingMask)は surface.System.ApplyCarving。
//
// 乱数・浮動小数点の演算順はバイトコードのとおり(Go の積和の融合を避けるため、積は float32(…)/float64(…) で丸めてから足す)。
package carve

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// chunkPos はチャンク座標。
type chunkPos struct{ x, z int32 }

func (p chunkPos) minBlockX() int32     { return p.x << 4 }
func (p chunkPos) minBlockZ() int32     { return p.z << 4 }
func (p chunkPos) middleBlockX() int32  { return p.x<<4 + 8 }
func (p chunkPos) middleBlockZ() int32  { return p.z<<4 + 8 }
func (p chunkPos) blockX(o int32) int32 { return p.x<<4 + o }
func (p chunkPos) blockZ(o int32) int32 { return p.z<<4 + o }

// skipper は WorldCarver.CarveSkipChecker。
type skipper interface {
	shouldSkip(dx, dy, dz float64, y int32) bool
}

// Carver は WorldCarver(洞窟 CaveWorldCarver と峡谷 CanyonWorldCarver)。
type Carver interface {
	isStartChunk(r *rng.Legacy) bool
	carve(r *rng.Legacy, target, src chunkPos, m *Mask)
}

// ---- 共通 ----

// carveEllipsoid は WorldCarver.carveEllipsoid。
func carveEllipsoid(c chunkPos, x, y, z, hr, vr float64, m *Mask, sk skipper) {
	mx, mz := float64(c.middleBlockX()), float64(c.middleBlockZ())
	f := 16.0 + float64(hr*2.0)
	if abs(x-mx) > f || abs(z-mz) > f {
		return
	}
	minX, minZ := c.minBlockX(), c.minBlockZ()
	i := max(mthFloor(x-hr)-minX-1, 0)
	j := min(mthFloor(x+hr)-minX, 15)
	k := max(mthFloor(y-vr)-1, m.MinY)
	l := min(mthFloor(y+vr)+1, m.MaxY)
	mm := max(mthFloor(z-hr)-minZ-1, 0)
	n := min(mthFloor(z+hr)-minZ, 15)
	for lx := i; lx <= j; lx++ {
		bx := c.blockX(lx)
		dx := (float64(bx) + 0.5 - x) / hr
		for lz := mm; lz <= n; lz++ {
			bz := c.blockZ(lz)
			dz := (float64(bz) + 0.5 - z) / hr
			if float64(dx*dx)+float64(dz*dz) >= 1.0 {
				continue
			}
			for yy := l; yy > k; yy-- {
				dy := (float64(yy) - 0.5 - y) / vr
				if !sk.shouldSkip(dx, dy, dz, yy) {
					m.Carve(lx, yy, lz)
				}
			}
		}
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	if v == 0 {
		return 0
	}
	return v
}

// canReach は WorldCarver.canReach。
func canReach(c chunkPos, x, z float64, step, steps int32, thickness float32) bool {
	dx := x - float64(c.middleBlockX())
	dz := z - float64(c.middleBlockZ())
	rem := float64(steps - step)
	lim := float64(float32(float32(thickness+2.0) + 16.0))
	return float64(float64(dx*dx)+float64(dz*dz))-float64(rem*rem) <= float64(lim*lim)
}

// ---- 設定の読み込み ----

// Load は carver/<名前>(データ)からカーバーを作る。
func Load(name string) Carver {
	name = strings.TrimPrefix(name, "minecraft:")
	raw, ok := data.Get("carver/" + name)
	if !ok {
		panic("carve: carver/" + name + " がない")
	}
	var t struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		panic(err)
	}
	switch strings.TrimPrefix(t.Type, "minecraft:") {
	case "cave":
		return loadCave(raw)
	case "canyon":
		return loadCanyon(raw)
	}
	panic(fmt.Sprintf("carve: carver/%s の type %s は未対応", name, t.Type))
}

// BiomeCarvers はバイオーム(biome/<名前>)の carvers(順序つき)。
func BiomeCarvers(biome string) []string {
	raw, ok := data.Get("biome/" + strings.TrimPrefix(biome, "minecraft:"))
	if !ok {
		panic("carve: biome/" + biome + " がない")
	}
	var b struct {
		Carvers json.RawMessage `json:"carvers"`
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		panic(err)
	}
	var list []string
	if len(b.Carvers) > 0 && b.Carvers[0] == '"' {
		var s string
		json.Unmarshal(b.Carvers, &s)
		return []string{s}
	}
	if err := json.Unmarshal(b.Carvers, &list); err != nil {
		panic(err)
	}
	return list
}

// Generate は NoiseBasedChunkGenerator.generateCarvers の前半: チャンク (cx,cz) に周囲 8 チャンク(17×17)の
// カーバーを順に当てて m に印をつける。carvers は対象チャンクのバイオームの carvers を読み込んだもの
// (オーバーワールドの全バイオームで同じ。gen 側で確認している)。
func Generate(seed int64, cx, cz int32, carvers []Carver, m *Mask) {
	r := rng.NewLegacy(0)
	target := chunkPos{cx, cz}
	for dx := int32(-8); dx <= 8; dx++ {
		for dz := int32(-8); dz <= 8; dz++ {
			src := chunkPos{cx + dx, cz + dz}
			for i, cv := range carvers {
				setLargeFeatureSeed(r, seed+int64(i), src.x, src.z)
				if cv.isStartChunk(r) {
					cv.carve(r, target, src, m)
				}
			}
		}
	}
}

// setLargeFeatureSeed は WorldgenRandom.setLargeFeatureSeed。
func setLargeFeatureSeed(r *rng.Legacy, seed int64, x, z int32) {
	r.SetSeed(seed)
	a := r.NextLong()
	b := r.NextLong()
	r.SetSeed(int64(x)*a ^ int64(z)*b ^ seed)
}
