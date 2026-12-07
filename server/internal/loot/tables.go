package loot

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"

	rng "github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

//go:embed tables.json.gz
var rawTables []byte

// otherTables は blocks・entities 以外のルートテーブル(tools/gen_loot_tables.py。chests・gameplay・archaeology など)。
var otherTables map[string]map[string]any

func init() {
	zr, err := gzip.NewReader(bytes.NewReader(rawTables))
	if err != nil {
		panic(err)
	}
	if err := json.NewDecoder(zr).Decode(&otherTables); err != nil {
		panic(err)
	}
}

// AnyTable は名前(minecraft:chests/simple_dungeon の形)のルートテーブル。ブロック・エンティティのものも引ける。
func AnyTable(name string) (map[string]any, bool) {
	if t, ok := otherTables[name]; ok {
		return t, true
	}
	if t, ok := entityTables[name]; ok {
		return t, true
	}
	t, ok := d.Blocks[name]
	return t, ok
}

// HasAnyTable はその名前のルートテーブルがあるか。
func HasAnyTable(name string) bool { _, ok := AnyTable(name); return ok }

// TableSequence はテーブルの random_sequence(なければ空)。
func TableSequence(name string) string {
	t, _ := AnyTable(name)
	s, _ := t["random_sequence"].(string)
	return s
}

// TableDrops は名前のテーブルを評価する(LootTable.getRandomItems)。
func TableDrops(name string, r rng.Source, ctx *Context) ([]Stack, error) {
	t, ok := AnyTable(name)
	if !ok {
		return nil, nil
	}
	c := *ctx
	c.Rand = r
	e := &eval{ctx: &c}
	out := e.table(t)
	return out, e.err
}
