package command

import (
	"sort"
	"strconv"
)

// NbtUtils.toPrettyComponent(TextComponentTagVisitor("") + RichStyling)の移植。
// ・キーは並べ替えない(sortKeys は LOGGER.isDebugEnabled)ので、Java の HashMap の並び(バケット順)に合わせる。
//   同じバケットに入るキーの順は挿入順だが、こちらには挿入順が無いのでキーの昇順で代用する(推測)。
// ・128 要素を超える配列・リストは <...> で畳む。深さ 64 以上は {<...>} / [<...>]。

type prettyVisitor struct {
	parts []any
	depth int
}

func prettyNBT(v any) Msg {
	pv := &prettyVisitor{}
	pv.visit(v)
	return Msg{"text": "", "extra": pv.parts}
}

func (p *prettyVisitor) lit(s string) { p.parts = append(p.parts, Msg{"text": s}) }
func (p *prettyVisitor) styled(s, color string) {
	p.parts = append(p.parts, Msg{"text": s, "color": color})
}
func (p *prettyVisitor) suffix(s string) { p.styled(s, "red") }
func (p *prettyVisitor) number(s string) { p.styled(s, "gold") }
func (p *prettyVisitor) folded()         { p.styled("<...>", "gray") }
func (p *prettyVisitor) sep()            { p.lit(","); p.lit(" ") }

// javaHashOrder は HashMap<String, _> の反復順(バケット番号、同じバケットはキーの昇順)。
func javaHashOrder(keys []string) []string { return javaHashOrderFn(keys, javaStringHash) }

// javaHashOrderFn は hashCode を指定できる版(Identifier のキーなど)。
func javaHashOrderFn(keys []string, hash func(string) int32) []string {
	cap := 16
	for len(keys) > cap*3/4 {
		cap *= 2
	}
	bucket := func(k string) uint32 {
		h := uint32(hash(k))
		return (h ^ h>>16) & uint32(cap-1)
	}
	out := append([]string(nil), keys...)
	sort.Slice(out, func(i, j int) bool {
		bi, bj := bucket(out[i]), bucket(out[j])
		if bi != bj {
			return bi < bj
		}
		return out[i] < out[j]
	})
	return out
}

func (p *prettyVisitor) sub(v any) {
	p.depth++
	p.visit(v)
	p.depth--
}

func (p *prettyVisitor) visit(v any) {
	switch x := v.(type) {
	case string:
		q := quoteSNBT(x)
		p.lit(q[:1])
		p.styled(q[1:len(q)-1], "green")
		p.lit(q[:1])
	case int8:
		p.number(strconv.Itoa(int(x)))
		p.suffix("b")
	case int16:
		p.number(strconv.Itoa(int(x)))
		p.suffix("s")
	case int32:
		p.number(strconv.Itoa(int(x)))
	case int64:
		p.number(strconv.FormatInt(x, 10))
		p.suffix("L")
	case float32:
		p.number(javaFloat(x))
		p.suffix("f")
	case float64:
		p.number(javaDouble(x))
		p.suffix("d")
	case []byte:
		p.array("B", len(x), func(i int) { p.number(strconv.Itoa(int(int8(x[i])))); p.suffix("b") })
	case []int32:
		p.array("I", len(x), func(i int) { p.number(strconv.Itoa(int(x[i]))) })
	case []int64:
		p.array("L", len(x), func(i int) { p.number(strconv.FormatInt(x[i], 10)); p.suffix("L") })
	case []any:
		p.list(x)
	case map[string]any:
		p.compound(x)
	}
}

func (p *prettyVisitor) array(prefix string, n int, elem func(i int)) {
	p.lit("[")
	p.suffix(prefix)
	p.lit(";")
	for i := 0; i < n && i < 128; i++ {
		p.lit(" ")
		elem(i)
		if i != n-1 {
			p.lit(",")
		}
	}
	if n > 128 {
		p.folded()
	}
	p.lit("]")
}

func (p *prettyVisitor) list(x []any) {
	if len(x) == 0 {
		p.lit("[")
		p.lit("]")
		return
	}
	if p.depth >= 64 {
		p.lit("[")
		p.folded()
		p.lit("]")
		return
	}
	wrap := false
	if len(x) >= 8 {
		wrap = false
	} else {
		for _, e := range x {
			switch e.(type) {
			case int8, int16, int32, int64, float32, float64:
			default:
				wrap = true
			}
		}
	}
	p.lit("[")
	if !wrap {
		for i, e := range x {
			if i != 0 {
				p.sep()
			}
			p.sub(e)
		}
		p.lit("]")
		return
	}
	p.lit("") // 字下げ(空)
	for i := 0; i < len(x) && i < 128; i++ {
		p.lit(" ")
		p.sub(x[i])
		if i != len(x)-1 {
			p.lit(",")
			p.lit(" ")
		}
	}
	if len(x) > 128 {
		p.lit("")
		p.folded()
	}
	p.lit("]")
}

func (p *prettyVisitor) compound(x map[string]any) {
	if len(x) == 0 {
		p.lit("{")
		p.lit("}")
		return
	}
	if p.depth >= 64 {
		p.lit("{")
		p.folded()
		p.lit("}")
		return
	}
	p.lit("{")
	keys := make([]string, 0, len(x))
	for k := range x {
		keys = append(keys, k)
	}
	keys = javaHashOrder(keys)
	for i, k := range keys {
		p.lit("") // 字下げ(空)
		if isSimpleKey(k) {
			p.styled(k, "aqua")
		} else {
			q := quoteSNBT(k)
			p.parts = append(p.parts, Msg{"text": q[:1], "extra": []any{Msg{"text": q[1 : len(q)-1], "color": "aqua"}, Msg{"text": q[:1]}}})
		}
		p.lit(":")
		p.lit(" ")
		p.sub(x[k])
		if i != len(keys)-1 {
			p.lit(",")
			p.lit(" ")
		}
	}
	p.lit("}")
}

func isSimpleKey(k string) bool {
	if k == "" {
		return false
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '.' || c == '_' || c == '+' || c == '-') {
			return false
		}
	}
	return true
}
