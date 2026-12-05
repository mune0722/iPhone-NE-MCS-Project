// Package surface はバニラ 26.3 の地表の材質の段階(MaterialSystem.buildSurface)を、
// ブロック状態の単位でビット一致するよう移植する。
//
// 入力は terrain.Fill の結果(空気/石/水/溶岩)とバイオーム、出力はブロック状態の番号。
// 材質の規則(material_rule / material_condition)はデータ(JSON)から読み、
// bandlands・鉱脈・氷山・浸食された悪地の柱はバニラ同様にコードで持つ。
// 対象はオーバーワールド(noise_settings/overworld)だけ。
package surface

import (
	"encoding/json"
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/density"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/noise"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
)

// BiomeFunc はクォート座標のノイズバイオーム名(namespace の有無は問わない)。
type BiomeFunc func(qx, qy, qz int32) string

// Chunk は地表の段階を終えたチャンク。
type Chunk struct {
	CX, CZ int32
	// States は [(y-MinY)*256 + z*16 + x] のブロック状態番号(blockstate.States の添字)。
	States []uint16
	// Surface は WORLD_SURFACE_WG の「最初の空きブロックの y」(z*16+x の順)。バニラの getHeight は Surface-1。
	Surface [256]int32
	// PostProcess は後処理に回すブロックの States 添字(noise 段階の予約 + 地表で置いた流体)。
	PostProcess []int32
}

// System は 1 つのシードの地表の段階。内部に状態を持つので 1 つの goroutine だけで使う。
type System struct {
	comp *density.Compiler
	seed int64
	hash int64 // BiomeManager.obfuscateSeed

	minY, height, seaLevel int32
	maxY                   int32

	rule         rule
	chunkSurface density.Sampler
	random       rng.Positional

	surfaceN, secondaryN                             noise.Getter
	clayOffsetN                                      noise.Getter
	badlandsSurfaceN, badlandsPillarN, badlandsRoofN noise.Getter
	icebergSurfaceN, icebergPillarN, icebergRoofN    noise.Getter
	bands                                            [192]uint16

	// 状態の分類(blockstate.States の添字ごと)。
	isAir, hasFluid, isStoneBlock, isWaterBlock []bool
	isBedrock, isGrassOrMycelium, isDirt        []bool
	airID, stoneID, waterID, lavaID             uint16
	snowBlock, packedIce                        uint16
	frozenTemp                                  *frozenTemp

	// バイオーム。
	biomeIDs        map[string]int32
	biomeNames      []string
	erodedID        int32
	frozenOcean     int32
	deepFrozenOcean int32
	baseTemp        map[int32]float32

	// Build 中の状態。
	cx, cz    int32
	biomeFn   BiomeFunc
	qcache    []int16
	curStates []uint16
}

// New は comp(terrain.Generator.Compiler と同じ RandomState)から地表の段階を作る。
func New(comp *density.Compiler, seed int64) *System {
	raw, ok := data.Get("noise_settings/overworld")
	if !ok {
		panic("surface: noise_settings/overworld がない")
	}
	var ns struct {
		Noise struct {
			MinY   int32 `json:"min_y"`
			Height int32 `json:"height"`
		} `json:"noise"`
		SeaLevel     int32                      `json:"sea_level"`
		DefaultBlock string                     `json:"default_block"`
		MaterialRule json.RawMessage            `json:"material_rule"`
		Router       map[string]json.RawMessage `json:"noise_router"`
	}
	if err := json.Unmarshal(raw, &ns); err != nil {
		panic(err)
	}
	if ns.DefaultBlock != "minecraft:stone" {
		panic("surface: default_block " + ns.DefaultBlock + " は未対応")
	}
	s := &System{
		comp: comp, seed: seed, hash: ObfuscateSeed(seed),
		minY: ns.Noise.MinY, height: ns.Noise.Height, seaLevel: ns.SeaLevel,
		random:   comp.Random(),
		biomeIDs: map[string]int32{},
		baseTemp: map[int32]float32{},
	}
	s.maxY = s.minY + s.height - 1
	n := len(blockstate.States)
	s.isAir, s.hasFluid = make([]bool, n), make([]bool, n)
	s.isStoneBlock, s.isWaterBlock = make([]bool, n), make([]bool, n)
	s.isBedrock, s.isGrassOrMycelium, s.isDirt = make([]bool, n), make([]bool, n), make([]bool, n)
	for i := range blockstate.States {
		st := &blockstate.States[i]
		s.isAir[i] = st.Air
		s.hasFluid[i] = st.Fluid != nil
		s.isStoneBlock[i] = st.Block == "minecraft:stone"
		s.isWaterBlock[i] = st.Block == "minecraft:water"
		s.isBedrock[i] = st.Block == "minecraft:bedrock" // BlockTags.UNCARVABLE(データは bedrock だけ)
		s.isGrassOrMycelium[i] = st.Block == "minecraft:grass_block" || st.Block == "minecraft:mycelium"
		s.isDirt[i] = st.Block == "minecraft:dirt"
	}
	s.airID = s.state("minecraft:air")
	s.stoneID = s.state("minecraft:stone")
	s.waterID = s.state("minecraft:water")
	s.lavaID = s.state("minecraft:lava")
	s.snowBlock = s.state("minecraft:snow_block")
	s.packedIce = s.state("minecraft:packed_ice")
	s.erodedID = s.biomeIntern("eroded_badlands")
	s.frozenOcean = s.biomeIntern("frozen_ocean")
	s.deepFrozenOcean = s.biomeIntern("deep_frozen_ocean")

	s.surfaceN = comp.Noise("minecraft:surface")
	s.secondaryN = comp.Noise("minecraft:surface_secondary")
	s.clayOffsetN = comp.Noise("minecraft:clay_bands_offset")
	s.badlandsSurfaceN = comp.Noise("minecraft:badlands_surface")
	s.badlandsPillarN = comp.Noise("minecraft:badlands_pillar")
	s.badlandsRoofN = comp.Noise("minecraft:badlands_pillar_roof")
	s.icebergSurfaceN = comp.Noise("minecraft:iceberg_surface")
	s.icebergPillarN = comp.Noise("minecraft:iceberg_pillar")
	s.icebergRoofN = comp.Noise("minecraft:iceberg_pillar_roof")

	var cs string
	json.Unmarshal(ns.Router["chunk_surface_level"], &cs)
	s.chunkSurface = comp.Ref(cs)
	s.generateBands(s.random.FromHashOf("minecraft:clay_bands"))

	cp := &compiler{s: s, rules: map[string]rule{}, conds: map[string]cond{}}
	s.rule = cp.rule(ns.MaterialRule)
	return s
}

func (s *System) biomeIntern(name string) int32 {
	name = stripNS(name)
	if id, ok := s.biomeIDs[name]; ok {
		return id
	}
	id := int32(len(s.biomeNames))
	s.biomeIDs[name] = id
	s.biomeNames = append(s.biomeNames, name)
	return id
}

// generateBands は MaterialSystem.generateBands。
func (s *System) generateBands(r rng.Source) {
	terracotta := s.state("minecraft:terracotta")
	for i := range s.bands {
		s.bands[i] = terracotta
	}
	orange := s.state("minecraft:orange_terracotta")
	for i := int32(0); i < 192; {
		i += r.NextIntN(5) + 1
		if i < 192 {
			s.bands[i] = orange
		}
		i++
	}
	makeBands := func(base int32, st uint16) {
		n := r.NextIntN(10) + 6 // nextIntBetweenInclusive(6, 15)
		for i := int32(0); i < n; i++ {
			l := base + r.NextIntN(3)
			start := r.NextIntN(192)
			for j := int32(0); start+j < 192 && j < l; j++ {
				s.bands[start+j] = st
			}
		}
	}
	makeBands(1, s.state("minecraft:yellow_terracotta"))
	makeBands(2, s.state("minecraft:brown_terracotta"))
	makeBands(1, s.state("minecraft:red_terracotta"))
	white, lightGray := s.state("minecraft:white_terracotta"), s.state("minecraft:light_gray_terracotta")
	n := r.NextIntN(7) + 9 // nextIntBetweenInclusive(9, 15)
	for i, start := int32(0), int32(0); i < n && start < 192; {
		s.bands[start] = white
		if start-1 > 0 && r.NextBoolean() {
			s.bands[start-1] = lightGray
		}
		if start+1 < 192 && r.NextBoolean() {
			s.bands[start+1] = lightGray
		}
		i++
		start += r.NextIntN(16) + 4
	}
}

// band は MaterialSystem.getBand。
func (s *System) band(x, y, z int32) uint16 {
	off := float32(s.clayOffsetN.Get(float64(x), 0, float64(z))) * 4.0
	r := int32(math.Floor(float64(off) + 0.5)) // Math.round(float)
	return s.bands[(y+r+192)%192]
}

func (s *System) surfaceDepth(x, z int32) int32 {
	v := float64(s.surfaceN.Get(float64(x), 0, float64(z)))
	return int32(v*2.75 + 3.0 + s.random.At(x, 0, z).NextDouble()*0.25)
}

func (s *System) surfaceSecondaryAt(x, z int32) float64 {
	return float64(s.secondaryN.Get(float64(x), 0, float64(z)))
}

// biomeAt は BiomeManager.getBiome(x, y, z)(シード由来の揺らぎ付きのズーム)。結果はバイオームの番号。
func (s *System) biomeAt(x, y, z int32) int32 {
	qx, qy, qz := zoomQuart(s.hash, x, y, z)
	if qy < s.minY>>2 {
		qy = s.minY >> 2 // ChunkAccess.getNoiseBiome の y のクランプ
	} else if m := (s.minY+s.height)>>2 - 1; qy > m {
		qy = m
	}
	lx, lz, ly := qx-(s.cx*4-1), qz-(s.cz*4-1), qy-(s.minY>>2)
	idx := (ly*6+lz)*6 + lx
	if lx >= 0 && lx < 6 && lz >= 0 && lz < 6 {
		if v := s.qcache[idx]; v >= 0 {
			return int32(v)
		}
	}
	id := s.biomeIntern(s.biomeFn(qx, qy, qz))
	if lx >= 0 && lx < 6 && lz >= 0 && lz < 6 {
		s.qcache[idx] = int16(id)
	}
	return id
}

// ---- Build ----

// heights は WORLD_SURFACE_WG の再現(最初の空きブロックの y)。
type build struct {
	s      *System
	states []uint16
	first  [256]int32
	post   []int32
}

func (b *build) get(lx, lz int, y int32) uint16 {
	if y < b.s.minY || y > b.s.maxY {
		return b.s.airID // VOID_AIR
	}
	return b.states[int(y-b.s.minY)*256+lz*16+lx]
}

// set は BlockColumn.setBlock(範囲内だけ。ProtoChunk.setBlockState と高さ地図の更新、流体の後処理予約)。
func (b *build) set(lx, lz int, y int32, st uint16) {
	s := b.s
	if y < s.minY || y > s.maxY {
		return
	}
	b.put(lx, lz, y, st)
	if s.hasFluid[st] {
		b.post = append(b.post, int32(int(y-s.minY)*256+lz*16+lx))
	}
}

// put は ProtoChunk.setBlockState(状態の書き込みと WORLD_SURFACE_WG の更新だけ。後処理の予約はしない)。
func (b *build) put(lx, lz int, y int32, st uint16) {
	s := b.s
	idx := int(y-s.minY)*256 + lz*16 + lx
	b.states[idx] = st
	c := lz*16 + lx
	f := b.first[c]
	air := s.isAir[st]
	if y > f-2 { // Heightmap.update: y <= first-2 は変えない
		if !air {
			if y >= f {
				b.first[c] = y + 1
			}
		} else if f-1 == y {
			nf := s.minY
			for k := y - 1; k >= s.minY; k-- {
				if !s.isAir[b.states[int(k-s.minY)*256+c]] {
					nf = k + 1
					break
				}
			}
			b.first[c] = nf
		}
	}
}

func (s *System) isStone(st uint16) bool { return !s.isAir[st] && !s.hasFluid[st] }

// Build は terrain.Fill の結果に地表の段階をかける(biomeFn はノイズバイオーム)。
func (s *System) Build(tc *terrain.Chunk, biomeFn BiomeFunc) *Chunk {
	s.cx, s.cz, s.biomeFn = tc.CX, tc.CZ, biomeFn
	need := 6 * 6 * int((s.height>>2)+2)
	if cap(s.qcache) < need {
		s.qcache = make([]int16, need)
	}
	s.qcache = s.qcache[:need]
	for i := range s.qcache {
		s.qcache[i] = -1
	}
	minX, minZ := tc.CX*16, tc.CZ*16

	b := &build{s: s, states: make([]uint16, len(tc.Blocks))}
	conv := [4]uint16{s.airID, s.stoneID, s.waterID, s.lavaID}
	for i, v := range tc.Blocks {
		b.states[i] = conv[v]
	}
	for c := 0; c < 256; c++ {
		f := s.minY
		for y := s.maxY; y >= s.minY; y-- {
			if !s.isAir[b.states[int(y-s.minY)*256+c]] {
				f = y + 1
				break
			}
		}
		b.first[c] = f
	}
	b.post = append(b.post, tc.Scheduled...)

	s.comp.BeginVolume(minX, s.minY, minZ, 16, s.height, 16)
	defer s.comp.EndVolume()

	c := &ctx{s: s}
	for lx := 0; lx < 16; lx++ {
		for lz := 0; lz < 16; lz++ {
			x, z := minX+int32(lx), minZ+int32(lz)
			col := lz*16 + lx
			h0 := b.first[col]
			biome := s.biomeAt(x, h0, z)
			if biome == s.erodedID {
				s.erodedBadlands(b, lx, lz, x, z, h0)
			}
			h := b.first[col]
			gx := b.first[lz*16+min(lx+1, 15)] - b.first[lz*16+max(lx-1, 0)]
			gz := b.first[min(lz+1, 15)*16+lx] - b.first[max(lz-1, 0)*16+lx]
			c.updateXZ(x, z, gx, gz)

			stoneAbove, water, stoneBelow := int32(0), int32(noWater), int32(math.MaxInt32)
			for y := h; y >= s.minY; y-- {
				st := b.get(lx, lz, y)
				if s.isAir[st] {
					stoneAbove, water = 0, noWater
					continue
				}
				if s.hasFluid[st] {
					if water == noWater {
						water = y + 1
					}
					continue
				}
				if stoneBelow >= y {
					stoneBelow = math.MinInt32 >> 1 // WAY_BELOW_MIN_Y(下の走査は必ず minY-1 で止まる)
					for k := y - 1; k >= s.minY-1; k-- {
						if !s.isStone(b.get(lx, lz, k)) {
							stoneBelow = k + 1
							break
						}
					}
				}
				stoneAbove++
				c.updateY(stoneAbove, y-stoneBelow+1, water, y)
				if y >= s.minY && y <= s.maxY {
					if ns, ok := s.rule(c); ok {
						b.set(lx, lz, y, ns)
					}
				}
			}
			if biome == s.frozenOcean || biome == s.deepFrozenOcean {
				s.frozenOceanExt(b, c.getMinSurfaceLevel(), biome, lx, lz, x, z, h0)
			}
		}
	}
	out := &Chunk{CX: tc.CX, CZ: tc.CZ, States: b.states, Surface: b.first, PostProcess: b.post}
	return out
}

// erodedBadlands は MaterialSystem.erodedBadlandsExtension。
func (s *System) erodedBadlands(b *build, lx, lz int, x, z, h int32) {
	v8 := math.Min(math.Abs(float64(s.badlandsSurfaceN.Get(float64(x), 0, float64(z)))*8.25),
		float64(s.badlandsPillarN.Get(float64(x)*0.2, 0, float64(z)*0.2)*15.0))
	if v8 <= 0 {
		return
	}
	v14 := math.Abs(float64(s.badlandsRoofN.Get(float64(x)*0.75, 0, float64(z)*0.75)) * 1.5)
	v16 := 64.0 + math.Min(v8*v8*2.5, math.Ceil(v14*50.0)+24.0)
	top := jfloor(v16)
	if h > top {
		return
	}
	for y := top; y >= s.minY; y-- {
		st := b.get(lx, lz, y)
		if s.isStoneBlock[st] {
			break
		}
		if s.isWaterBlock[st] {
			return
		}
	}
	for y := top; y >= s.minY; y-- {
		if !s.isAir[b.get(lx, lz, y)] {
			break
		}
		b.set(lx, lz, y, s.stoneID)
	}
}

// frozenOceanExt は MaterialSystem.frozenOceanExtension。
func (s *System) frozenOceanExt(b *build, minSurface int32, biome int32, lx, lz int, x, z, h int32) {
	v10 := math.Min(math.Abs(float64(s.icebergSurfaceN.Get(float64(x), 0, float64(z)))*8.25),
		float64(s.icebergPillarN.Get(float64(x)*1.28, 0, float64(z)*1.28)*15.0))
	if v10 <= 1.8 {
		return
	}
	v18 := math.Abs(float64(s.icebergRoofN.Get(float64(x)*1.17, 0, float64(z)*1.17)) * 1.5)
	v20 := math.Min(v10*v10*1.2, math.Ceil(v18*40.0)+14.0)
	if s.meltsIceberg(biome, x, z) {
		v20 -= 2.0
	}
	if v20 <= 2.0 {
		return
	}
	sea := float64(s.seaLevel)
	v12 := sea - v20 - 7.0
	v20 += sea
	v22 := v20
	r := s.random.At(x, 0, z)
	v25 := 2 + r.NextIntN(4)
	v26 := s.seaLevel + 18 + r.NextIntN(10)
	counter := int32(0)
	top := max(h, int32(v22)+1)
	for y := top; y >= minSurface; y-- {
		st := b.get(lx, lz, y)
		place := false
		if s.isAir[st] && y < int32(v22) && r.NextDouble() > 0.01 {
			place = true
		} else if s.isWaterBlock[st] && y > int32(v12) && y < s.seaLevel && r.NextDouble() > 0.15 {
			place = true
		}
		if place {
			if counter <= v25 && y > v26 {
				b.set(lx, lz, y, s.snowBlock)
				counter++
			} else {
				b.set(lx, lz, y, s.packedIce)
			}
		}
	}
}
