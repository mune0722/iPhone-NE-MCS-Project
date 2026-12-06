package structure

import (
	"encoding/json"
	"sort"
	"strings"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

func trimNS(s string) string { return strings.TrimPrefix(s, "minecraft:") }

// JigsawInfo は StructureTemplate$JigsawBlockInfo(回転・位置の適用後)。
type JigsawInfo struct {
	X, Y, Z   int32
	State     int32 // 回転後の blockstate
	Front     Direction
	Top       Direction
	Rollable  bool
	HasName   bool // フィーチャー要素の仮のジグソーは name が null
	Name      string
	Pool      string
	Target    string
	PlacePrio int32
	SelPrio   int32
}

// rawJigsaws はテンプレートの(回転前の)ジグソー(パレットの並び: y, x, z の昇順)。
var (
	jigMu    sync.Mutex
	jigCache = map[string][]JigsawInfo{}
)

func orientationOf(state int32) (front, top Direction) {
	s := blockstate.Format(state)
	i := strings.Index(s, "orientation=")
	v := s[i+len("orientation="):]
	v = strings.TrimSuffix(v, "]")
	if j := strings.IndexByte(v, ','); j >= 0 {
		v = v[:j]
	}
	p := strings.SplitN(v, "_", 2)
	return dirByName(p[0]), dirByName(p[1])
}

func orientationState(front, top Direction) int32 {
	id, ok := blockstate.Parse("minecraft:jigsaw[orientation=" + dirNames[front] + "_" + dirNames[top] + "]")
	if !ok {
		panic("structure: ジグソーの向きの状態がない " + dirNames[front] + "_" + dirNames[top])
	}
	return id
}

func isJigsaw(state int32) bool {
	return strings.HasPrefix(blockstate.Format(state), "minecraft:jigsaw[")
}

func templateJigsaws(t *Template) []JigsawInfo {
	jigMu.Lock()
	defer jigMu.Unlock()
	if c, ok := jigCache[t.Name]; ok {
		return c
	}
	var out []JigsawInfo
	if len(t.Palettes) > 0 {
		for _, b := range t.Palettes[0] {
			if b.NBT == nil || !isJigsaw(b.State) {
				continue
			}
			f, tp := orientationOf(b.State)
			ji := JigsawInfo{X: b.Pos[0], Y: b.Pos[1], Z: b.Pos[2], State: b.State, Front: f, Top: tp, HasName: true,
				Name: "empty", Pool: "empty", Target: "empty"}
			if f >= North { // 水平なら aligned、そうでなければ rollable(joint の既定値)
				ji.Rollable = false
			} else {
				ji.Rollable = true
			}
			if j, ok := b.NBT["joint"].(string); ok {
				ji.Rollable = j == "rollable"
			}
			if s, ok := b.NBT["name"].(string); ok {
				ji.Name = trimNS(s)
			}
			if s, ok := b.NBT["pool"].(string); ok {
				ji.Pool = trimNS(s)
			}
			if s, ok := b.NBT["target"].(string); ok {
				ji.Target = trimNS(s)
			}
			if n, ok := b.NBT["placement_priority"].(int32); ok {
				ji.PlacePrio = n
			}
			if n, ok := b.NBT["selection_priority"].(int32); ok {
				ji.SelPrio = n
			}
			out = append(out, ji)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		if a.X != b.X {
			return a.X < b.X
		}
		return a.Z < b.Z
	})
	jigCache[t.Name] = out
	return out
}

// Element は StructurePoolElement。
type Element struct {
	Type       string // legacy_single_pool_element, single_pool_element, feature_pool_element, list_pool_element, empty_pool_element
	Raw        map[string]any
	Location   string
	Projection string // rigid / terrain_matching
	Elems      []*Element
}

// Empty は EmptyPoolElement.INSTANCE。
var Empty = &Element{Type: "empty_pool_element", Raw: map[string]any{"element_type": "minecraft:empty_pool_element"}, Projection: "rigid"}

func parseElement(raw map[string]any) *Element {
	if trimNS(raw["element_type"].(string)) == "empty_pool_element" {
		return Empty
	}
	e := &Element{Raw: raw}
	e.Type = trimNS(raw["element_type"].(string))
	e.Projection, _ = raw["projection"].(string)
	switch e.Type {
	case "single_pool_element", "legacy_single_pool_element":
		e.Location = trimNS(raw["location"].(string))
	case "list_pool_element":
		for _, x := range raw["elements"].([]any) {
			e.Elems = append(e.Elems, parseElement(x.(map[string]any)))
		}
	}
	return e
}

func (e *Element) isEmpty() bool { return e.Type == "empty_pool_element" }

func (e *Element) template() *Template {
	t, err := LoadTemplate(e.Location)
	if err != nil {
		panic(err)
	}
	if t == nil {
		panic("structure: テンプレートがない " + e.Location)
	}
	return t
}

// GroundLevelDelta は StructurePoolElement.getGroundLevelDelta(既定は 1)。
func (e *Element) GroundLevelDelta() int32 {
	if e.Type == "empty_pool_element" {
		return 1
	}
	return 1
}

// size は getSize(rotation)。
func (e *Element) size(r Rotation) [3]int32 {
	switch e.Type {
	case "single_pool_element", "legacy_single_pool_element":
		t := e.template()
		x, y, z := r.Transform(t.Size[0]-1, t.Size[1]-1, t.Size[2]-1)
		_ = y
		return [3]int32{abs32(x) + 1, t.Size[1], abs32(z) + 1}
	case "list_pool_element":
		var s [3]int32
		for _, c := range e.Elems {
			cs := c.size(r)
			for i := range s {
				s[i] = max(s[i], cs[i])
			}
		}
		return s
	}
	return [3]int32{}
}

func abs32(a int32) int32 {
	if a < 0 {
		return -a
	}
	return a
}

// BoundingBox は getBoundingBox(manager, pos, rotation)。
func (e *Element) BoundingBox(px, py, pz int32, r Rotation) BBox {
	switch e.Type {
	case "single_pool_element", "legacy_single_pool_element":
		t := e.template()
		x0, y0, z0 := r.Transform(0, 0, 0)
		x1, y1, z1 := r.Transform(t.Size[0]-1, t.Size[1]-1, t.Size[2]-1)
		return BBox{min(x0, x1) + px, min(y0, y1) + py, min(z0, z1) + pz, max(x0, x1) + px, max(y0, y1) + py, max(z0, z1) + pz}
	case "feature_pool_element":
		return BBox{px, py, pz, px, py, pz}
	case "list_pool_element":
		var bb BBox
		first := true
		for _, c := range e.Elems {
			if c.isEmpty() {
				continue
			}
			b := c.BoundingBox(px, py, pz, r)
			if first {
				bb, first = b, false
			} else {
				bb.Encapsulate(b.MinX, b.MinY, b.MinZ)
				bb.Encapsulate(b.MaxX, b.MaxY, b.MaxZ)
			}
		}
		if first {
			panic("structure: ListPoolElement の bounding box が出せない")
		}
		return bb
	}
	panic("structure: getBoundingBox は " + e.Type + " では呼ばない")
}

// ShuffledJigsaws は getShuffledJigsawBlocks(manager, pos, rotation, random)。
func (e *Element) ShuffledJigsaws(px, py, pz int32, r Rotation, rnd rng.Source) []JigsawInfo {
	switch e.Type {
	case "single_pool_element", "legacy_single_pool_element":
		raw := templateJigsaws(e.template())
		out := make([]JigsawInfo, len(raw))
		for i, j := range raw {
			x, y, z := r.Transform(j.X, j.Y, j.Z)
			j.X, j.Y, j.Z = x+px, y+py, z+pz
			j.Front, j.Top = j.Front.Rotate(r), j.Top.Rotate(r)
			j.State = orientationState(j.Front, j.Top)
			out[i] = j
		}
		shuffle(out, rnd)
		sort.SliceStable(out, func(a, b int) bool { return out[a].SelPrio > out[b].SelPrio })
		return out
	case "feature_pool_element":
		return []JigsawInfo{{X: px, Y: py, Z: pz, State: orientationState(Down, South), Front: Down, Top: South, Rollable: true,
			HasName: false, Pool: "empty", Target: "empty"}}
	case "list_pool_element":
		return e.Elems[0].ShuffledJigsaws(px, py, pz, r, rnd)
	}
	return nil
}

// shuffle は Util.shuffle(list, random)。
func shuffle[T any](l []T, r rng.Source) {
	for i := int32(len(l)); i > 1; i-- {
		j := r.NextIntN(i)
		l[i-1], l[j] = l[j], l[i-1]
	}
}

// Pool は StructureTemplatePool。
type Pool struct {
	Name      string
	Fallback  string
	templates []*Element // 重みの数だけ並べたもの(ObjectArrayList)
	maxSize   int32
	hasMax    bool
}

var (
	poolMu sync.Mutex
	pools  = map[string]*Pool{}
)

// GetPool は名前(minecraft: 付きでもよい)のテンプレートプール。なければ nil。
func GetPool(name string) *Pool {
	name = trimNS(name)
	poolMu.Lock()
	defer poolMu.Unlock()
	if p, ok := pools[name]; ok {
		return p
	}
	raw, ok := data.Get("template_pool/" + name)
	if !ok {
		return nil
	}
	var j struct {
		Fallback string `json:"fallback"`
		Elements []struct {
			Element map[string]any `json:"element"`
			Weight  int            `json:"weight"`
		} `json:"elements"`
	}
	if err := json.Unmarshal(raw, &j); err != nil {
		panic(err)
	}
	p := &Pool{Name: name, Fallback: trimNS(j.Fallback)}
	if p.Fallback == "" {
		p.Fallback = "empty"
	}
	for _, en := range j.Elements {
		el := parseElement(normalizeJSON(en.Element).(map[string]any))
		for i := 0; i < en.Weight; i++ {
			p.templates = append(p.templates, el)
		}
	}
	pools[name] = p
	return p
}

// normalizeJSON は JSON の数値(float64)を、整数なら int32 にする(NBT へ書く形)。
func normalizeJSON(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = normalizeJSON(e)
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = normalizeJSON(e)
		}
		return x
	case float64:
		if x == float64(int32(x)) {
			return int32(x)
		}
		return x
	}
	return v
}

func (p *Pool) Size() int { return len(p.templates) }

// RandomTemplate は getRandomTemplate。
func (p *Pool) RandomTemplate(r rng.Source) *Element {
	if len(p.templates) == 0 {
		return Empty
	}
	return p.templates[r.NextIntN(int32(len(p.templates)))]
}

// ShuffledTemplates は getShuffledTemplates(Util.shuffledCopy)。
func (p *Pool) ShuffledTemplates(r rng.Source) []*Element {
	out := append([]*Element(nil), p.templates...)
	shuffle(out, r)
	return out
}

// MaxSize は getMaxSize(空でない要素の、回転なしの Y 方向の大きさの最大)。
func (p *Pool) MaxSize() int32 {
	if !p.hasMax {
		m := int32(0)
		for _, e := range p.templates {
			if e.isEmpty() {
				continue
			}
			m = max(m, e.BoundingBox(0, 0, 0, RotNone).YSpan())
		}
		p.maxSize, p.hasMax = m, true
	}
	return p.maxSize
}
