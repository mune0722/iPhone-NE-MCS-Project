package feature

import (
	"fmt"
	"math"
	"strings"
)

// 地物の JSON(data.Get の中身)は map[string]any / []any / float64 / string / bool で扱う。

func ns(s string) string { return strings.TrimPrefix(s, "minecraft:") }

func typeOf(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	s, _ := m["type"].(string)
	return ns(s)
}

func asInt(v any) int32 {
	f, ok := v.(float64)
	if !ok {
		panic(fmt.Sprintf("feature: 数値のはずが %T", v))
	}
	return int32(f)
}

func asFloat(v any) float64 {
	f, ok := v.(float64)
	if !ok {
		panic(fmt.Sprintf("feature: 数値のはずが %T", v))
	}
	return f
}

func asMap(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		panic(fmt.Sprintf("feature: オブジェクトのはずが %T", v))
	}
	return m
}

func asList(v any) []any {
	l, ok := v.([]any)
	if !ok {
		panic(fmt.Sprintf("feature: 配列のはずが %T", v))
	}
	return l
}

// ---- IntProvider ----

// IntProvider は net.minecraft.util.valueproviders.IntProvider。
type IntProvider interface {
	Sample(r Random) int32
}

type constInt int32

func (c constInt) Sample(Random) int32 { return int32(c) }

type uniformInt struct{ lo, hi int32 }

func (u uniformInt) Sample(r Random) int32 { return randomBetweenInclusive(r, u.lo, u.hi) }

// biasedToBottomInt は BiasedToBottomInt: min + nextInt(nextInt(max - min + 1) + 1)。
type biasedToBottomInt struct{ lo, hi int32 }

func (b biasedToBottomInt) Sample(r Random) int32 {
	return b.lo + r.NextIntN(r.NextIntN(b.hi-b.lo+1)+1)
}

type clampedInt struct {
	src    IntProvider
	lo, hi int32
}

func (c clampedInt) Sample(r Random) int32 {
	v := c.src.Sample(r)
	return min(max(v, c.lo), c.hi)
}

// clampedNormalInt は ClampedNormalInt: clamp((int)normal(mean, deviation), min, max)。
type clampedNormalInt struct {
	mean, dev float32
	lo, hi    int32
}

func (c clampedNormalInt) Sample(r Random) int32 {
	// ClampedNormalInt.sample(random, mean, deviation, min, max) = Mth.clamp((int)Mth.normal(random, mean, deviation), min, max)
	// Mth.normal(random, mean, deviation) = mean + (float)random.nextGaussian() * deviation
	v := c.mean + float32(float32(r.NextGaussian())*c.dev)
	lo, hi := float32(c.lo), float32(c.hi)
	if v < lo {
		v = lo
	} else if v > hi {
		v = hi
	}
	return int32(v)
}

type trapezoidInt struct{ lo, hi, plateau int32 }

func (t trapezoidInt) Sample(r Random) int32 {
	if t.plateau == 0 && t.hi == -t.lo {
		a := r.NextIntN(t.hi + 1)
		b := r.NextIntN(t.hi + 1)
		return a - b
	}
	span := t.hi - t.lo
	if t.plateau == span {
		return randomBetweenInclusive(r, t.lo, t.hi)
	}
	k := (span - t.plateau) / 2
	m := span - k
	a := randomBetweenInclusive(r, 0, m)
	b := randomBetweenInclusive(r, 0, k)
	return t.lo + a + b
}

type weightedInt struct {
	items []IntProvider
	w     []int32
	total int32
}

func (w weightedInt) Sample(r Random) int32 {
	i := r.NextIntN(w.total)
	for k, wt := range w.w {
		i -= wt
		if i < 0 {
			return w.items[k].Sample(r)
		}
	}
	panic("feature: weighted_list")
}

// ParseIntProvider は IntProvider の JSON(数値または {"type": ...})を読む。
func ParseIntProvider(v any) IntProvider {
	if f, ok := v.(float64); ok {
		return constInt(int32(f))
	}
	m := asMap(v)
	switch typeOf(v) {
	case "constant":
		return constInt(asInt(m["value"]))
	case "uniform":
		return uniformInt{asInt(m["min_inclusive"]), asInt(m["max_inclusive"])}
	case "biased_to_bottom":
		return biasedToBottomInt{asInt(m["min_inclusive"]), asInt(m["max_inclusive"])}
	case "clamped":
		return clampedInt{ParseIntProvider(m["source"]), asInt(m["min_inclusive"]), asInt(m["max_inclusive"])}
	case "clamped_normal":
		return clampedNormalInt{float32(asFloat(m["mean"])), float32(asFloat(m["deviation"])), asInt(m["min_inclusive"]), asInt(m["max_inclusive"])}
	case "trapezoid":
		return trapezoidInt{asInt(m["min"]), asInt(m["max"]), asInt(m["plateau"])}
	case "weighted_list":
		w := weightedInt{}
		for _, e := range asList(m["distribution"]) {
			em := asMap(e)
			wt := asInt(em["weight"])
			w.items = append(w.items, ParseIntProvider(em["data"]))
			w.w = append(w.w, wt)
			w.total += wt
		}
		return w
	}
	panic("feature: 未対応の IntProvider " + typeOf(v))
}

// ---- FloatProvider ----

// FloatProvider は net.minecraft.util.valueproviders.FloatProvider。
type FloatProvider interface {
	Sample(r Random) float32
}

type constFloat float32

func (c constFloat) Sample(Random) float32 { return float32(c) }

type uniformFloat struct{ lo, hi float32 }

// Sample は UniformFloat: Mth.randomBetween(random, min, max) = random.nextFloat() * (max - min) + min。
func (u uniformFloat) Sample(r Random) float32 { return float32(r.NextFloat()*(u.hi-u.lo)) + u.lo }

type clampedNormalFloat struct{ mean, dev, lo, hi float32 }

func (c clampedNormalFloat) Sample(r Random) float32 {
	v := c.mean + float32(float32(r.NextGaussian())*c.dev)
	return min(max(v, c.lo), c.hi)
}

type trapezoidFloat struct{ lo, hi, plateau float32 }

func (t trapezoidFloat) Sample(r Random) float32 {
	d := t.hi - t.lo
	e := (d - t.plateau) / 2
	f := d - e
	return t.lo + r.NextFloat()*f + r.NextFloat()*e
}

// ParseFloatProvider は FloatProvider の JSON を読む。
func ParseFloatProvider(v any) FloatProvider {
	if f, ok := v.(float64); ok {
		return constFloat(float32(f))
	}
	m := asMap(v)
	switch typeOf(v) {
	case "constant":
		return constFloat(float32(asFloat(m["value"])))
	case "uniform":
		return uniformFloat{float32(asFloat(m["min_inclusive"])), float32(asFloat(m["max_exclusive"]))}
	case "clamped_normal":
		return clampedNormalFloat{float32(asFloat(m["mean"])), float32(asFloat(m["deviation"])), float32(asFloat(m["min"])), float32(asFloat(m["max"]))}
	case "trapezoid":
		return trapezoidFloat{float32(asFloat(m["min"])), float32(asFloat(m["max"])), float32(asFloat(m["plateau"]))}
	}
	panic("feature: 未対応の FloatProvider " + typeOf(v))
}

// ---- VerticalAnchor / HeightProvider ----

// 地物が見る世界の高さ(WorldGenerationContext: minY=-64, genDepth=384)。
const (
	genMinY  = -64
	genDepth = 384
)

// VerticalAnchor は {"absolute": n} / {"above_bottom": n} / {"below_top": n}。
type VerticalAnchor func() int32

func ParseAnchor(v any) VerticalAnchor {
	m := asMap(v)
	if a, ok := m["absolute"]; ok {
		n := asInt(a)
		return func() int32 { return n }
	}
	if a, ok := m["above_bottom"]; ok {
		n := asInt(a)
		return func() int32 { return genMinY + n }
	}
	if a, ok := m["below_top"]; ok {
		n := asInt(a)
		return func() int32 { return genDepth - 1 + genMinY - n }
	}
	if a, ok := m["relative_to_sea_level"]; ok {
		// WorldGenerationContext.getSeaLevel(いまはオーバーワールドの 63 だけ)
		n := asInt(a)
		return func() int32 { return SeaLevel + n }
	}
	panic("feature: 未対応の VerticalAnchor")
}

// HeightProvider は net.minecraft.world.level.levelgen.heightproviders.HeightProvider。
type HeightProvider interface {
	Sample(r Random) int32
}

type constHeight struct{ y VerticalAnchor }

func (c constHeight) Sample(Random) int32 { return c.y() }

type uniformHeight struct{ lo, hi VerticalAnchor }

func (u uniformHeight) Sample(r Random) int32 {
	lo, hi := u.lo(), u.hi()
	if lo > hi {
		return lo
	}
	return randomBetweenInclusive(r, lo, hi)
}

type trapezoidHeight struct {
	lo, hi  VerticalAnchor
	plateau int32
}

func (t trapezoidHeight) Sample(r Random) int32 {
	lo, hi := t.lo(), t.hi()
	if lo > hi {
		return lo
	}
	k := hi - lo
	if t.plateau >= k {
		return randomBetweenInclusive(r, lo, hi)
	}
	l := (k - t.plateau) / 2
	m := k - l
	a := randomBetweenInclusive(r, 0, m)
	b := randomBetweenInclusive(r, 0, l)
	return lo + a + b
}

type biasedToBottomHeight struct {
	lo, hi VerticalAnchor
	inner  int32
}

func (b biasedToBottomHeight) Sample(r Random) int32 {
	lo, hi := b.lo(), b.hi()
	if hi-lo-b.inner+1 <= 0 {
		return lo
	}
	i := r.NextIntN(hi - lo - b.inner + 1)
	return r.NextIntN(i+b.inner) + lo
}

type veryBiasedToBottomHeight struct {
	lo, hi VerticalAnchor
	inner  int32
}

func (b veryBiasedToBottomHeight) Sample(r Random) int32 {
	lo, hi := b.lo(), b.hi()
	if hi-lo-b.inner+1 <= 0 {
		return lo
	}
	i := mthNextInt(r, lo+b.inner, hi)
	j := mthNextInt(r, lo, i-1)
	return mthNextInt(r, lo, j-1+b.inner)
}

type weightedHeight struct {
	items []HeightProvider
	w     []int32
	total int32
}

func (w weightedHeight) Sample(r Random) int32 {
	i := r.NextIntN(w.total)
	for k, wt := range w.w {
		i -= wt
		if i < 0 {
			return w.items[k].Sample(r)
		}
	}
	panic("feature: weighted_list")
}

func ParseHeightProvider(v any) HeightProvider {
	m, isMap := v.(map[string]any)
	if isMap {
		if _, has := m["type"]; !has {
			// type を省くと constant(VerticalAnchor そのもの)
			return constHeight{ParseAnchor(m)}
		}
	}
	switch typeOf(v) {
	case "constant":
		return constHeight{ParseAnchor(m["value"])}
	case "uniform":
		return uniformHeight{ParseAnchor(m["min_inclusive"]), ParseAnchor(m["max_inclusive"])}
	case "trapezoid":
		p := int32(0)
		if x, ok := m["plateau"]; ok {
			p = asInt(x)
		}
		return trapezoidHeight{ParseAnchor(m["min_inclusive"]), ParseAnchor(m["max_inclusive"]), p}
	case "biased_to_bottom":
		in := int32(1)
		if x, ok := m["inner"]; ok {
			in = asInt(x)
		}
		return biasedToBottomHeight{ParseAnchor(m["min_inclusive"]), ParseAnchor(m["max_inclusive"]), in}
	case "very_biased_to_bottom":
		in := int32(1)
		if x, ok := m["inner"]; ok {
			in = asInt(x)
		}
		return veryBiasedToBottomHeight{ParseAnchor(m["min_inclusive"]), ParseAnchor(m["max_inclusive"]), in}
	case "weighted_list":
		w := weightedHeight{}
		for _, e := range asList(m["distribution"]) {
			em := asMap(e)
			wt := asInt(em["weight"])
			w.items = append(w.items, ParseHeightProvider(em["data"]))
			w.w = append(w.w, wt)
			w.total += wt
		}
		return w
	}
	panic("feature: 未対応の HeightProvider " + typeOf(v))
}

var _ = math.Pi
