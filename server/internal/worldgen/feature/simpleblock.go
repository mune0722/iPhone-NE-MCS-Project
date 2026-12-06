package feature

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// stateProvider は BlockStateProvider(getOptionalState)。
type stateProvider interface {
	state(reg *Region, r Random, p Pos) (uint16, bool)
}

type simpleState uint16

func (s simpleState) state(*Region, Random, Pos) (uint16, bool) { return uint16(s), true }

type weightedState struct {
	states []uint16
	w      []int32
	total  int32
}

func (s weightedState) state(_ *Region, r Random, _ Pos) (uint16, bool) {
	i := r.NextIntN(s.total)
	for k, w := range s.w {
		i -= w
		if i < 0 {
			return s.states[k], true
		}
	}
	panic("feature: weighted state")
}

// parseStateProvider は block_state_provider の JSON を読む。{"id":...} と文字列(単一の状態)と weighted だけ対応。
func parseStateProvider(v any) stateProvider {
	switch t := v.(type) {
	case string:
		// レジストリの名前(block_state_provider/ の定義)を先に引く
		if raw, ok := data.Get("block_state_provider/" + ns(t)); ok {
			return parseStateProvider(rawToAny(raw))
		}
		if _, ok := blockstate.Blocks[t]; ok {
			return simpleState(ParseState(t))
		}
		panic(ErrUnsupported{"名前付きの state provider " + t})
	case map[string]any:
		if _, has := t["type"]; !has {
			return simpleState(ParseState(t))
		}
		switch typeOf(t) {
		case "simple_state_provider":
			return simpleState(ParseState(t["state"]))
		case "rule_based":
			rb := ruleBasedState{}
			if fb, ok := t["fallback"]; ok {
				rb.fallback = parseStateProvider(fb)
			}
			for _, e := range asList(t["rules"]) {
				em := asMap(e)
				rb.ifTrue = append(rb.ifTrue, ParseBlockPredicate(em["if_true"]))
				rb.then = append(rb.then, parseStateProvider(em["then"]))
			}
			return rb
		case "randomized_int":
			return randomizedIntState{parseStateProvider(t["source"]), t["property"].(string), ParseIntProvider(t["values"])}
		case "weighted":
			w := weightedState{}
			for _, e := range asList(t["entries"]) {
				em := asMap(e)
				wt := asInt(em["weight"])
				w.states = append(w.states, ParseState(em["data"]))
				w.w = append(w.w, wt)
				w.total += wt
			}
			return w
		}
		panic(ErrUnsupported{"state provider " + typeOf(t)})
	}
	panic(ErrUnsupported{"state provider の形"})
}

var tallPlants = map[string]bool{
	"minecraft:tall_grass": true, "minecraft:large_fern": true, "minecraft:sunflower": true,
	"minecraft:lilac": true, "minecraft:rose_bush": true, "minecraft:peony": true,
}

// survivable は simple_block が置く状態の canSurvive を正確に判定できるか(できない種類は未対応にする)。
func survivable(s uint16) bool {
	st := &blockstate.States[s]
	if plantSupportTag(st.Block) != "" || st.FullCollision || st.Block == "minecraft:melon" || st.Block == "minecraft:pumpkin" {
		return true
	}
	return false
}

// plantSupportTag は BushBlock 系の「下に置けるブロックのタグ」(バニラの supports_* タグ)。
func plantSupportTag(block string) string {
	n := strings.TrimPrefix(block, "minecraft:")
	switch {
	case n == "short_grass" || n == "fern" || n == "tall_grass" || n == "large_fern":
		return "supports_vegetation"
	case n == "dead_bush":
		return "supports_dry_vegetation"
	case tallPlants[block]:
		return "supports_vegetation"
	}
	if bt, ok := tagData.Block["small_flowers"]; ok {
		for _, v := range bt {
			if v == block {
				return "supports_vegetation"
			}
		}
	}
	return ""
}

func canSurvive(reg *Region, s uint16, p Pos) bool {
	st := &blockstate.States[s]
	if t := plantSupportTag(st.Block); t != "" {
		if st.Props["half"] == "upper" {
			below := reg.State(p.X, p.Y-1, p.Z)
			return blockstate.States[below].Block == st.Block && blockstate.States[below].Props["half"] == "lower"
		}
		return BlockTag(t)[reg.State(p.X, p.Y-1, p.Z)]
	}
	return true
}

type simpleBlock struct {
	provider stateProvider
	schedule bool
}

func parseSimpleBlock(m map[string]any) Feature {
	sb := &simpleBlock{provider: parseStateProvider(m["to_place"])}
	switch p := sb.provider.(type) {
	case simpleState:
		if !survivable(uint16(p)) {
			panic(ErrUnsupported{"simple_block の canSurvive " + blockstate.States[p].Block})
		}
	case weightedState:
		for _, s := range p.states {
			if !survivable(s) {
				panic(ErrUnsupported{"simple_block の canSurvive " + blockstate.States[s].Block})
			}
		}
	}
	if b, ok := m["schedule_tick"].(bool); ok && b {
		sb.schedule = true
	}
	return sb
}

func (sb *simpleBlock) Place(reg *Region, r Random, pos Pos) bool {
	s, ok := sb.provider.state(reg, r, pos)
	if !ok {
		return false
	}
	if !canSurvive(reg, s, pos) {
		return false
	}
	st := &blockstate.States[s]
	if tallPlants[st.Block] {
		above := reg.State(pos.X, pos.Y+1, pos.Z)
		ab := &blockstate.States[above]
		// above が空気か、(同じ流体で)置き換えられる
		if !(ab.Air || (FluidName(s) == FluidName(above) && ab.Replaceable)) {
			return false
		}
		lower, ok1 := blockstate.With(int32(s), "half", "lower")
		upper, ok2 := blockstate.With(int32(s), "half", "upper")
		if !ok1 || !ok2 {
			panic("feature: DoublePlantBlock の half")
		}
		reg.SetBlock(pos.X, pos.Y, pos.Z, uint16(lower))
		reg.SetBlock(pos.X, pos.Y+1, pos.Z, uint16(upper))
		return true
	}
	reg.SetBlock(pos.X, pos.Y, pos.Z, s)
	return true
}

// ---- rule_based / randomized_int の state provider ----

type ruleBasedState struct {
	fallback stateProvider
	ifTrue   []BlockPredicate
	then     []stateProvider
}

func (s ruleBasedState) state(reg *Region, r Random, p Pos) (uint16, bool) {
	for i, c := range s.ifTrue {
		if c.Test(reg, p) {
			return s.then[i].state(reg, r, p)
		}
	}
	if s.fallback == nil {
		return 0, false
	}
	return s.fallback.state(reg, r, p)
}

type randomizedIntState struct {
	source stateProvider
	prop   string
	values IntProvider
}

func (s randomizedIntState) state(reg *Region, r Random, p Pos) (uint16, bool) {
	st, ok := s.source.state(reg, r, p)
	if !ok {
		return 0, false
	}
	if _, has := blockstate.States[st].Props[s.prop]; has {
		v := s.values.Sample(r)
		if id, ok := blockstate.With(int32(st), s.prop, itoa32(v)); ok {
			return uint16(id), true
		}
		panic("feature: randomized_int の値が範囲外")
	}
	return st, true
}

func itoa32(v int32) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [12]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
