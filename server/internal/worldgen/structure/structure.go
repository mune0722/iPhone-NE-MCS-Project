package structure

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
)

// Structure は structure/*.json(type ごとの findGenerationPoint を持つ)。
type Structure struct {
	Name   string
	Type   string
	Biomes string // バイオームタグ(#minecraft:has_structure/...)
	Step   string
	Adapt  string // terrain_adaptation(なければ none)
	Jigsaw *JigsawStructure
	Mesa   bool           // mineshaft の mine_shaft_type が mesa
	Raw    map[string]any // 構造物の JSON 全体(型ごとの設定を読むため)
}

var (
	structMu sync.Mutex
	structs  = map[string]*Structure{}
)

// GetStructure は名前("village_plains" や "minecraft:village_plains")の構造物。
func GetStructure(name string) (*Structure, error) {
	name = trimNS(name)
	structMu.Lock()
	defer structMu.Unlock()
	if s, ok := structs[name]; ok {
		return s, nil
	}
	raw, ok := data.Get("structure/" + name)
	if !ok {
		return nil, fmt.Errorf("構造物 %s がない", name)
	}
	var j struct {
		Type   string `json:"type"`
		Biomes string `json:"biomes"`
		Step   string `json:"step"`
		Adapt  string `json:"terrain_adaptation"`
		Mine   string `json:"mineshaft_type"`
	}
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, err
	}
	s := &Structure{Name: name, Type: trimNS(j.Type), Biomes: j.Biomes, Step: j.Step, Adapt: trimNS(j.Adapt)}
	s.Mesa = j.Mine == "mesa"
	_ = json.Unmarshal(raw, &s.Raw)
	if s.Type == "jigsaw" {
		js, err := parseJigsawStructure(name, raw)
		if err != nil {
			return nil, err
		}
		s.Jigsaw = js
	}
	structs[name] = s
	return s, nil
}

// biomeIn はバイオーム b(minecraft: 付きでも可)が構造物の biomes タグに入るか。
func (s *Structure) biomeIn(b string) bool {
	b = trimNS(b)
	for _, x := range BiomeTag(s.Biomes) {
		if x == b {
			return true
		}
	}
	return false
}

// Generate は Structure.generate(最初に有効な開始位置を探し、バイオームを確かめて StructureStart を作る)。
// 開始できなければ nil(StructureStart.INVALID_START)。
func (s *Structure) Generate(w World, seed int64, cx, cz int32) *Start {
	c := NewGenContext(w, seed, cx, cz, s.biomeIn)
	var px, py, pz int32
	var pieces []*Piece
	var ok bool
	switch {
	case s.Jigsaw != nil:
		px, py, pz, pieces, ok = s.Jigsaw.FindGenerationPoint(c)
	case s.Type == "mineshaft":
		px, py, pz, pieces = mineshaftStub(c, s.Mesa)
		ok = true
	case singlePieces[s.Type] != nil:
		px, py, pz, pieces, ok = scatteredGenerate(c, singlePieces[s.Type], s)
	default:
		panic("structure: " + s.Type + " は未対応")
	}
	if !ok {
		return nil
	}
	if !s.biomeIn(c.World.NoiseBiome(px>>2, py>>2, pz>>2)) {
		return nil
	}
	if len(pieces) == 0 {
		return nil
	}
	return &Start{Structure: s.Name, ChunkX: cx, ChunkZ: cz, Pieces: pieces}
}

// TerrainAdaptation は Structure.terrainAdaptation(none・bury・beard_thin・beard_box・encapsulate)。
func (s *Structure) TerrainAdaptation() string {
	if s.Jigsaw != nil && s.Jigsaw.Adaptation != "" {
		return trimNS(s.Jigsaw.Adaptation)
	}
	return s.Adapt
}
