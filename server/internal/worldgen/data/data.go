// Package data はバニラ 26.3 のデータ生成器が出力した worldgen 定義(JSON)を埋め込む。
// 再生成は tools/pack_worldgen.py を参照。
package data

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"sync"
)

//go:embed worldgen.json.gz
var packed []byte

var (
	once  sync.Once
	files map[string]json.RawMessage
)

func load() {
	r, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		panic(err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(b, &files); err != nil {
		panic(err)
	}
}

// Get は "noise/continentalness" のようなパスの JSON を返す。
func Get(path string) (json.RawMessage, bool) {
	once.Do(load)
	v, ok := files[path]
	return v, ok
}

// Keys は全パスを返す(順不同)。
func Keys() []string {
	once.Do(load)
	ks := make([]string, 0, len(files))
	for k := range files {
		ks = append(ks, k)
	}
	return ks
}
