// Package structure は構造物の配置(StructurePlacement / StructureSet)と生成のまとめ。
// バニラ 26.3 の RandomSpreadStructurePlacement・ConcentricRingsStructurePlacement・頻度の減らし方・除外区域・
// ChunkGeneratorStructureState(同心円の位置)に対応する。
package structure

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

//go:embed biometags.json.gz
var biomeTagsGz []byte

var (
	biomeTagsOnce sync.Once
	biomeTags     map[string][]string
)

// BiomeTag はバイオームタグ("#minecraft:has_structure/village_plains" でも "has_structure/village_plains" でもよい)に属するバイオーム名(昇順)。
func BiomeTag(name string) []string {
	biomeTagsOnce.Do(func() {
		r, err := gzip.NewReader(bytes.NewReader(biomeTagsGz))
		if err != nil {
			panic(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			panic(err)
		}
		if err := json.Unmarshal(b, &biomeTags); err != nil {
			panic(err)
		}
	})
	name = strings.TrimPrefix(strings.TrimPrefix(name, "#"), "minecraft:")
	v, ok := biomeTags[name]
	if !ok {
		panic("structure: 未知のバイオームタグ " + name)
	}
	return v
}

// 頻度の減らし方(FrequencyReductionMethod)。
const (
	ReduceDefault = iota
	ReduceLegacy1
	ReduceLegacy2
	ReduceLegacy3
)

// Placement は StructurePlacement(random_spread か concentric_rings)。
type Placement struct {
	Concentric bool

	// 共通(AbstractSpreadingStructurePlacement)
	LocateOffset [3]int32
	Method       int
	Frequency    float32
	Salt         int32
	ExclusionSet string // 除外区域の other_set(なければ "")
	ExclusionN   int32  // chunk_count

	// random_spread
	Spacing, Separation int32
	Triangular          bool

	// concentric_rings
	Distance, Spread, Count int32
	PreferredBiomes         string // バイオームタグ名
}

// Entry は StructureSet の構造物(重み付き)。
type Entry struct {
	Structure string // "village_plains" のように minecraft: なし
	Weight    int
}

// Set は StructureSet。
type Set struct {
	Name      string
	Placement Placement
	Structs   []Entry
}

var (
	setsOnce sync.Once
	sets     []*Set
	setsBy   map[string]*Set
)

// Sets は全 StructureSet(名前の昇順。バニラのレジストリの並びと同じ)。
func Sets() []*Set {
	setsOnce.Do(loadSets)
	return sets
}

// SetByName は名前("villages" や "minecraft:villages")から StructureSet を返す。
func SetByName(name string) *Set {
	setsOnce.Do(loadSets)
	return setsBy[strings.TrimPrefix(name, "minecraft:")]
}

func loadSets() {
	setsBy = map[string]*Set{}
	for _, k := range data.Keys() {
		if !strings.HasPrefix(k, "structure_set/") {
			continue
		}
		raw, _ := data.Get(k)
		var j struct {
			Placement struct {
				Type         string   `json:"type"`
				Salt         int32    `json:"salt"`
				Frequency    *float32 `json:"frequency"`
				Method       string   `json:"frequency_reduction_method"`
				LocateOffset []int32  `json:"locate_offset"`
				Exclusion    *struct {
					OtherSet   string `json:"other_set"`
					ChunkCount int32  `json:"chunk_count"`
				} `json:"exclusion_zone"`
				Spacing    int32  `json:"spacing"`
				Separation int32  `json:"separation"`
				SpreadType string `json:"spread_type"`
				Distance   int32  `json:"distance"`
				Spread     int32  `json:"spread"`
				Count      int32  `json:"count"`
				Preferred  string `json:"preferred_biomes"`
			} `json:"placement"`
			Structures []struct {
				Structure string `json:"structure"`
				Weight    int    `json:"weight"`
			} `json:"structures"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			panic(err)
		}
		p := j.Placement
		s := &Set{Name: strings.TrimPrefix(k, "structure_set/")}
		s.Placement = Placement{
			Concentric: p.Type == "minecraft:concentric_rings",
			Salt:       p.Salt, Frequency: 1, Spacing: p.Spacing, Separation: p.Separation,
			Triangular: p.SpreadType == "triangular",
			Distance:   p.Distance, Spread: p.Spread, Count: p.Count, PreferredBiomes: p.Preferred,
		}
		if p.Frequency != nil {
			s.Placement.Frequency = *p.Frequency
		}
		switch p.Method {
		case "legacy_type_1":
			s.Placement.Method = ReduceLegacy1
		case "legacy_type_2":
			s.Placement.Method = ReduceLegacy2
		case "legacy_type_3":
			s.Placement.Method = ReduceLegacy3
		}
		if len(p.LocateOffset) == 3 {
			copy(s.Placement.LocateOffset[:], p.LocateOffset)
		}
		if p.Exclusion != nil {
			s.Placement.ExclusionSet = strings.TrimPrefix(p.Exclusion.OtherSet, "minecraft:")
			s.Placement.ExclusionN = p.Exclusion.ChunkCount
		}
		for _, e := range j.Structures {
			s.Structs = append(s.Structs, Entry{strings.TrimPrefix(e.Structure, "minecraft:"), e.Weight})
		}
		sets = append(sets, s)
		setsBy[s.Name] = s
	}
	sort.Slice(sets, func(i, j int) bool { return sets[i].Name < sets[j].Name })
}

// setLargeFeatureWithSalt は WorldgenRandom.setLargeFeatureWithSalt(seed, x, z, salt)。
func setLargeFeatureWithSalt(r *rng.Legacy, seed int64, x, z, salt int32) {
	r.SetSeed(int64(x)*341873128712 + int64(z)*132897987541 + seed + int64(salt))
}

// setLargeFeatureSeed は WorldgenRandom.setLargeFeatureSeed(seed, x, z)。
func setLargeFeatureSeed(r *rng.Legacy, seed int64, x, z int32) {
	r.SetSeed(seed)
	a := r.NextLong()
	b := r.NextLong()
	r.SetSeed(int64(x)*a ^ int64(z)*b ^ seed)
}

func floorDiv(a, b int32) int32 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// PotentialChunk は RandomSpreadStructurePlacement.getPotentialStructureChunk(seed, chunkX, chunkZ)。
// (chunkX, chunkZ) を含むグリッドの候補チャンク。
func (p *Placement) PotentialChunk(seed int64, chunkX, chunkZ int32) (int32, int32) {
	gx := floorDiv(chunkX, p.Spacing)
	gz := floorDiv(chunkZ, p.Spacing)
	r := rng.NewLegacy(0)
	setLargeFeatureWithSalt(r, seed, gx, gz, p.Salt)
	lim := p.Spacing - p.Separation
	eval := func() int32 {
		if p.Triangular {
			return (r.NextIntN(lim) + r.NextIntN(lim)) / 2
		}
		return r.NextIntN(lim)
	}
	dx := eval()
	dz := eval()
	return gx*p.Spacing + dx, gz*p.Spacing + dz
}

// shouldGenerate は FrequencyReductionMethod.shouldGenerate(seed, salt, x, z, frequency)。
func (p *Placement) shouldGenerate(seed int64, x, z int32) bool {
	r := rng.NewLegacy(0)
	switch p.Method {
	case ReduceLegacy1:
		sx, sz := x>>4, z>>4
		r.SetSeed(int64(sx^(sz<<4)) ^ seed)
		r.NextInt()
		return r.NextIntN(int32(float32(1)/p.Frequency)) == 0
	case ReduceLegacy2:
		setLargeFeatureWithSalt(r, seed, x, z, 10387320)
		return r.NextFloat() < p.Frequency
	case ReduceLegacy3:
		setLargeFeatureSeed(r, seed, x, z)
		return r.NextDouble() < float64(p.Frequency)
	}
	setLargeFeatureWithSalt(r, seed, x, z, p.Salt)
	return r.NextFloat() < p.Frequency
}

// BiomeSampler はクォート座標のノイズバイオーム名を返す(気候から直接)。
type BiomeSampler func(qx, qy, qz int32) string

// State は ChunkGeneratorStructureState(シードごと)。
type State struct {
	Seed  int64
	Biome BiomeSampler

	mu    sync.Mutex
	rings map[string][][2]int32
}

func NewState(seed int64, biome BiomeSampler) *State {
	return &State{Seed: seed, Biome: biome, rings: map[string][][2]int32{}}
}

// IsStructureChunk は AbstractSpreadingStructurePlacement.isStructureChunk(state, x, z)。
func (s *State) IsStructureChunk(set *Set, x, z int32) bool {
	p := &set.Placement
	if !s.isPlacementChunk(set, x, z) {
		return false
	}
	if p.Frequency < 1 && !p.shouldGenerate(s.Seed, x, z) {
		return false
	}
	if p.ExclusionSet != "" {
		other := SetByName(p.ExclusionSet)
		if s.hasStructureChunkInRange(other, x, z, p.ExclusionN) {
			return false
		}
	}
	return true
}

func (s *State) hasStructureChunkInRange(set *Set, cx, cz, rg int32) bool {
	for x := cx - rg; x <= cx+rg; x++ {
		for z := cz - rg; z <= cz+rg; z++ {
			if s.IsStructureChunk(set, x, z) {
				return true
			}
		}
	}
	return false
}

func (s *State) isPlacementChunk(set *Set, x, z int32) bool {
	p := &set.Placement
	if p.Concentric {
		for _, c := range s.Rings(set) {
			if c[0] == x && c[1] == z {
				return true
			}
		}
		return false
	}
	px, pz := p.PotentialChunk(s.Seed, x, z)
	return px == x && pz == z
}

// Rings は同心円の配置(要塞)のチャンク位置。ChunkGeneratorStructureState.generateRingPositions。
func (s *State) Rings(set *Set) [][2]int32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.rings[set.Name]; ok {
		return r
	}
	p := &set.Placement
	var out [][2]int32
	if p.Count != 0 {
		preferred := map[string]bool{}
		for _, b := range BiomeTag(p.PreferredBiomes) {
			preferred[b] = true
		}
		dist, count, spread := p.Distance, p.Count, p.Spread
		r := rng.NewLegacy(s.Seed)
		angle := mul64(mul64(r.NextDouble(), math.Pi), 2)
		ring, j := int32(0), int32(0)
		for i := int32(0); i < count; i++ {
			d := float64(4*dist+dist*ring*6) + mul64(r.NextDouble()-0.5, float64(dist)*2.5)
			cx := int32(javaRound(mul64(rng.StrictCos(angle), d)))
			cz := int32(javaRound(mul64(rng.StrictSin(angle), d)))
			sub := r.Fork().(*rng.Legacy)
			out = append(out, s.findStrongholdChunk(cx, cz, preferred, sub))
			angle += math.Pi * 2 / float64(spread)
			j++
			if j == spread {
				ring++
				j = 0
				spread += 2 * spread / (ring + 1)
				spread = min(spread, count-i)
				angle += mul64(mul64(r.NextDouble(), math.Pi), 2)
			}
		}
	}
	s.rings[set.Name] = out
	return out
}

// mul64 は積和(FMA)にまとめられないよう、積を必ず丸める(arm64 対策)。
//
//go:noinline
func mul64(a, b float64) float64 { return a * b }

func javaRound(x float64) int64 { return int64(math.Floor(x + 0.5)) }

// findStrongholdChunk は lambda$generateRingPositions$0。
// ブロック座標 (cx*16+8, 0, cz*16+8) の周り 112 ブロックで、好みのバイオームを BiomeSource.findBiomeHorizontal(貯水池抽選)で探す。
func (s *State) findStrongholdChunk(cx, cz int32, preferred map[string]bool, r *rng.Legacy) [2]int32 {
	if pos, ok := FindBiomeHorizontal(s.Biome, cx*16+8, 0, cz*16+8, 112, 1, func(b string) bool { return preferred[strings.TrimPrefix(b, "minecraft:")] }, r, false); ok {
		return [2]int32{pos[0] >> 4, pos[1] >> 4}
	}
	return [2]int32{cx, cz}
}

// FindBiomeHorizontal は BiomeSource.findBiomeHorizontal(x, y, z, radius, interval, predicate, random, onlyClosest)。
// 戻り値はブロック座標の (x, z)。
func FindBiomeHorizontal(biome BiomeSampler, x, y, z, radius, interval int32, pred func(string) bool, r *rng.Legacy, closest bool) ([2]int32, bool) {
	qx, qz, qr, qy := x>>2, z>>2, radius>>2, y>>2
	var best [2]int32
	have := false
	n := int32(0)
	start := qr
	if closest {
		start = 0
	}
	for rr := start; rr <= qr; rr += interval {
		for dz := -rr; dz <= rr; dz += interval {
			zEdge := dz == rr || -dz == rr
			for dx := -rr; dx <= rr; dx += interval {
				if closest {
					xEdge := dx == rr || -dx == rr
					if !xEdge && !zEdge {
						continue
					}
				}
				ax, az := qx+dx, qz+dz
				if pred(biome(ax, qy, az)) {
					if !have || r.NextIntN(n+1) == 0 {
						pos := [2]int32{ax << 2, az << 2}
						if closest {
							return pos, true
						}
						best, have = pos, true
					}
					n++
				}
			}
		}
	}
	return best, have
}
