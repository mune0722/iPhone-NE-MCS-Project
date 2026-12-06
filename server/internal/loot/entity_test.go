package loot

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// 本物のバニラサーバー(シード -3544389584586377200)で /kill した豚・牛・鶏のドロップの列と一致する。
func TestEntityLootOracle(t *testing.T) {
	b, err := os.ReadFile("testdata/oracle_entity.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string][][][2]string
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	seq := NewSequences(-3544389584586377200)
	// 記録したワールドでは、豚を 4 匹・牛を 1 匹、先に倒していた(乱数列がその分進んでいる)
	skip := map[string]int{"pig": 4, "cow": 1, "chicken": 0}
	for _, kind := range []string{"pig", "cow", "chicken"} {
		name := "minecraft:entities/" + kind
		for i := 0; i < skip[kind]; i++ {
			EntityDrops(name, seq.Get(name), &EntityCtx{})
		}
		for i, w := range want[kind] {
			got, err := EntityDrops(name, seq.Get(name), &EntityCtx{})
			if err != nil {
				t.Fatal(err)
			}
			var gs, ws []string
			for _, s := range got {
				gs = append(gs, fmt.Sprintf("%d %s", s.Count, s.Item))
			}
			for _, x := range w {
				ws = append(ws, x[0]+" minecraft:"+x[1])
			}
			// 順番はバニラのエンティティの並びなので、集合で比べる
			if fmt.Sprint(sorted(gs)) != fmt.Sprint(sorted(ws)) {
				t.Fatalf("%s %d: got %v want %v", kind, i, gs, ws)
			}
		}
	}
}

func sorted(s []string) []string {
	o := append([]string(nil), s...)
	for i := range o {
		for j := i + 1; j < len(o); j++ {
			if o[j] < o[i] {
				o[i], o[j] = o[j], o[i]
			}
		}
	}
	return o
}
