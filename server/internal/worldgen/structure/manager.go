package structure

import (
	"encoding/json"
	"sort"
	"strings"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
)

// stepNames は GenerationStep.Decoration の序数(JSON の step の名前)。
var stepOrdinal = map[string]int{
	"raw_generation": 0, "lakes": 1, "local_modifications": 2, "underground_structures": 3, "surface_structures": 4,
	"strongholds": 5, "underground_ores": 6, "underground_decoration": 7, "fluid_springs": 8, "vegetal_decoration": 9, "top_layer_modification": 10,
}

var (
	stepOnce   sync.Once
	stepStruct [11][]string // 段階ごとの構造物名(レジストリ順 = 名前の昇順。未実装のものも含む。添字が地物の seed になる)
)

func loadSteps() {
	var names []string
	for _, k := range data.Keys() {
		if strings.HasPrefix(k, "structure/") {
			names = append(names, strings.TrimPrefix(k, "structure/"))
		}
	}
	sort.Strings(names)
	for _, n := range names {
		raw, _ := data.Get("structure/" + n)
		var d struct {
			Step string `json:"step"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			panic(err)
		}
		i, ok := stepOrdinal[d.Step]
		if !ok {
			panic("structure: 知らない step " + d.Step)
		}
		stepStruct[i] = append(stepStruct[i], n)
	}
}

// Manager は構造物の開始(STRUCTURE_STARTS)と参照(STRUCTURE_REFERENCES)を持ち、地物の段階で構造物を置く。
type Manager struct {
	mu     sync.Mutex
	state  *State
	world  World
	starts map[[2]int32]map[string]*Start
}

// NewManager は seed の世界の構造物を管理する。
func NewManager(seed int64, w World, biome BiomeSampler) *Manager {
	return &Manager{state: NewState(seed, biome), world: w, starts: map[[2]int32]map[string]*Start{}}
}

// StartsAt はチャンク (cx, cz) で始まる構造物の開始(STRUCTURE_STARTS)。
func (m *Manager) StartsAt(cx, cz int32) map[string]*Start {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.startsAt(cx, cz)
}

func (m *Manager) startsAt(cx, cz int32) map[string]*Start {
	k := [2]int32{cx, cz}
	if s, ok := m.starts[k]; ok {
		return s
	}
	s := m.state.CreateStarts(m.world, cx, cz)
	m.starts[k] = s
	return s
}

// Referencing は ChunkGenerator.createReferences を通したあとの startsForStructure(チャンク (cx, cz) に含まれる開始)を
// 構造物名ごとに返す。半径 8 のチャンクで始まる開始のうち、ボックスがこのチャンクに掛かるもの。
func (m *Manager) Referencing(cx, cz int32) map[string][]*Start {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string][]*Start{}
	for dx := int32(-8); dx <= 8; dx++ {
		for dz := int32(-8); dz <= 8; dz++ {
			for name, st := range m.startsAt(cx+dx, cz+dz) {
				if st.BBox().IntersectsXZ(cx*16, cz*16, cx*16+15, cz*16+15) {
					out[name] = append(out[name], st)
				}
			}
		}
	}
	// バニラの参照は LongOpenHashSet。startsForStructure はその反復順に返す。
	for name, list := range out {
		if len(list) < 2 {
			continue
		}
		keys := make([]int64, len(list))
		byKey := map[int64]*Start{}
		for i, st := range list {
			k := int64(uint32(st.ChunkX)) | int64(uint32(st.ChunkZ))<<32
			keys[i] = k
			byKey[k] = st
		}
		ord := longOpenHashOrder(keys)
		sorted := make([]*Start, 0, len(ord))
		for _, k := range ord {
			sorted = append(sorted, byKey[k])
		}
		out[name] = sorted
	}
	return out
}

// StepHook は feature.Options.StepHook(applyBiomeDecoration の「段階ごとにまず構造物を置く」部分)。
func (m *Manager) StepHook() func(reg *feature.Region, rnd *feature.WGRandom, decSeed int64, step int) {
	return func(reg *feature.Region, rnd *feature.WGRandom, decSeed int64, step int) {
		stepOnce.Do(loadSteps)
		if step >= len(stepStruct) || len(stepStruct[step]) == 0 {
			return
		}
		var refs map[string][]*Start
		wb := BBox{reg.CX * 16, -63, reg.CZ * 16, reg.CX*16 + 15, 319, reg.CZ*16 + 15} // getWritableArea
		for i, name := range stepStruct[step] {
			if refs == nil {
				refs = m.Referencing(reg.CX, reg.CZ)
			}
			list := refs[name]
			if len(list) == 0 {
				continue
			}
			rnd.SetFeatureSeed(decSeed, int32(i), int32(step))
			for _, st := range list {
				st.PlaceInChunk(reg, rnd, wb, reg.CX, reg.CZ)
			}
		}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// ChunkNBT はチャンク (cx, cz) の保存用の structures タグ(starts: このチャンクで始まる開始、References: このチャンクに掛かる開始の
// チャンク位置の ChunkPos.pack の一覧)。
func (m *Manager) ChunkNBT(cx, cz int32) map[string]any {
	starts := map[string]any{}
	for name, st := range m.StartsAt(cx, cz) {
		starts["minecraft:"+name] = st.NBT()
	}
	refs := map[string]any{}
	for name, list := range m.Referencing(cx, cz) {
		l := make([]int64, 0, len(list))
		for _, st := range list {
			l = append(l, int64(uint32(st.ChunkX))|int64(uint32(st.ChunkZ))<<32)
		}
		refs["minecraft:"+name] = l
	}
	return map[string]any{"starts": starts, "References": refs}
}
