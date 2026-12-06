package command

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// SyntaxError は Brigadier の CommandSyntaxException(翻訳キーと引数、入力と位置)。
type SyntaxError struct {
	Key    string
	Args   []any
	Input  string
	Cursor int
}

func (e *SyntaxError) Error() string { return e.Key }

// Reader は Brigadier の StringReader。位置はバイト単位(Java は UTF-16 単位だが、
// コンテキストの表示は平文にすると同じなので、ここでは UTF-8 の境界だけ守る)。
type Reader struct {
	In  string
	Pos int
}

func NewReader(s string) *Reader { return &Reader{In: s} }

func (r *Reader) CanRead() bool       { return r.Pos < len(r.In) }
func (r *Reader) CanReadN(n int) bool { return r.Pos+n <= len(r.In) }
func (r *Reader) Peek() byte          { return r.In[r.Pos] }
func (r *Reader) Skip()               { r.Pos++ }
func (r *Reader) Remaining() string   { return r.In[r.Pos:] }

// Err は今の位置でのエラー(createWithContext)。
func (r *Reader) Err(key string, args ...any) *SyntaxError {
	return &SyntaxError{Key: key, Args: args, Input: r.In, Cursor: r.Pos}
}

func (r *Reader) Read() byte {
	c := r.In[r.Pos]
	r.Pos++
	return c
}

func isAllowedNumber(c byte) bool { return c >= '0' && c <= '9' || c == '.' || c == '-' }

func (r *Reader) SkipWhitespace() {
	for r.CanRead() && isWhitespace(r.Peek()) {
		r.Skip()
	}
}

func isWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == 0x0b
}

func (r *Reader) readNumberText() string {
	start := r.Pos
	for r.CanRead() && isAllowedNumber(r.Peek()) {
		r.Skip()
	}
	return r.In[start:r.Pos]
}

func (r *Reader) ReadInt() (int32, *SyntaxError) {
	start := r.Pos
	num := r.readNumberText()
	if num == "" {
		return 0, r.Err("parsing.int.expected")
	}
	v, ok := parseJavaInt(num, 32)
	if !ok {
		r.Pos = start
		return 0, r.Err("parsing.int.invalid", num)
	}
	return int32(v), nil
}

func (r *Reader) ReadLong() (int64, *SyntaxError) {
	start := r.Pos
	num := r.readNumberText()
	if num == "" {
		return 0, r.Err("parsing.long.expected")
	}
	v, ok := parseJavaInt(num, 64)
	if !ok {
		r.Pos = start
		return 0, r.Err("parsing.long.invalid", num)
	}
	return v, nil
}

// parseJavaInt は Integer.parseInt / Long.parseLong(+ は先頭のみ。ここでは - のみ許す)。
func parseJavaInt(s string, bits int) (int64, bool) {
	if s == "" || s == "-" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if !(s[i] >= '0' && s[i] <= '9' || i == 0 && s[i] == '-') {
			return 0, false
		}
	}
	v, err := strconv.ParseInt(s, 10, bits)
	return v, err == nil
}

func (r *Reader) ReadDouble() (float64, *SyntaxError) {
	start := r.Pos
	num := r.readNumberText()
	if num == "" {
		return 0, r.Err("parsing.double.expected")
	}
	v, ok := parseJavaDouble(num)
	if !ok {
		r.Pos = start
		return 0, r.Err("parsing.double.invalid", num)
	}
	return v, nil
}

func (r *Reader) ReadFloat() (float32, *SyntaxError) {
	start := r.Pos
	num := r.readNumberText()
	if num == "" {
		return 0, r.Err("parsing.float.expected")
	}
	v, ok := parseJavaDouble(num)
	if !ok {
		r.Pos = start
		return 0, r.Err("parsing.float.invalid", num)
	}
	return float32(v), nil
}

// parseJavaDouble は Double.parseDouble(読んだ文字は 0-9 . - だけ)。
func parseJavaDouble(s string) (float64, bool) {
	// Java は "1." ".5" "-.5" を受けるが "-" "." "1-2" などは NumberFormatException
	body := strings.TrimPrefix(s, "-")
	if body == "" || strings.ContainsAny(body, "-") || strings.Count(body, ".") > 1 || body == "." {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil && !math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func isAllowedInUnquoted(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_' || c == '-' || c == '.' || c == '+'
}

func (r *Reader) ReadUnquoted() string {
	start := r.Pos
	for r.CanRead() && isAllowedInUnquoted(r.Peek()) {
		r.Skip()
	}
	return r.In[start:r.Pos]
}

func isQuote(c byte) bool { return c == '"' || c == '\'' }

func (r *Reader) ReadQuoted() (string, *SyntaxError) {
	if !r.CanRead() {
		return "", nil
	}
	q := r.Peek()
	if !isQuote(q) {
		return "", r.Err("parsing.quote.expected.start")
	}
	r.Skip()
	return r.readUntil(q)
}

func (r *Reader) readUntil(term byte) (string, *SyntaxError) {
	var b strings.Builder
	escaped := false
	for r.CanRead() {
		c := r.Read()
		if escaped {
			if c == term || c == '\\' {
				b.WriteByte(c)
				escaped = false
			} else {
				r.Pos--
				return "", r.Err("parsing.quote.escape", string(rune(c)))
			}
		} else if c == '\\' {
			escaped = true
		} else if c == term {
			return b.String(), nil
		} else {
			b.WriteByte(c)
		}
	}
	return "", r.Err("parsing.quote.expected.end")
}

func (r *Reader) ReadString() (string, *SyntaxError) {
	if !r.CanRead() {
		return "", nil
	}
	if isQuote(r.Peek()) {
		r.Skip()
		return r.readUntil(r.In[r.Pos-1])
	}
	return r.ReadUnquoted(), nil
}

func (r *Reader) ReadBool() (bool, *SyntaxError) {
	start := r.Pos
	v, err := r.ReadString()
	if err != nil {
		return false, err
	}
	if v == "" {
		return false, r.Err("parsing.bool.expected")
	}
	switch v {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	r.Pos = start
	return false, r.Err("parsing.bool.invalid", v)
}

func (r *Reader) Expect(c byte) *SyntaxError {
	if !r.CanRead() || r.Peek() != c {
		return r.Err("parsing.expected", string(rune(c)))
	}
	r.Skip()
	return nil
}

// sub は UTF-8 の途中で切らないための補助(位置が文字の途中なら先頭へ戻す)。
func safeCut(s string, i int) int {
	for i > 0 && i < len(s) && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}
