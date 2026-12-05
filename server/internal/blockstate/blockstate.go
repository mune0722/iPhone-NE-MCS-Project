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

//go:embed facetable.json.gz
var rawFace []byte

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
	IsDefault     bool              `json:"isDefault"` // ブロックの既定の状態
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
	OccCls        [6]uint8          `json:"occCls"`   // 光の遮りの面の形の分類(同じ順、0=空)。useShapeForLightOcclusion でなければ全部 0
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
	if err := loadFaceTable(); err != nil {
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
		if s.IsDefault {
			b.Default = s.ID
		}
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

// faceOcc[a][b] は、面の形の分類 a と b を向かい合わせたとき面が完全に塞がるか
// (バニラの Shapes.faceShapeOccludes の結果を表にしたもの)。
var faceOcc [][]bool

func loadFaceTable() error {
	zr, err := gzip.NewReader(bytes.NewReader(rawFace))
	if err != nil {
		return err
	}
	var ft struct {
		N    int      `json:"n"`
		Rows []string `json:"rows"`
	}
	if err := json.NewDecoder(zr).Decode(&ft); err != nil {
		return err
	}
	if ft.N > 255 || len(ft.Rows) != ft.N {
		return fmt.Errorf("面の形の表が壊れている: n=%d", ft.N)
	}
	faceOcc = make([][]bool, ft.N)
	for i, r := range ft.Rows {
		faceOcc[i] = make([]bool, ft.N)
		for j := range r {
			faceOcc[i][j] = r[j] == '1'
		}
	}
	return nil
}

// 軸(0=x, 1=y, 2=z)ごとの、正の側の向き(下,上,北,南,西,東 の並びでの番号)と負の側の向き。
var (
	posFace = [3]int{5, 1, 3} // 東, 上, 南
	negFace = [3]int{4, 0, 2} // 西, 下, 北
)

// EdgeBlocked は、隣り合う 2 つのセルの間を、形のせいで光が通れないか(バニラの shapeOccludes)。
// lo は軸の負の側のセルの状態、hi は正の側のセルの状態(x なら lo の東と hi の西が向かい合う)。
// 向きによらず同じ結果になる(光が lo→hi でも hi→lo でも)。
func EdgeBlocked(lo, hi uint16, axis int) bool {
	a := States[lo].OccCls[posFace[axis]]
	b := States[hi].OccCls[negFace[axis]]
	return faceOcc[a][b]
}

// ShapeFree は、このブロック状態が形による遮りを持たない(どの面も空)なら true。
func ShapeFree(s uint16) bool { return States[s].OccCls == [6]uint8{} }

// Parse は "minecraft:oak_stairs[facing=north,half=top]" の形の文字列を状態の番号にする。
// "minecraft:" を省いてもよい。足りないプロパティは既定の値。
func Parse(s string) (int32, bool) {
	name, rest, _ := strings.Cut(s, "[")
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	var props map[string]string
	rest = strings.TrimSuffix(rest, "]")
	if rest != "" {
		props = map[string]string{}
		for _, kv := range strings.Split(rest, ",") {
			k, v, _ := strings.Cut(kv, "=")
			props[k] = v
		}
	}
	return ID(name, props)
}

// Format は状態を Parse できる文字列にする(プロパティは名前順)。
func Format(id int32) string {
	s := &States[id]
	if len(s.Props) == 0 {
		return s.Block
	}
	ks := make([]string, 0, len(s.Props))
	for k := range s.Props {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for i, k := range ks {
		ks[i] = k + "=" + s.Props[k]
	}
	return s.Block + "[" + strings.Join(ks, ",") + "]"
}
