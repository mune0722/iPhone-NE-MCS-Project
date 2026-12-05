// Package item はアイテムの性質のうち、サーバーの判定に使うもの(今は道具の規則)。
// tools.json.gz は tools/gen_tools.py でバニラのデータから作る。
package item

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"strings"
)

//go:embed tools.json.gz
var toolsGz []byte

type rule struct {
	Blocks  []string `json:"blocks"`
	Correct *bool    `json:"correct"`
	Speed   *float64 `json:"speed"`
}

type tool struct {
	Rules        []rule  `json:"rules"`
	DefaultSpeed float64 `json:"default_speed"`
}

var (
	tools   map[string]tool
	tagSets map[string]map[string]bool
)

func init() {
	r, err := gzip.NewReader(bytes.NewReader(toolsGz))
	if err != nil {
		panic(err)
	}
	b, _ := io.ReadAll(r)
	var d struct {
		Tools map[string]tool     `json:"tools"`
		Tags  map[string][]string `json:"tags"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		panic(err)
	}
	tools = d.Tools
	tagSets = map[string]map[string]bool{}
	for t, list := range d.Tags {
		m := map[string]bool{}
		for _, n := range list {
			m[n] = true
		}
		tagSets[t] = m
	}
}

func matches(blocks []string, block string) bool {
	for _, b := range blocks {
		if strings.HasPrefix(b, "#") {
			if tagSets[b[1:]][block] {
				return true
			}
		} else if b == block {
			return true
		}
	}
	return false
}

// IsCorrectToolForDrops は Tool.isCorrectForDrops(道具の規則で、そのブロックから物が出るか)。
// 道具でないアイテム(tool コンポーネントなし)は false。
func IsCorrectToolForDrops(item, block string) bool {
	t, ok := tools[item]
	if !ok {
		return false
	}
	for _, r := range t.Rules {
		if r.Correct != nil && matches(r.Blocks, block) {
			return *r.Correct
		}
	}
	return false
}

// HasCorrectToolForDrops は Player.hasCorrectToolForDrops:道具が要らないブロックなら常に true。
func HasCorrectToolForDrops(item, block string, needsTool bool) bool {
	return !needsTool || IsCorrectToolForDrops(item, block)
}

// DestroySpeed は Tool.getMiningSpeed(合う規則の速度、なければ既定の速度、道具でなければ 1)。
func DestroySpeed(item, block string) float32 {
	t, ok := tools[item]
	if !ok {
		return 1
	}
	for _, r := range t.Rules {
		if r.Speed != nil && matches(r.Blocks, block) {
			return float32(*r.Speed)
		}
	}
	return float32(t.DefaultSpeed)
}

// DestroyProgress は BlockBehaviour.getDestroyProgress の 1 tick あたりの進み(効率・採掘速度上昇・水中・空中の補正は呼ぶ側)。
func DestroyProgress(item, block string, hardness float32, needsTool bool, speedFactor float32) float32 {
	if hardness == -1 {
		return 0
	}
	div := float32(100)
	if HasCorrectToolForDrops(item, block, needsTool) {
		div = 30
	}
	return DestroySpeed(item, block) * speedFactor / hardness / div
}
