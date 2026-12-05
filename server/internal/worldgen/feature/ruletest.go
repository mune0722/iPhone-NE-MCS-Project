package feature

import (
	"fmt"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// RuleTest は structure.templatesystem.RuleTest(ブロック状態・位置・乱数で決まる)。
type RuleTest interface {
	Test(s uint16, y int32, r Random) bool
}

type ruleFunc func(s uint16, y int32, r Random) bool

func (f ruleFunc) Test(s uint16, y int32, r Random) bool { return f(s, y, r) }

// ParseState は BlockState の JSON(文字列 "minecraft:stone" / "name[a=b]" か {"Name":..., "Properties":{...}})から状態番号を得る。
func ParseState(v any) uint16 {
	switch t := v.(type) {
	case string:
		id, ok := blockstate.Parse(t)
		if !ok {
			panic("feature: 未知のブロック状態 " + t)
		}
		return uint16(id)
	case map[string]any:
		name, _ := t["id"].(string)
		if name == "" {
			name, _ = t["Name"].(string)
		}
		props := map[string]string{}
		p, ok := t["properties"].(map[string]any)
		if !ok {
			p, ok = t["Properties"].(map[string]any)
		}
		if ok {
			for k, v := range p {
				props[k] = fmt.Sprint(v)
			}
		}
		id, ok := blockstate.ID(name, props)
		if !ok {
			panic("feature: 未知のブロック状態 " + name)
		}
		return uint16(id)
	}
	panic("feature: ブロック状態の形")
}

// ParseRuleTest は RuleTest の JSON(predicate_type)を読む。
func ParseRuleTest(v any) RuleTest {
	m := asMap(v)
	pt, _ := m["predicate_type"].(string)
	switch ns(pt) {
	case "always_true":
		return ruleFunc(func(uint16, int32, Random) bool { return true })
	case "block_match":
		name := m["block"].(string)
		return ruleFunc(func(s uint16, _ int32, _ Random) bool { return blockstate.States[s].Block == name })
	case "blockstate_match":
		want := ParseState(m["block_state"])
		return ruleFunc(func(s uint16, _ int32, _ Random) bool { return s == want })
	case "tag_match":
		tag := BlockTag(m["tag"].(string))
		return ruleFunc(func(s uint16, _ int32, _ Random) bool { return tag[s] })
	case "random_block_match":
		name := m["block"].(string)
		p := float32(asFloat(m["probability"]))
		return ruleFunc(func(s uint16, _ int32, r Random) bool {
			return blockstate.States[s].Block == name && r.NextFloat() < p
		})
	case "random_blockstate_match":
		want := ParseState(m["block_state"])
		p := float32(asFloat(m["probability"]))
		return ruleFunc(func(s uint16, _ int32, r Random) bool { return s == want && r.NextFloat() < p })
	case "height_match":
		lo, hi := asInt(m["min_inclusive"]), asInt(m["max_inclusive"])
		return ruleFunc(func(_ uint16, y int32, _ Random) bool { return lo <= y && y <= hi })
	case "not":
		inner := ParseRuleTest(m["rule"])
		return ruleFunc(func(s uint16, y int32, r Random) bool { return !inner.Test(s, y, r) })
	case "all_of":
		var rs []RuleTest
		for _, e := range asList(m["rules"]) {
			rs = append(rs, ParseRuleTest(e))
		}
		return ruleFunc(func(s uint16, y int32, r Random) bool {
			for _, t := range rs {
				if !t.Test(s, y, r) {
					return false
				}
			}
			return true
		})
	case "any_of":
		var rs []RuleTest
		for _, e := range asList(m["rules"]) {
			rs = append(rs, ParseRuleTest(e))
		}
		return ruleFunc(func(s uint16, y int32, r Random) bool {
			for _, t := range rs {
				if t.Test(s, y, r) {
					return true
				}
			}
			return false
		})
	}
	panic("feature: 未対応の RuleTest " + pt)
}
