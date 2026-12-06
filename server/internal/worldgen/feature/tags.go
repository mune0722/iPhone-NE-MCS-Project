package feature

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"strings"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

//go:embed tags.json.gz
var tagsGz []byte

var (
	tagsOnce sync.Once
	tagData  struct {
		Block map[string][]string `json:"block"`
		Fluid map[string][]string `json:"fluid"`
	}
	tagMu    sync.Mutex
	blockTag = map[string][]bool{} // タグ名 → 状態番号ごとの所属
)

func loadTags() {
	r, err := gzip.NewReader(bytes.NewReader(tagsGz))
	if err != nil {
		panic(err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(b, &tagData); err != nil {
		panic(err)
	}
}

// BlockTag はブロックタグ("minecraft:stone_ore_replaceables" でも "stone_ore_replaceables" でもよい)に属する状態の表(状態番号で引く)。
func BlockTag(name string) []bool {
	name = strings.TrimPrefix(strings.TrimPrefix(name, "#"), "minecraft:")
	tagsOnce.Do(loadTags)
	tagMu.Lock()
	defer tagMu.Unlock()
	if t, ok := blockTag[name]; ok {
		return t
	}
	vals, ok := tagData.Block[name]
	if !ok {
		panic("feature: 未知のブロックタグ " + name)
	}
	t := make([]bool, len(blockstate.States))
	for _, v := range vals {
		b, ok := blockstate.Blocks[v]
		if !ok {
			continue
		}
		for id := b.MinID; id <= b.MaxID; id++ {
			t[id] = true
		}
	}
	blockTag[name] = t
	return t
}

// FluidTag は流体タグに属する流体の名前の集合。
func FluidTag(name string) map[string]bool {
	name = strings.TrimPrefix(strings.TrimPrefix(name, "#"), "minecraft:")
	tagsOnce.Do(loadTags)
	vals, ok := tagData.Fluid[name]
	if !ok {
		panic("feature: 未知の流体タグ " + name)
	}
	m := map[string]bool{}
	for _, v := range vals {
		m[v] = true
	}
	return m
}

// BlockTagList はブロックタグの要素(名前、タグ JSON の並びのまま。HolderSet.getRandomElement の対象)。
func BlockTagList(name string) []string {
	name = strings.TrimPrefix(strings.TrimPrefix(name, "#"), "minecraft:")
	tagsOnce.Do(loadTags)
	vals, ok := tagData.Block[name]
	if !ok {
		panic("feature: 未知のブロックタグ " + name)
	}
	return vals
}
