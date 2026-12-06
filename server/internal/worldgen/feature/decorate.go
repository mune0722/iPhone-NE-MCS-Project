package feature

import (
	"encoding/json"
	"sort"
	"strings"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/biome"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
)

var (
	orderOnce sync.Once
	steps     [][]string            // ステップごとの地物の並び(FeatureSorter.buildFeaturesPerStep)
	stepIndex []map[string]int32    // ステップごとの 地物名 → ステップ内の添字
	possible  map[string]bool       // possibleBiomes
	biomeFeat map[string][][]string // バイオーム名 → ステップごとの地物名
	hasFeat   map[string]map[string]bool
	orderMu   sync.Mutex
)

func loadOrder() {
	list := biome.OverworldPossible()
	steps = SortSteps(list)
	stepIndex = make([]map[string]int32, len(steps))
	for s, fs := range steps {
		stepIndex[s] = map[string]int32{}
		for i, f := range fs {
			stepIndex[s][ns(f)] = int32(i)
		}
	}
	possible = map[string]bool{}
	biomeFeat = map[string][][]string{}
	hasFeat = map[string]map[string]bool{}
	for _, b := range list {
		possible[ns(b)] = true
		fs := BiomeFeatures(b)
		out := make([][]string, len(fs))
		set := map[string]bool{}
		for s, l := range fs {
			for _, f := range l {
				out[s] = append(out[s], ns(f))
				set[ns(f)] = true
			}
		}
		biomeFeat[ns(b)] = out
		hasFeat[ns(b)] = set
	}
}

// BiomeHasFeature は BiomeGenerationSettings.hasFeature(biome は名前、feature は placed_feature の名前)。
func BiomeHasFeature(biomeName, feature string) bool {
	orderOnce.Do(loadOrder)
	return hasFeat[ns(biomeName)][ns(feature)]
}

var _ = json.Marshal
var _ = data.Get

// Options は装飾の細かい指定。
type Options struct {
	// Enabled が nil でなければ、true を返す placed_feature(minecraft: なしの名前)だけを実行する。
	// 乱数は地物ごとに seed を張り直すので、他の地物を飛ばしても影響しない。
	Enabled func(name string) bool
	// StepHook が nil でなければ、各生成段階(GenerationStep.Decoration)の地物より前に呼ぶ。
	// バニラの applyBiomeDecoration が段階ごとに先に構造物を置くのに対応する(構造物側が自前で乱数の seed を張る)。
	StepHook func(reg *Region, rnd *WGRandom, decSeed int64, step int)
}

// Decorate は ChunkGenerator.applyBiomeDecoration(構造物なし)。中心 (cx, cz) のチャンクに地物を置く。
// 未対応の地物(ErrUnsupported)は実行せず、名前を skipped で返す(バニラと一致した結果とは言えない)。
func (w *World) Decorate(cx, cz int32, opt Options) (skipped []string) {
	orderOnce.Do(loadOrder)
	reg := w.Region(cx, cz)
	rnd := NewWGRandom(0)
	originX, originZ := cx*16, cz*16
	decSeed := rnd.SetDecorationSeed(w.src.Seed(), originX, originZ)

	// 周囲 3×3 の全区画の保存バイオーム ∩ possibleBiomes
	set := map[string]bool{}
	for dx := int32(-1); dx <= 1; dx++ {
		for dz := int32(-1); dz <= 1; dz++ {
			b := w.src.Biomes(cx+dx, cz+dz)
			for s := range b {
				for _, n := range b[s] {
					if possible[ns(n)] {
						set[ns(n)] = true
					}
				}
			}
		}
	}
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)

	pl := &placer{reg: reg}
	origin := Pos{originX, MinY, originZ}
	seen := map[string]bool{}
	// GenerationStep.Decoration は 11 段階(地物の段階が少なくても構造物の段階は回す)
	for s := 0; s < max(len(steps), 11); s++ {
		if opt.StepHook != nil {
			opt.StepHook(reg, rnd, decSeed, s)
		}
		if s >= len(steps) {
			continue
		}
		var idxs []int32
		have := map[int32]bool{}
		for _, b := range names {
			fs := biomeFeat[b]
			if s >= len(fs) {
				continue
			}
			for _, f := range fs[s] {
				i := stepIndex[s][f]
				if !have[i] {
					have[i] = true
					idxs = append(idxs, i)
				}
			}
		}
		sort.Slice(idxs, func(a, b int) bool { return idxs[a] < idxs[b] })
		for _, i := range idxs {
			name := ns(steps[s][i])
			rnd.SetFeatureSeed(decSeed, i, int32(s))
			if opt.Enabled != nil && !opt.Enabled(name) {
				continue
			}
			pf, err := LoadPlaced(name)
			if err != nil {
				if _, ok := err.(ErrUnsupported); ok {
					if !seen[name] {
						seen[name] = true
						skipped = append(skipped, name)
					}
					continue
				}
				panic(err)
			}
			pl.place(pf, rnd, origin, true)
		}
	}
	return skipped
}

var _ = strings.TrimSpace

// PlaceNamed は PlacedFeature.place(level, generator, random, pos)(バイオーム検査なし)。構造物の feature_pool_element が使う。
// 未対応の地物は false を返す。
func (r *Region) PlaceNamed(name string, rnd Random, x, y, z int32) bool {
	pf, err := LoadPlaced(ns(name))
	if err != nil {
		if _, ok := err.(ErrUnsupported); ok {
			return false
		}
		panic(err)
	}
	pl := &placer{reg: r}
	return pl.place(pf, rnd, Pos{x, y, z}, false)
}
