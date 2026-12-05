// Package blockstate はバニラ 26.3 の全ブロック状態(35,723 種類)とその性質。
// データは tools/vanilla-dump/DumpStates.java でバニラから取り出したもの。
package blockstate

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

//go:embed states.json.gz
var raw []byte

type Fluid struct {
	Type    string `json:"type"`
	Amount  int    `json:"amount"`
	Source  bool   `json:"source"`
	Falling bool   `json:"falling"`
}

// State は1つのブロック状態。
type State struct {
	ID            int32             `json:"id"`
	Block         string            `json:"block"`
	Props         map[string]string `json:"props"`
	Emit          int               `json:"emit"`
	Damp          int               `json:"damp"`
	SkyDown       bool              `json:"skyDown"`
	Occlude       bool              `json:"occlude"`
	ShapeLight    bool              `json:"shapeLight"`
	Air           bool              `json:"air"`
	Liquid        bool              `json:"liquid"`
	Solid         bool              `json:"solid"`
	SignalSource  bool              `json:"signalSource"`
	Analog        bool              `json:"analog"`
	RandomTick    bool              `json:"randomTick"`
	Push          string            `json:"push"`
	LavaIgnites   bool              `json:"lavaIgnites"`
	Replaceable   bool              `json:"replaceable"`
	BlockEntity   bool              `json:"blockEntity"`
	NeedsTool     bool              `json:"needsTool"`
	Item          string            `json:"item"`
	Fluid         *Fluid            `json:"fluid"`
	Hardness      float32           `json:"hardness"`
	Conductor     bool              `json:"conductor"`
	FullCollision bool              `json:"fullCollision"`
	Collision     [][6]float64      `json:"collision"`
	Sturdy        string            `json:"sturdy"`   // 下,上,北,南,西,東 の順に 1/0
	OccFaces      string            `json:"occFaces"` // 同じ順に E(空)/P(一部)/F(全面)
	Signal        int               `json:"signal"`
}

// Block は1つのブロック(状態の集まり)。
type Block struct {
	Name    string
	MinID   int32
	MaxID   int32
	Default int32
	Props   []string // プロパティ名(状態の並び順)
}

var (
	States  []State
	Blocks  map[string]*Block
	byKey   map[string]int32
	loadErr error
)

func init() {
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		loadErr = err
		return
	}
	if err := json.NewDecoder(zr).Decode(&States); err != nil {
		loadErr = err
		return
	}
	Blocks = map[string]*Block{}
	byKey = make(map[string]int32, len(States))
	for i := range States {
		s := &States[i]
		if int(s.ID) != i {
			loadErr = fmt.Errorf("状態の番号が飛んでいる: %d", i)
			return
		}
		b := Blocks[s.Block]
		if b == nil {
			b = &Block{Name: s.Block, MinID: s.ID, MaxID: s.ID, Default: s.ID}
			for k := range s.Props {
				b.Props = append(b.Props, k)
			}
			sort.Strings(b.Props)
			Blocks[s.Block] = b
		}
		b.MaxID = s.ID
		byKey[key(s.Block, s.Props)] = s.ID
	}
}

// Err は読み込みに失敗していたらそのエラー。
func Err() error { return loadErr }

func key(block string, props map[string]string) string {
	var ks []string
	for k := range props {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var sb strings.Builder
	sb.WriteString(block)
	for _, k := range ks {
		sb.WriteString("|")
		sb.WriteString(k)
		sb.WriteString("=")
		sb.WriteString(props[k])
	}
	return sb.String()
}

// ID はブロック名とプロパティから状態の番号を返す。足りないプロパティは既定の値を使う。
func ID(block string, props map[string]string) (int32, bool) {
	b, ok := Blocks[block]
	if !ok {
		return 0, false
	}
	full := map[string]string{}
	for k, v := range States[b.Default].Props {
		full[k] = v
	}
	for k, v := range props {
		if _, exists := full[k]; !exists {
			return 0, false
		}
		full[k] = v
	}
	id, ok := byKey[key(block, full)]
	return id, ok
}

// With は state のプロパティを1つ変えた状態を返す。
func With(state int32, prop, value string) (int32, bool) {
	s := States[state]
	p := map[string]string{}
	for k, v := range s.Props {
		p[k] = v
	}
	if _, ok := p[prop]; !ok {
		return state, false
	}
	p[prop] = value
	id, ok := byKey[key(s.Block, p)]
	return id, ok
}
