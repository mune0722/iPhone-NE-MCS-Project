package carve

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// ---- FloatProvider ----

type fprov interface{ sample(r *rng.Legacy) float32 }

type fconst float32

func (c fconst) sample(*rng.Legacy) float32 { return float32(c) }

// funiform は UniformFloat: Mth.randomBetween(random, min, max) = nextFloat() * (max - min) + min。
type funiform struct{ min, max float32 }

func (u funiform) sample(r *rng.Legacy) float32 {
	return float32(r.NextFloat()*float32(u.max-u.min)) + u.min
}

// ftrap は TrapezoidFloat。
type ftrap struct{ min, max, plateau float32 }

func (t ftrap) sample(r *rng.Legacy) float32 {
	d := t.max - t.min
	e := float32(d-t.plateau) / 2.0
	f := d - e
	a := r.NextFloat()
	b := r.NextFloat()
	return float32(t.min+float32(a*f)) + float32(b*e)
}

func parseFloat(raw json.RawMessage) fprov {
	t := strings.TrimSpace(string(raw))
	if len(t) > 0 && t[0] != '{' {
		var v float64
		if err := json.Unmarshal(raw, &v); err != nil {
			panic(err)
		}
		return fconst(float32(v))
	}
	var o struct {
		Type    string  `json:"type"`
		Value   float64 `json:"value"`
		MinIncl float64 `json:"min_inclusive"`
		MaxExcl float64 `json:"max_exclusive"`
		Min     float64 `json:"min"`
		Max     float64 `json:"max"`
		Plateau float64 `json:"plateau"`
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		panic(err)
	}
	switch strings.TrimPrefix(o.Type, "minecraft:") {
	case "constant":
		return fconst(float32(o.Value))
	case "uniform":
		return funiform{float32(o.MinIncl), float32(o.MaxExcl)}
	case "trapezoid":
		return ftrap{float32(o.Min), float32(o.Max), float32(o.Plateau)}
	}
	panic("carve: 未対応の float provider " + o.Type)
}

// ---- IntProvider ----

type iprov interface{ sample(r *rng.Legacy) int32 }

type iconst int32

func (c iconst) sample(*rng.Legacy) int32 { return int32(c) }

// iveryBiased は VeryBiasedToBottomInt: min + nextInt(nextInt(nextInt(max - min + 1) + 1) + 1)。
type iveryBiased struct{ min, max int32 }

func (v iveryBiased) sample(r *rng.Legacy) int32 {
	a := r.NextIntN(v.max-v.min+1) + 1
	b := r.NextIntN(a) + 1
	return v.min + r.NextIntN(b)
}

type iuniform struct{ min, max int32 }

func (u iuniform) sample(r *rng.Legacy) int32 { return u.min + r.NextIntN(u.max-u.min+1) }

func parseInt(raw json.RawMessage) iprov {
	t := strings.TrimSpace(string(raw))
	if len(t) > 0 && t[0] != '{' {
		var v int32
		if err := json.Unmarshal(raw, &v); err != nil {
			panic(err)
		}
		return iconst(v)
	}
	var o struct {
		Type    string `json:"type"`
		Value   int32  `json:"value"`
		MinIncl int32  `json:"min_inclusive"`
		MaxIncl int32  `json:"max_inclusive"`
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		panic(err)
	}
	switch strings.TrimPrefix(o.Type, "minecraft:") {
	case "constant":
		return iconst(o.Value)
	case "uniform":
		return iuniform{o.MinIncl, o.MaxIncl}
	case "very_biased_to_bottom":
		return iveryBiased{o.MinIncl, o.MaxIncl}
	}
	panic("carve: 未対応の int provider " + o.Type)
}

// ---- HeightProvider(VerticalAnchor は WorldGenerationContext の minGenY=-64, genDepth=384 で解く) ----

const (
	// MinGenY / GenDepth は WorldGenerationContext(オーバーワールド)。
	MinGenY  = -64
	GenDepth = 384
)

type hprov interface{ sample(r *rng.Legacy) int32 }

type hconst int32

func (c hconst) sample(*rng.Legacy) int32 { return int32(c) }

type huniform struct{ min, max int32 }

func (u huniform) sample(r *rng.Legacy) int32 {
	if u.min > u.max {
		return u.min
	}
	return u.min + r.NextIntN(u.max-u.min+1) // Mth.randomBetweenInclusive
}

func parseAnchor(raw json.RawMessage) int32 {
	var m map[string]int32
	if err := json.Unmarshal(raw, &m); err != nil || len(m) != 1 {
		panic(fmt.Sprintf("carve: 不正な VerticalAnchor %s", raw))
	}
	for k, v := range m {
		switch k {
		case "absolute":
			return v
		case "above_bottom":
			return MinGenY + v
		case "below_top":
			return GenDepth - 1 + MinGenY - v
		}
	}
	panic("carve: 不正な VerticalAnchor " + string(raw))
}

func parseHeight(raw json.RawMessage) hprov {
	var o struct {
		Type    string          `json:"type"`
		MinIncl json.RawMessage `json:"min_inclusive"`
		MaxIncl json.RawMessage `json:"max_inclusive"`
		Anchor  json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		panic(err)
	}
	switch strings.TrimPrefix(o.Type, "minecraft:") {
	case "constant":
		return hconst(parseAnchor(o.Anchor))
	case "uniform":
		return huniform{parseAnchor(o.MinIncl), parseAnchor(o.MaxIncl)}
	}
	panic("carve: 未対応の height provider " + o.Type)
}
