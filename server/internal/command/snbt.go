package command

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// SNBT(文字列形式の NBT)の読み取り。値は nbt パッケージの型(int8 int16 int32 int64 float32 float64 string []any map[string]any []byte []int32 []int64)。

func isUnquotedChar(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_' || c == '-' || c == '.' || c == '+'
}

func parseCompoundSNBT(r *Reader) (map[string]any, *SyntaxError) {
	r.SkipWhitespace()
	if !r.CanRead() || r.Peek() != '{' {
		return nil, r.Err("argument.nbt.expected.compound")
	}
	v, err := parseSNBTValue(r)
	if err != nil {
		return nil, err
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, r.Err("argument.nbt.expected.compound")
	}
	return m, nil
}

// snbtKind は直前に読んだ値の種類(0 その他、1 数値らしい語、2 それ以外の語)。区切りがないときの「期待」の文言を決める。
var snbtKind int

func litErr(r *Reader, lit string) *SyntaxError { return r.Err("argument.literal.incorrect", lit) }

// afterValue は値のあと(空白を飛ばした先)が区切り(, や閉じ)でないときのエラー。
func afterValue(r *Reader, wsSkipped bool) *SyntaxError {
	switch {
	case !wsSkipped && snbtKind == 1:
		return litErr(r, ".")
	case !wsSkipped && snbtKind == 2:
		return litErr(r, "(")
	}
	return litErr(r, ",")
}

func parseSNBTValue(r *Reader) (any, *SyntaxError) {
	r.SkipWhitespace()
	snbtKind = 0
	if !r.CanRead() {
		return nil, r.Err("snbt.parser.expected_unquoted_string")
	}
	switch c := r.Peek(); {
	case c == '{':
		return parseSNBTCompound(r)
	case c == '[':
		return parseSNBTList(r)
	case isQuote(c):
		s, err := r.ReadQuoted()
		if err != nil {
			return nil, r.Err("snbt.parser.invalid_string_contents")
		}
		return s, nil
	}
	start := r.Pos
	for r.CanRead() && isUnquotedChar(r.Peek()) {
		r.Skip()
	}
	s := r.In[start:r.Pos]
	if s == "" {
		return nil, r.Err("snbt.parser.expected_unquoted_string")
	}
	v := snbtScalar(s)
	if _, isStr := v.(string); isStr {
		snbtKind = 2
	} else if s != "true" && s != "false" {
		snbtKind = 1
	}
	if c := s[0]; (c >= '0' && c <= '9' || c == '-' || c == '+' || c == '.') && snbtKind == 2 {
		snbtKind = 1
	}
	return v, nil
}

func parseSNBTCompound(r *Reader) (any, *SyntaxError) {
	r.Skip() // {
	out := map[string]any{}
	r.SkipWhitespace()
	for r.CanRead() && r.Peek() != '}' {
		start := r.Pos
		var key string
		if r.CanRead() && isQuote(r.Peek()) {
			k, err := r.ReadQuoted()
			if err != nil {
				return nil, err
			}
			key = k
		} else {
			key = r.ReadUnquoted()
		}
		if key == "" {
			r.Pos = start
			return nil, litErr(r, "\"")
		}
		r.SkipWhitespace()
		if !r.CanRead() || r.Peek() != ':' {
			return nil, litErr(r, ":")
		}
		r.Skip()
		v, err := parseSNBTValue(r)
		if err != nil {
			return nil, err
		}
		out[key] = v
		p0 := r.Pos
		r.SkipWhitespace()
		if r.CanRead() && r.Peek() == ',' {
			r.Skip()
			r.SkipWhitespace()
			if !r.CanRead() || (r.Peek() != '}' && r.Peek() != '"' && r.Peek() != '\'' && !isUnquotedChar(r.Peek())) {
				return nil, litErr(r, "\"")
			}
			continue
		}
		if !r.CanRead() || r.Peek() != '}' {
			return nil, afterValue(r, r.Pos != p0)
		}
		break
	}
	r.SkipWhitespace()
	if !r.CanRead() {
		return nil, litErr(r, "\"")
	}
	if err := r.Expect('}'); err != nil {
		return nil, err
	}
	return out, nil
}

func parseSNBTList(r *Reader) (any, *SyntaxError) {
	r.Skip() // [
	r.SkipWhitespace()
	// 配列 [B; [I; [L;
	if r.CanReadN(2) && r.In[r.Pos+1] == ';' && (r.Peek() == 'B' || r.Peek() == 'I' || r.Peek() == 'L') {
		kind := r.Peek()
		r.Pos += 2
		var vals []any
		r.SkipWhitespace()
		for r.CanRead() && r.Peek() != ']' {
			v, err := parseSNBTValue(r)
			if err != nil {
				return nil, err
			}
			vals = append(vals, v)
			r.SkipWhitespace()
			if r.CanRead() && r.Peek() == ',' {
				r.Skip()
				r.SkipWhitespace()
				continue
			}
			break
		}
		if err := r.Expect(']'); err != nil {
			return nil, err
		}
		switch kind {
		case 'B':
			out := make([]byte, 0, len(vals))
			for _, v := range vals {
				n, ok := asInt(v)
				if !ok {
					return nil, r.Err("snbt.parser.invalid_array_element_type")
				}
				out = append(out, byte(n))
			}
			return out, nil
		case 'I':
			out := make([]int32, 0, len(vals))
			for _, v := range vals {
				n, ok := asInt(v)
				if !ok {
					return nil, r.Err("snbt.parser.invalid_array_element_type")
				}
				out = append(out, int32(n))
			}
			return out, nil
		}
		out := make([]int64, 0, len(vals))
		for _, v := range vals {
			n, ok := asInt(v)
			if !ok {
				return nil, r.Err("snbt.parser.invalid_array_element_type")
			}
			out = append(out, n)
		}
		return out, nil
	}
	out := []any{}
	if !r.CanRead() || r.Peek() == '}' {
		return nil, litErr(r, "B")
	}
	for r.CanRead() && r.Peek() != ']' {
		v, err := parseSNBTValue(r)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		p0 := r.Pos
		r.SkipWhitespace()
		if r.CanRead() && r.Peek() == ',' {
			r.Skip()
			r.SkipWhitespace()
			continue
		}
		if !r.CanRead() || r.Peek() != ']' {
			return nil, afterValue(r, r.Pos != p0)
		}
		break
	}
	if err := r.Expect(']'); err != nil {
		return nil, err
	}
	return out, nil
}

func asInt(v any) (int64, bool) {
	switch x := v.(type) {
	case int8:
		return int64(x), true
	case int16:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	}
	return 0, false
}

func snbtScalar(s string) any {
	switch s {
	case "true":
		return int8(1)
	case "false":
		return int8(0)
	}
	t := strings.ReplaceAll(s, "_", "")
	if len(t) > 1 {
		last := t[len(t)-1]
		body := t[:len(t)-1]
		switch last {
		case 'b', 'B':
			if v, ok := parseIntSNBT(body); ok && v >= math.MinInt8 && v <= math.MaxUint8 {
				return int8(v)
			}
		case 's', 'S':
			if v, ok := parseIntSNBT(body); ok && v >= math.MinInt16 && v <= math.MaxUint16 {
				return int16(v)
			}
		case 'l', 'L':
			if v, ok := parseIntSNBT(body); ok {
				return v
			}
		case 'f', 'F':
			if v, err := strconv.ParseFloat(body, 32); err == nil && isFloatText(body) {
				return float32(v)
			}
		case 'd', 'D':
			if v, err := strconv.ParseFloat(body, 64); err == nil && isFloatText(body) {
				return v
			}
		}
	}
	if v, ok := parseIntSNBT(t); ok && v >= math.MinInt32 && v <= math.MaxInt32 {
		return int32(v)
	}
	if isFloatText(t) {
		if v, err := strconv.ParseFloat(t, 64); err == nil && !math.IsInf(v, 0) {
			return v
		}
	}
	return s
}

func parseIntSNBT(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	neg := false
	b := s
	if b[0] == '-' || b[0] == '+' {
		neg = b[0] == '-'
		b = b[1:]
	}
	base := 10
	if len(b) > 2 && b[0] == '0' && (b[1] == 'x' || b[1] == 'X') {
		base, b = 16, b[2:]
	} else if len(b) > 2 && b[0] == '0' && (b[1] == 'b' || b[1] == 'B') {
		base, b = 2, b[2:]
	}
	v, err := strconv.ParseInt(b, base, 64)
	if err != nil {
		u, err2 := strconv.ParseUint(b, base, 64)
		if err2 != nil {
			return 0, false
		}
		v = int64(u)
	}
	if neg {
		v = -v
	}
	return v, true
}

func isFloatText(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[i] == '-' || s[i] == '+' {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '-' || s[i] == '+') {
			i++
		}
		ed := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			ed++
		}
		if ed == 0 {
			return false
		}
	}
	return i == len(s)
}

// nbtSubset は NbtUtils.compareNbt(部分一致): want の中身が have に含まれるか。
func nbtSubset(want, have any) bool {
	switch w := want.(type) {
	case map[string]any:
		h, ok := have.(map[string]any)
		if !ok {
			return false
		}
		for k, wv := range w {
			hv, ok := h[k]
			if !ok || !nbtSubset(wv, hv) {
				return false
			}
		}
		return true
	case []any:
		h, ok := have.([]any)
		if !ok {
			return false
		}
		if len(w) == 0 {
			return len(h) == 0
		}
		for _, wv := range w {
			found := false
			for _, hv := range h {
				if nbtSubset(wv, hv) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	return nbtEqual(want, have)
}

func nbtEqual(a, b any) bool {
	switch x := a.(type) {
	case int8, int16, int32, int64, float32, float64, string:
		return a == b
	case []byte:
		y, ok := b.([]byte)
		return ok && string(x) == string(y)
	case []int32:
		y, ok := b.([]int32)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if x[i] != y[i] {
				return false
			}
		}
		return true
	case []int64:
		y, ok := b.([]int64)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if x[i] != y[i] {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !nbtEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			if !nbtEqual(v, y[k]) {
				return false
			}
		}
		return true
	}
	return false
}

// snbtString は NBT を SNBT 文字列にする(キーは辞書順ではなくバニラの TextComponentTagVisitor 風に整列)。
func snbtString(v any) string {
	switch x := v.(type) {
	case int8:
		return strconv.Itoa(int(x)) + "b"
	case int16:
		return strconv.Itoa(int(x)) + "s"
	case int32:
		return strconv.Itoa(int(x))
	case int64:
		return strconv.FormatInt(x, 10) + "L"
	case float32:
		return javaFloat(x) + "f"
	case float64:
		return javaDouble(x) + "d"
	case string:
		return quoteSNBT(x)
	case []byte:
		var b strings.Builder
		b.WriteString("[B;")
		for i, c := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.Itoa(int(int8(c))) + "B")
		}
		b.WriteByte(']')
		return b.String()
	case []int32:
		var b strings.Builder
		b.WriteString("[I;")
		for i, c := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.Itoa(int(c)))
		}
		b.WriteByte(']')
		return b.String()
	case []int64:
		var b strings.Builder
		b.WriteString("[L;")
		for i, c := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.FormatInt(c, 10) + "L")
		}
		b.WriteByte(']')
		return b.String()
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = snbtString(e)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = snbtKey(k) + ":" + snbtString(x[k])
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	return ""
}

func snbtKey(k string) string {
	if k != "" {
		ok := true
		for i := 0; i < len(k); i++ {
			c := k[i]
			if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_' || c == '-' || c == '.' || c == '+') {
				ok = false
			}
		}
		if ok {
			return k
		}
	}
	return quoteSNBT(k)
}

func quoteSNBT(s string) string {
	q := byte('"')
	if strings.Contains(s, `"`) && !strings.Contains(s, "'") {
		q = '\''
	}
	var b strings.Builder
	b.WriteByte(q)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' || c == q {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	b.WriteByte(q)
	return b.String()
}
