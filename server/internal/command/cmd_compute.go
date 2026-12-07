package command

import (
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
)

// data modify ... compute (default|block|entity) (float|integer) <provider>
// ContextFloatProvider / ContextIntProvider(26.3)の getFloatUnsafe / getIntUnsafe を javap で確認した演算を実装する。
// 未対応: conditional / number_dispatcher / weighted_list / enchantment_level / environment_attribute / storage / score
// (ここでは条件・ストレージ・スコアボードの文脈を持たないので、評価できないものは data.modify の失敗として扱う)。

// arithMsg は直前に起きた ArithmeticException の getMessage()。
var arithMsg string

var errProviderArith = &SyntaxError{Key: "commands.data.modify.expected_value", Cursor: -1}

type provKind int

const (
	provFloat provKind = iota
	provInt
)

func provType(m map[string]any) string {
	t, _ := m["type"].(string)
	return strings.TrimPrefix(t, "minecraft:")
}

// 組み込みレジストリ(context_float_provider / context_int_provider)の定数だけのエントリ(jar の data/minecraft/context_*_provider から)。
var builtinFloatProviders = map[string]float64{
	"minecraft:brewing/speed_default":           1.0,
	"minecraft:cooking/fast_speed_multiplier":   2.0,
	"minecraft:cooking/normal_speed_multiplier": 1.0,
}
var builtinIntProviders = map[string]int64{
	"minecraft:brewing/uses_default":                      20,
	"minecraft:compostable/always_add_one":                1,
	"minecraft:cooking/fast_burn_time_reduction_factor":   2,
	"minecraft:cooking/normal_burn_time_reduction_factor": 1,
}

func scalarNum(v any) (float64, bool, bool) { // 値, 整数か, 数値か
	switch x := v.(type) {
	case int8:
		return float64(x), true, true
	case int16:
		return float64(x), true, true
	case int32:
		return float64(x), true, true
	case int64:
		return float64(x), true, true
	case float32:
		return float64(x), false, true
	case float64:
		return x, false, true
	}
	return 0, false, false
}

func holders(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return nil
}

// evalF は ContextFloatProvider.getFloatUnsafe(ArithmeticException は ok=false)。
func evalF(v any) (float32, bool, error) {
	if s, ok := v.(string); ok {
		if f, ok := builtinFloatProviders[normID(s)]; ok {
			return float32(f), true, nil
		}
		return 0, false, errProviderArith
	}
	if f, _, ok := scalarNum(v); ok {
		return float32(f), true, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return 0, false, errProviderArith
	}
	in := func(k string) (float32, bool, error) { return evalF(m[k]) }
	list := func(f func(a, b float32) float32, first bool) (float32, bool, error) {
		var acc float32
		for i, e := range holders(m["inputs"]) {
			x, ok, err := evalF(e)
			if err != nil || !ok {
				return 0, ok, err
			}
			if i == 0 && first {
				acc = x
			} else {
				acc = f(acc, x)
			}
		}
		return acc, true, nil
	}
	un := func(f func(float32) float32) (float32, bool, error) {
		x, ok, err := in("input")
		if err != nil || !ok {
			return 0, ok, err
		}
		return f(x), true, nil
	}
	bin := func(f func(a, b float32) float32) (float32, bool, error) {
		a, ok, err := in("left")
		if err != nil || !ok {
			return 0, ok, err
		}
		b, ok, err := in("right")
		if err != nil || !ok {
			return 0, ok, err
		}
		return f(a, b), true, nil
	}
	switch provType(m) {
	case "constant":
		f, _, ok := scalarNum(m["value"])
		if !ok {
			return 0, false, errProviderArith
		}
		return float32(f), true, nil
	case "add":
		return list(func(a, b float32) float32 { return a + b }, false)
	case "mul":
		acc := float32(1)
		for _, e := range holders(m["inputs"]) {
			x, ok, err := evalF(e)
			if err != nil || !ok {
				return 0, ok, err
			}
			acc *= x
		}
		return acc, true, nil
	case "min":
		return list(func(a, b float32) float32 { return float32(math.Min(float64(a), float64(b))) }, true)
	case "max":
		return list(func(a, b float32) float32 { return float32(math.Max(float64(a), float64(b))) }, true)
	case "avg":
		var sum float32
		n := 0
		for _, e := range holders(m["inputs"]) {
			x, ok, err := evalF(e)
			if err != nil || !ok {
				return 0, ok, err
			}
			sum += x
			n++
		}
		return sum / float32(n), true, nil
	case "length":
		var sum float32
		for _, e := range holders(m["inputs"]) {
			x, ok, err := evalF(e)
			if err != nil || !ok {
				return 0, ok, err
			}
			sum += x * x
		}
		return float32(math.Sqrt(float64(sum))), true, nil
	case "sub":
		return bin(func(a, b float32) float32 { return a - b })
	case "div":
		return bin(func(a, b float32) float32 { return a / b })
	case "mod":
		return bin(func(a, b float32) float32 { return float32(math.Mod(float64(a), float64(b))) })
	case "negate":
		return un(func(x float32) float32 { return -x })
	case "abs":
		return un(func(x float32) float32 { return float32(math.Abs(float64(x))) })
	case "floor":
		return un(func(x float32) float32 { return float32(math.Floor(float64(x))) })
	case "ceil":
		return un(func(x float32) float32 { return float32(mthCeil(x)) })
	case "round":
		return un(func(x float32) float32 { return float32(javaRound(x)) })
	case "truncate":
		return un(func(x float32) float32 {
			if x > 0 {
				return float32(math.Floor(float64(x)))
			}
			return float32(math.Ceil(float64(x)))
		})
	case "sqrt":
		return un(func(x float32) float32 { return float32(math.Sqrt(float64(x))) })
	case "sin":
		return un(func(x float32) float32 { return float32(math.Sin(float64(x))) })
	case "cos":
		return un(func(x float32) float32 { return float32(math.Cos(float64(x))) })
	case "pow":
		a, ok, err := in("base")
		if err != nil || !ok {
			return 0, ok, err
		}
		b, ok, err := in("exponent")
		if err != nil || !ok {
			return 0, ok, err
		}
		return float32(math.Pow(float64(a), float64(b))), true, nil
	case "uniform":
		a, ok, err := in("min")
		if err != nil || !ok {
			return 0, ok, err
		}
		b, ok, err := in("max")
		if err != nil || !ok {
			return 0, ok, err
		}
		if a >= b {
			return a, true, nil
		}
		return rand.Float32()*(b-a) + a, true, nil
	case "from_int":
		x, ok, err := evalI(m["input"])
		if err != nil || !ok {
			return 0, ok, err
		}
		return float32(x), true, nil
	}
	return 0, false, errProviderArith
}

func normID(s string) string {
	if !strings.Contains(s, ":") {
		return "minecraft:" + s
	}
	return s
}

func mthCeil(x float32) int32 {
	i := int32(x)
	if x > float32(i) {
		return i + 1
	}
	return i
}

// javaRound は Math.round(float)(floor(x + 0.5)、範囲は int に収める)。
func javaRound(x float32) int32 {
	if x != x {
		return 0
	}
	f := math.Floor(float64(x) + 0.5)
	if f > math.MaxInt32 {
		return math.MaxInt32
	}
	if f < math.MinInt32 {
		return math.MinInt32
	}
	return int32(f)
}

func toInt32Exact(l int64) (int64, bool) {
	if int64(int32(l)) != l {
		arithMsg = "Value " + strconv.FormatInt(l, 10) + " can't be safely converted to int"
		return l, false
	}
	return l, true
}

// exactInt は Math.xxxExact(int)(オーバーフローは "integer overflow")。
func exactInt(l int64) (int64, bool) {
	if int64(int32(l)) != l {
		arithMsg = "integer overflow"
		return l, false
	}
	return l, true
}

func divZero() (int64, bool) { arithMsg = "/ by zero"; return 0, false }

// evalI は ContextIntProvider.getIntUnsafe(ArithmeticException は ok=false)。
func evalI(v any) (int64, bool, error) {
	if s, ok := v.(string); ok {
		if f, ok := builtinIntProviders[normID(s)]; ok {
			return f, true, nil
		}
		return 0, false, errProviderArith
	}
	if f, isInt, ok := scalarNum(v); ok {
		if !isInt {
			return 0, false, errProviderArith
		}
		return int64(f), true, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return 0, false, errProviderArith
	}
	in := func(k string) (int64, bool, error) { return evalI(m[k]) }
	bin := func(f func(a, b int64) (int64, bool)) (int64, bool, error) {
		a, ok, err := in("left")
		if err != nil || !ok {
			return 0, ok, err
		}
		b, ok, err := in("right")
		if err != nil || !ok {
			return 0, ok, err
		}
		r, ok := f(a, b)
		return r, ok, nil
	}
	fold := func(init int64, wide bool, f func(a, b int64) int64) (int64, bool, error) {
		acc := init
		for _, e := range holders(m["inputs"]) {
			x, ok, err := evalI(e)
			if err != nil || !ok {
				return 0, ok, err
			}
			acc = f(acc, x)
		}
		if wide {
			r, ok := toInt32Exact(acc)
			return r, ok, nil
		}
		return acc, true, nil
	}
	switch provType(m) {
	case "constant":
		f, isInt, ok := scalarNum(m["value"])
		if !ok || !isInt {
			return 0, false, errProviderArith
		}
		return int64(f), true, nil
	case "add":
		return fold(0, true, func(a, b int64) int64 { return a + b })
	case "mul":
		return fold(1, true, func(a, b int64) int64 { return a * b })
	case "min", "max":
		isMin := provType(m) == "min"
		var acc int64
		for i, e := range holders(m["inputs"]) {
			x, ok, err := evalI(e)
			if err != nil || !ok {
				return 0, ok, err
			}
			if i == 0 || (isMin && x < acc) || (!isMin && x > acc) {
				acc = x
			}
		}
		return acc, true, nil
	case "avg":
		var sum int64
		n := int64(0)
		for _, e := range holders(m["inputs"]) {
			x, ok, err := evalI(e)
			if err != nil || !ok {
				return 0, ok, err
			}
			sum += x
			n++
		}
		if n == 0 {
			arithMsg = "/ by zero"
			return 0, false, nil
		}
		r, ok := toInt32Exact(sum / n)
		return r, ok, nil
	case "sub":
		return bin(func(a, b int64) (int64, bool) { return exactInt(a - b) })
	case "div":
		return bin(func(a, b int64) (int64, bool) {
			if b == 0 {
				return divZero()
			}
			return int64(int32(a) / int32(b)), true // idiv(MIN / -1 は MIN のまま)
		})
	case "mod":
		return bin(func(a, b int64) (int64, bool) {
			if b == 0 {
				return divZero()
			}
			return int64(int32(a) % int32(b)), true
		})
	case "floor_div":
		return bin(func(a, b int64) (int64, bool) {
			if b == 0 {
				return divZero()
			}
			q := a / b
			if (a%b != 0) && ((a < 0) != (b < 0)) {
				q--
			}
			return exactInt(q)
		})
	case "floor_mod":
		return bin(func(a, b int64) (int64, bool) {
			if b == 0 {
				return divZero()
			}
			r := a % b
			if r != 0 && ((r < 0) != (b < 0)) {
				r += b
			}
			return r, true
		})
	case "negate":
		x, ok, err := in("input")
		if err != nil || !ok {
			return 0, ok, err
		}
		r, ok := exactInt(-x)
		return r, ok, nil
	case "abs":
		x, ok, err := in("input")
		if err != nil || !ok {
			return 0, ok, err
		}
		if x < 0 {
			x = -x
		}
		r, ok := x, true
		if x > math.MaxInt32 {
			arithMsg, ok = "Overflow to represent absolute value of Integer.MIN_VALUE", false
		}
		return r, ok, nil
	case "pow":
		a, ok, err := in("base")
		if err != nil || !ok {
			return 0, ok, err
		}
		b, ok, err := in("exponent")
		if err != nil || !ok {
			return 0, ok, err
		}
		if a == 0 && b == 0 {
			arithMsg = "Result of 0 to the power of 0 is undefined"
			return 0, false, nil
		}
		if b < 0 {
			arithMsg = "Negative exponent"
			return 0, false, nil
		}
		r := int64(1)
		for i := int64(0); i < b; i++ {
			r *= a
			if r != int64(int32(r)) {
				arithMsg = "integer overflow"
				return 0, false, nil
			}
		}
		return r, true, nil
	case "uniform":
		a, ok, err := in("min")
		if err != nil || !ok {
			return 0, ok, err
		}
		b, ok, err := in("max")
		if err != nil || !ok {
			return 0, ok, err
		}
		if a >= b {
			return a, true, nil
		}
		return int64(rand.Int32N(int32(b-a+1))) + a, true, nil
	case "binomial":
		n, ok, err := in("n")
		if err != nil || !ok {
			return 0, ok, err
		}
		p, ok, err := evalF(m["p"])
		if err != nil || !ok {
			return 0, ok, err
		}
		var r int64
		for i := int64(0); i < n; i++ {
			if rand.Float32() < p {
				r++
			}
		}
		return r, true, nil
	case "from_float":
		x, ok, err := evalF(m["input"])
		if err != nil || !ok {
			return 0, ok, err
		}
		if x != x || math.IsInf(float64(x), 0) {
			arithMsg = "Value " + javaFloatString(x) + " can't be safely converted to int"
			return 0, false, nil
		}
		r, ok := toInt32Exact(int64(x)) // f2l のあと longToIntSafe
		return r, ok, nil
	}
	return 0, false, errProviderArith
}

// computeTag は compute float / integer の値(FloatTag / IntTag)。評価できない(ArithmeticException など)ときは 0。
func computeTag(c *Ctx, ty string) (*nbtNode, error) {
	if c.Has("computeTarget") {
		if _, err := c.Entity("computeTarget"); err != nil {
			return nil, err
		}
	}
	if ty == "float" {
		f, _, err := evalF(c.Arg("provider"))
		if err != nil {
			return nil, err
		}
		if !isFinite32(f) {
			f = 0
		}
		return &nbtNode{val: f}, nil
	}
	i, ok, err := evalI(c.Arg("provider"))
	if err != nil {
		return nil, err
	}
	if !ok {
		i = 0
	}
	return &nbtNode{val: int32(i)}, nil
}

func isFinite32(f float32) bool { return !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) }

func javaFloatString(f float32) string {
	switch {
	case f != f:
		return "NaN"
	case math.IsInf(float64(f), 1):
		return "Infinity"
	case math.IsInf(float64(f), -1):
		return "-Infinity"
	}
	return strconv.FormatFloat(float64(f), 'g', -1, 32)
}

// 最上位の /compute(ComputeCommand)。提供元は default / block / entity。
func init() {
	for _, src := range []string{"default", "block <computePos>", "entity <computeTarget>"} {
		pre := "compute " + src + " "
		named := func(c *Ctx) (string, bool) {
			id, ok := c.Arg("provider").(string)
			return id, ok
		}
		translateID := func(id string) Msg {
			id = normID(id)
			return Msg{"translate": strings.ReplaceAll(strings.Replace(id, ":", ".", 1), "/", ".")} // Identifier.toLanguageKey
		}
		invalid := func(c *Ctx, text string) error {
			if id, ok := named(c); ok {
				return fail("command.compute.result.named.invalid", translateID(id), text)
			}
			return fail("command.compute.result.unnamed.invalid", text)
		}
		exact := func(c *Ctx, v int) {
			if id, ok := named(c); ok {
				c.Src.SendSuccess(translate("command.compute.result.named.exact", translateID(id), int32(v)), false)
				return
			}
			c.Src.SendSuccess(translate("command.compute.result.unnamed.exact", int32(v)), false)
		}
		register(pre+"integer <provider>", func(c *Ctx) (int, error) {
			if c.Has("computeTarget") {
				if _, err := c.Entity("computeTarget"); err != nil {
					return 0, err
				}
			}
			v, ok, err := evalI(c.Arg("provider"))
			if err != nil {
				return 0, err
			}
			if !ok {
				return 0, invalid(c, arithMsg)
			}
			exact(c, int(v))
			return int(v), nil
		})
		fl := func(c *Ctx) (int, error) {
			if c.Has("computeTarget") {
				if _, err := c.Entity("computeTarget"); err != nil {
					return 0, err
				}
			}
			scale := float32(1)
			if c.Has("scale") {
				scale = c.Float("scale")
			}
			v, _, err := evalF(c.Arg("provider"))
			if err != nil {
				return 0, err
			}
			if !isFinite32(v) {
				return 0, invalid(c, javaFloatString(v))
			}
			r := int(math.Floor(float64(v * scale)))
			if float32(r) == v {
				exact(c, r)
			} else if id, ok := named(c); ok {
				c.Src.SendSuccess(translate("command.compute.result.named.rounded", translateID(id), v, int32(r)), false)
			} else {
				c.Src.SendSuccess(translate("command.compute.result.unnamed.rounded", v, int32(r)), false)
			}
			return r, nil
		}
		register(pre+"float <provider>", fl)
		register(pre+"float <provider> <scale>", fl)
	}
}
