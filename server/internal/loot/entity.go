package loot

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"

	rng "github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

//go:embed entities.json.gz
var rawEntities []byte

// entityTables は loot_table/entities/** のテーブル(tools/gen_loot_entities.py)。
var entityTables map[string]map[string]any

func init() {
	zr, err := gzip.NewReader(bytes.NewReader(rawEntities))
	if err != nil {
		panic(err)
	}
	if err := json.NewDecoder(zr).Decode(&entityTables); err != nil {
		panic(err)
	}
}

// EntityCtx は生き物が倒れたときのルートテーブルに渡す情報(LootContextParamSets.ENTITY)。
type EntityCtx struct {
	OnFire       bool   // this の is_on_fire
	IsSheep      bool   // this が羊(components の sheep/color と type_specific/sheep)
	SheepColor   string // "white" など
	Sheared      bool
	HasAttacker  bool // direct_attacker がいる
	SmeltsLoot   bool // direct_attacker の主手が smelts_loot のエンチャントつき
	PlayerKilled bool // LAST_DAMAGE_PLAYER がある(killed_by_player)
	Looting      int  // attacker の略奪レベル(ATTACKING_ENTITY が生き物のとき)
	// Smelt は furnace_smelt(かまどのレシピの結果。なければ false)
	Smelt func(item string) (string, bool)
}

// HasEntityTable はそのエンティティのテーブルがあるか(name は minecraft:entities/pig の形)。
func HasEntityTable(name string) bool {
	_, ok := entityTables[name]
	return ok
}

// EntityDrops は生き物のルートテーブルを評価する(LootTable.getRandomItems)。rand はテーブルの乱数列(random_sequence)。
func EntityDrops(name string, r rng.Source, ec *EntityCtx) ([]Stack, error) {
	t, ok := entityTables[name]
	if !ok {
		return nil, nil
	}
	e := &eval{ctx: &Context{Rand: r, Entity: ec}}
	out := e.table(t)
	return out, e.err
}

func refName(v any) string { s, _ := v.(string); return s }

// runRef は loot_table エントリ(別のテーブルを同じ乱数で評価し、エントリの修飾子をかける)。
func (e *eval) runRef(name string, fns []map[string]any, sink func(Stack)) {
	t, ok := entityTables[name]
	if !ok {
		e.fail("知らないテーブルの参照: %s", name)
		return
	}
	for _, s := range e.table(t) {
		sink(e.applyAll(fns, s))
	}
}

// condEntity はエンティティ用の条件(ok が false なら共通の処理に任せる)。
func (e *eval) condEntity(m map[string]any) (res, ok bool) {
	ec := e.ctx.Entity
	switch typ(m) {
	case "entity_properties":
		var who string
		who, _ = m["entity"].(string)
		pred, _ := m["predicate"].(map[string]any)
		switch who {
		case "this":
			return e.thisMatches(pred, ec), true
		case "direct_attacker":
			if !ec.HasAttacker {
				return false, true
			}
			return e.attackerMatches(pred, ec), true
		}
		e.fail("未対応の entity_properties の対象: %v", who)
		return false, true
	case "killed_by_player":
		return ec.PlayerKilled, true
	}
	return false, false
}

func (e *eval) thisMatches(pred map[string]any, ec *EntityCtx) bool {
	for k, v := range pred {
		switch k {
		case "minecraft:flags":
			for fk, fv := range v.(map[string]any) {
				if fk != "is_on_fire" {
					e.fail("未対応の flags: %s", fk)
					return false
				}
				if b, _ := fv.(bool); b != ec.OnFire {
					return false
				}
			}
		case "minecraft:components":
			for ck, cv := range v.(map[string]any) {
				if ck != "minecraft:sheep/color" {
					e.fail("未対応の components: %s", ck)
					return false
				}
				if !ec.IsSheep || cv != ec.SheepColor {
					return false
				}
			}
		case "minecraft:type_specific/sheep":
			if !ec.IsSheep {
				return false
			}
			for sk, sv := range v.(map[string]any) {
				if sk != "sheared" {
					e.fail("未対応の type_specific/sheep: %s", sk)
					return false
				}
				if b, _ := sv.(bool); b != ec.Sheared {
					return false
				}
			}
		default:
			e.fail("未対応の entity_properties の predicate: %s", k)
			return false
		}
	}
	return true
}

func (e *eval) attackerMatches(pred map[string]any, ec *EntityCtx) bool {
	for k, v := range pred {
		if k != "minecraft:equipment" {
			e.fail("未対応の attacker の predicate: %s", k)
			return false
		}
		for slot, sv := range v.(map[string]any) {
			if slot != "mainhand" {
				e.fail("未対応の装備のスロット: %s", slot)
				return false
			}
			pp, _ := sv.(map[string]any)["predicates"].(map[string]any)
			for pk, pv := range pp {
				if pk != "minecraft:enchantments" {
					e.fail("未対応の装備の条件: %s", pk)
					return false
				}
				for _, en := range pv.([]any) {
					if em := en.(map[string]any); em["enchantments"] != "#minecraft:smelts_loot" {
						e.fail("未対応のエンチャントの条件: %v", em["enchantments"])
						return false
					} else if !ec.SmeltsLoot {
						return false
					}
				}
			}
		}
	}
	return true
}

// applyEntity はエンティティ用の関数(furnace_smelt・enchanted_count_increase)。
func (e *eval) applyEntity(f map[string]any, s Stack) (Stack, bool) {
	ec := e.ctx.Entity
	switch typ(f) {
	case "furnace_smelt":
		if s.Count > 0 && ec.Smelt != nil {
			if out, ok := ec.Smelt(s.Item); ok {
				s.Item = out
			}
		}
		return s, true
	case "enchanted_count_increase":
		if f["enchantment"] != "minecraft:looting" {
			e.fail("未対応の enchanted_count_increase: %v", f["enchantment"])
			return s, true
		}
		if lv := ec.Looting; lv > 0 {
			v := float32(lv) * float32(e.floatOf(f["count"]))
			s.Count += int(math.Floor(float64(v) + 0.5)) // Math.round(float)
			if lim := int(num(f["limit"])); lim > 0 && s.Count > lim {
				s.Count = lim
			}
		}
		return s, true
	}
	return s, false
}

var _ = fmt.Sprintf
