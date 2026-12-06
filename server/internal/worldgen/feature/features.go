package feature

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

func init() {
	featureTypes["random_selector"] = parseRandomSelector
	featureTypes["simple_random_selector"] = parseSimpleRandomSelector
	featureTypes["weighted_random_selector"] = parseWeightedRandomSelector
	featureTypes["random_boolean_selector"] = parseRandomBooleanSelector
	featureTypes["sequence"] = parseSequence
	featureTypes["overlay"] = parseOverlay
	featureTypes["spring_feature"] = parseSpring
	featureTypes["simple_block"] = parseSimpleBlock
}

// loadPlacedRef は PlacedFeature の参照(名前)か、直接書かれた {"feature":..., "placement":[...]}。
func loadPlacedRef(v any) *PlacedFeature {
	if s, ok := v.(string); ok {
		pf, err := loadPlaced(s)
		if err != nil {
			panic(ErrUnsupported{err.Error()})
		}
		return pf
	}
	m := asMap(v)
	p := &PlacedFeature{}
	p.feat = loadConfigured(m["feature"])
	for _, e := range asList(m["placement"]) {
		p.mods = append(p.mods, parseModifier(e))
	}
	return p
}

// placeNested は PlacedFeature.place(level, generator, random, pos)(新しい FeaturePlacer、BiomeFilter なし)。
func placeNested(reg *Region, pf *PlacedFeature, r Random, pos Pos) bool {
	pl := &placer{reg: reg}
	return pl.place(pf, r, pos, false)
}

type randomSelector struct {
	chances  []float32
	features []*PlacedFeature
	def      *PlacedFeature
}

func parseRandomSelector(m map[string]any) Feature {
	s := &randomSelector{def: loadPlacedRef(m["default"])}
	for _, e := range asList(m["features"]) {
		em := asMap(e)
		s.chances = append(s.chances, float32(asFloat(em["chance"])))
		s.features = append(s.features, loadPlacedRef(em["feature"]))
	}
	return s
}

func (s *randomSelector) Place(reg *Region, r Random, pos Pos) bool {
	for i, f := range s.features {
		if r.NextFloat() < s.chances[i] {
			return placeNested(reg, f, r, pos)
		}
	}
	return placeNested(reg, s.def, r, pos)
}

type simpleRandomSelector struct{ features []*PlacedFeature }

func parseSimpleRandomSelector(m map[string]any) Feature {
	s := &simpleRandomSelector{}
	for _, e := range asList(m["features"]) {
		s.features = append(s.features, loadPlacedRef(e))
	}
	return s
}

func (s *simpleRandomSelector) Place(reg *Region, r Random, pos Pos) bool {
	i := r.NextIntN(int32(len(s.features)))
	return placeNested(reg, s.features[i], r, pos)
}

type weightedRandomSelector struct {
	features []*PlacedFeature
	w        []int32
	total    int32
}

func parseWeightedRandomSelector(m map[string]any) Feature {
	s := &weightedRandomSelector{}
	for _, e := range asList(m["features"]) {
		em := asMap(e)
		w := asInt(em["weight"])
		s.features = append(s.features, loadPlacedRef(em["data"]))
		s.w = append(s.w, w)
		s.total += w
	}
	return s
}

func (s *weightedRandomSelector) Place(reg *Region, r Random, pos Pos) bool {
	if s.total == 0 {
		return false
	}
	i := r.NextIntN(s.total)
	for k, w := range s.w {
		i -= w
		if i < 0 {
			return placeNested(reg, s.features[k], r, pos)
		}
	}
	return false
}

type randomBooleanSelector struct{ t, f *PlacedFeature }

func parseRandomBooleanSelector(m map[string]any) Feature {
	return &randomBooleanSelector{loadPlacedRef(m["feature_true"]), loadPlacedRef(m["feature_false"])}
}

func (s *randomBooleanSelector) Place(reg *Region, r Random, pos Pos) bool {
	if r.NextBoolean() {
		return placeNested(reg, s.t, r, pos)
	}
	return placeNested(reg, s.f, r, pos)
}

type sequence struct{ features []*PlacedFeature }

func parseSequence(m map[string]any) Feature {
	s := &sequence{}
	for _, e := range asList(m["features"]) {
		s.features = append(s.features, loadPlacedRef(e))
	}
	return s
}

func (s *sequence) Place(reg *Region, r Random, pos Pos) bool {
	for _, f := range s.features {
		if !placeNested(reg, f, r, pos) {
			return false
		}
	}
	return true
}

// ---- spring_feature ----

type spring struct {
	state     uint16
	valid     map[string]bool // 名前(ブロックの集合)
	validTag  []bool          // タグ
	needBelow bool
	rock      int
	hole      int
}

func parseSpring(m map[string]any) Feature {
	s := &spring{rock: 4, hole: 1} // SpringConfiguration の既定値
	if v, ok := m["rock_count"]; ok {
		s.rock = int(asInt(v))
	}
	if v, ok := m["hole_count"]; ok {
		s.hole = int(asInt(v))
	}
	if v, ok := m["requires_block_below"].(bool); ok {
		s.needBelow = v
	} else {
		s.needBelow = true
	}
	// FluidState.createLegacyBlock(出どころの流体は水か溶岩で、置くのは level=0 の液体ブロック)
	st := asMap(m["state"])
	name := st["id"].(string)
	id, ok := blockstate.ID(name, map[string]string{"level": "0"})
	if !ok {
		panic(ErrUnsupported{"spring の流体 " + name})
	}
	s.state = uint16(id)
	s.valid, s.validTag = parseBlockSet(m["valid_blocks"])
	return s
}

// parseBlockSet は HolderSet<Block>(名前・名前の配列・"#tag")。
func parseBlockSet(v any) (map[string]bool, []bool) {
	switch t := v.(type) {
	case string:
		if strings.HasPrefix(t, "#") {
			return nil, BlockTag(t)
		}
		return map[string]bool{t: true}, nil
	case []any:
		set := map[string]bool{}
		for _, e := range t {
			set[e.(string)] = true
		}
		return set, nil
	}
	panic(ErrUnsupported{"ブロックの集合"})
}

func (s *spring) is(st uint16) bool {
	if s.validTag != nil {
		return s.validTag[st]
	}
	return s.valid[blockstate.States[st].Block]
}

func (s *spring) Place(reg *Region, r Random, pos Pos) bool {
	if !s.is(reg.State(pos.X, pos.Y+1, pos.Z)) {
		return false
	}
	if s.needBelow && !s.is(reg.State(pos.X, pos.Y-1, pos.Z)) {
		return false
	}
	cur := reg.State(pos.X, pos.Y, pos.Z)
	if !blockstate.States[cur].Air && !s.is(cur) {
		return false
	}
	rocks, holes := 0, 0
	for _, d := range [...]int{4, 5, 2, 3, 0} { // west, east, north, south, below
		q := pos.Rel(d)
		if s.is(reg.State(q.X, q.Y, q.Z)) {
			rocks++
		}
	}
	for _, d := range [...]int{4, 5, 2, 3, 0} {
		q := pos.Rel(d)
		if blockstate.States[reg.State(q.X, q.Y, q.Z)].Air {
			holes++
		}
	}
	if rocks == s.rock && holes == s.hole {
		reg.SetBlock(pos.X, pos.Y, pos.Z, s.state)
		return true
	}
	return false
}

// ---- overlay ----

// overlay は OverlayFeature(置き換えずに全部を順に置く。結果は論理和で、途中で止めない)。
type overlay struct{ features []*PlacedFeature }

func parseOverlay(m map[string]any) Feature {
	s := &overlay{}
	for _, e := range asList(m["features"]) {
		s.features = append(s.features, loadPlacedRef(e))
	}
	return s
}

func (s *overlay) Place(reg *Region, r Random, pos Pos) bool {
	ok := false
	for _, f := range s.features {
		if placeNested(reg, f, r, pos) {
			ok = true
		}
	}
	return ok
}
