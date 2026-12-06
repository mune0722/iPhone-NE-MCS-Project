// Package lang はバニラの en_us の文言で翻訳キーを文章にする(サーバーのログ用。TranslatableContents.decompose と同じ書式)。
package lang

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

//go:embed en_us.json.gz
var raw []byte

var table = func() map[string]string {
	r, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		panic(err)
	}
	b, _ := io.ReadAll(r)
	m := map[string]string{}
	if err := json.Unmarshal(b, &m); err != nil {
		panic(err)
	}
	for old, nw := range renamed {
		if v, ok := m[old]; ok {
			m[nw] = v
		}
	}
	for _, k := range removed {
		delete(m, k)
	}
	return m
}()

// Has はキーがあるか。
func Has(key string) bool { _, ok := table[key]; return ok }

// Format はキーの文言に引数を入れる(%s・%1$s・%%)。キーがなければ fallback、それもなければキーそのもの。
// 書式がおかしいときはバニラと同じく文言をそのまま返す。
func Format(key, fallback string, args []string) string {
	f, ok := table[key]
	if !ok {
		if fallback != "" {
			f = fallback
		} else {
			return key
		}
	}
	var b strings.Builder
	next := 0
	for i := 0; i < len(f); i++ {
		c := f[i]
		if c != '%' {
			b.WriteByte(c)
			continue
		}
		if i+1 < len(f) && f[i+1] == '%' {
			b.WriteByte('%')
			i++
			continue
		}
		// %s または %n$s
		j := i + 1
		for j < len(f) && f[j] >= '0' && f[j] <= '9' {
			j++
		}
		idx := -1
		if j < len(f) && f[j] == '$' && j > i+1 {
			n, _ := strconv.Atoi(f[i+1 : j])
			idx = n - 1
			j++
		}
		if j >= len(f) || f[j] != 's' {
			return f // 書式エラー(TranslatableFormatException)はそのまま
		}
		if idx < 0 {
			idx = next
			next++
		}
		if idx >= 0 && idx < len(args) {
			b.WriteString(args[idx])
		} else if idx >= len(args) {
			return f
		}
		i = j
	}
	return b.String()
}
