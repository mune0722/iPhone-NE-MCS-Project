package structure

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// ---- ブロック状態の回転(BlockState.rotate) ----

// 水平の方角を時計回りに 90 度ずつ回す表。
var cw = map[string]string{"north": "east", "east": "south", "south": "west", "west": "north"}

func rotateName(n string, r Rotation) string {
	for i := 0; i < rotSteps(r); i++ {
		if v, ok := cw[n]; ok {
			n = v
		}
	}
	return n
}

// rotSteps は時計回りの 90 度の回数。
func rotSteps(r Rotation) int {
	switch r {
	case RotCW90:
		return 1
	case RotCW180:
		return 2
	case RotCCW90:
		return 3
	}
	return 0
}

var rotCache sync.Map // [2]int32{state, rot} -> int32

// RotateState は BlockState.rotate(rotation)。性質の名前で回し方を決める(facing・axis・rotation・north/east/south/west・shape・orientation)。
func RotateState(s int32, r Rotation) int32 {
	if r == RotNone {
		return s
	}
	k := [2]int32{s, int32(r)}
	if v, ok := rotCache.Load(k); ok {
		return v.(int32)
	}
	out := rotateState(s, r)
	rotCache.Store(k, out)
	return out
}

func rotateState(s int32, r Rotation) int32 {
	st := &blockstate.States[s]
	if len(st.Props) == 0 {
		return s
	}
	props := make(map[string]string, len(st.Props))
	for k, v := range st.Props {
		props[k] = v
	}
	n := rotSteps(r)
	changed := false
	set := func(k, v string) {
		if props[k] != v {
			props[k] = v
			changed = true
		}
	}
	if v, ok := st.Props["facing"]; ok {
		set("facing", rotateName(v, r))
	}
	if v, ok := st.Props["axis"]; ok && n%2 == 1 {
		switch v {
		case "x":
			set("axis", "z")
		case "z":
			set("axis", "x")
		}
	}
	if v, ok := st.Props["rotation"]; ok {
		var q int
		fmt.Sscan(v, &q)
		set("rotation", fmt.Sprint((q+4*n)%16))
	}
	// north/east/south/west の値を回す(フェンス・壁・板ガラス・つた・レッドストーンの粉・多面ブロックなど)
	if _, ok := st.Props["north"]; ok {
		if _, ok := st.Props["east"]; ok {
			old := map[string]string{}
			for _, d := range []string{"north", "east", "south", "west"} {
				old[d] = st.Props[d]
			}
			for _, d := range []string{"north", "east", "south", "west"} {
				set(rotateName(d, r), old[d])
			}
		}
	}
	if v, ok := st.Props["shape"]; ok && (strings.Contains(v, "north") || strings.Contains(v, "south") || strings.Contains(v, "east") || strings.Contains(v, "west")) {
		set("shape", rotateCompound(st.Block, props, "shape", v, r))
	}
	if v, ok := st.Props["orientation"]; ok {
		set("orientation", rotateCompound(st.Block, props, "orientation", v, r))
	}
	if !changed {
		return s
	}
	id, ok := blockstate.ID(st.Block, props)
	if !ok {
		panic("structure: 回した状態がない " + st.Block)
	}
	return id
}

// rotateCompound は "ascending_east"・"north_east"・"north_up" のような複合名の方角部分を回す。
// 並びが変わって存在しない名前になったら 2 部分を入れ替えて探す(north_east → east_south ではなく south_east)。
func rotateCompound(block string, props map[string]string, key, v string, r Rotation) string {
	parts := strings.Split(v, "_")
	for i, p := range parts {
		parts[i] = rotateName(p, r)
	}
	cand := strings.Join(parts, "_")
	try := func(c string) bool {
		old := props[key]
		props[key] = c
		_, ok := blockstate.ID(block, props)
		props[key] = old
		return ok
	}
	if try(cand) {
		return cand
	}
	if len(parts) == 2 {
		sw := parts[1] + "_" + parts[0]
		if try(sw) {
			return sw
		}
	}
	panic("structure: 回した名前がない " + block + " " + key + "=" + v)
}

// ---- プロセッサー ----

// BlockInfo は StructureTemplate$StructureBlockInfo。
type BlockInfo struct {
	X, Y, Z int32
	State   int32
	NBT     map[string]any
}

// placeSettings は StructurePlaceSettings(ジグソーのピースが使う範囲)。
type placeSettings struct {
	bb         *BBox
	rot        Rotation
	waterlog   bool
	processors []processor
	// updateShapes は StructurePlaceSettings.knownShape が false のとき(置いたあとに隣との形を合わせる)
	updateShapes bool
}

// processor は StructureProcessor.processBlock。nil を返すとそのブロックを置かない。
type processor interface {
	process(c *procCtx, local [3]int32, b *BlockInfo) *BlockInfo
}

// procCtx はプロセッサーが見る世界と引数(LevelReader・offset・pivot)。
type procCtx struct {
	reg   *feature.Region
	pivot [3]int32
}

// mthGetSeed は Mth.getSeed(x, y, z)。
func mthGetSeed(x, y, z int32) int64 {
	s := int64(x*3129871) ^ (int64(z) * 116129781) ^ int64(y)
	return (s*s*42317861 + s*11) >> 16
}

// blockIgnore は BlockIgnoreProcessor(STRUCTURE_BLOCK は構造ブロックだけ、STRUCTURE_AND_AIR は空気も無視する)。
type blockIgnore struct{ blocks []string }

func (p blockIgnore) process(_ *procCtx, _ [3]int32, b *BlockInfo) *BlockInfo {
	n := blockstate.States[b.State].Block
	for _, x := range p.blocks {
		if n == x {
			return nil
		}
	}
	return b
}

// jigsawReplacement は JigsawReplacementProcessor(ジグソーブロックを final_state に置き換える)。
type jigsawReplacement struct{}

func (jigsawReplacement) process(_ *procCtx, _ [3]int32, b *BlockInfo) *BlockInfo {
	if blockstate.States[b.State].Block != "minecraft:jigsaw" {
		return b
	}
	if b.NBT == nil {
		return b
	}
	fs, _ := b.NBT["final_state"].(string)
	if fs == "" {
		fs = "minecraft:air"
	}
	id, ok := blockstate.Parse(fs)
	if !ok {
		return nil
	}
	if blockstate.States[id].Block == "minecraft:structure_void" {
		return nil
	}
	return &BlockInfo{X: b.X, Y: b.Y, Z: b.Z, State: id}
}

// gravity は GravityProcessor(terrain_matching の投影)。
type gravity struct {
	hm     feature.HeightmapType
	offset int32
}

func (p gravity) process(c *procCtx, local [3]int32, b *BlockInfo) *BlockInfo {
	h := c.reg.Height(p.hm, b.X, b.Z) + p.offset
	return &BlockInfo{X: b.X, Y: h + local[1], Z: b.Z, State: b.State, NBT: b.NBT}
}

// protectedBlocks は ProtectedBlockProcessor。
type protectedBlocks struct{ tag []bool }

func (p protectedBlocks) process(c *procCtx, _ [3]int32, b *BlockInfo) *BlockInfo {
	if p.tag[c.reg.State(b.X, b.Y, b.Z)] {
		return nil
	}
	return b
}

// blockRot は BlockRotProcessor。
type blockRot struct {
	integrity float32
	tag       []bool // nil なら全ブロック
}

func (p blockRot) process(_ *procCtx, _ [3]int32, b *BlockInfo) *BlockInfo {
	r := rng.NewLegacy(mthGetSeed(b.X, b.Y, b.Z)) // StructurePlaceSettings.getRandom(pos)
	if p.tag == nil || p.tag[b.State] {
		if r.NextFloat() <= p.integrity {
			return b
		}
		return nil
	}
	return b
}

// ruleTest は RuleTest(入力・位置の条件)。
type ruleTest func(s int32, r rng.Source) bool

// posTest は PosRuleTest.test(local = 相対位置の引数, world, pivot, 乱数)。
type posTest func(world, pivot [3]int32, r rng.Source) bool

type procRule struct {
	input, loc ruleTest
	pos        posTest
	out        int32
}

type ruleProc struct{ rules []procRule }

func (p ruleProc) process(c *procCtx, local [3]int32, b *BlockInfo) *BlockInfo {
	r := rng.NewLegacy(mthGetSeed(b.X, b.Y, b.Z))
	for _, ru := range p.rules {
		if ru.input(b.State, r) &&
			ru.loc(int32(c.reg.State(b.X, b.Y, b.Z)), r) &&
			ru.pos([3]int32{b.X, b.Y, b.Z}, c.pivot, r) {
			return &BlockInfo{X: b.X, Y: b.Y, Z: b.Z, State: ru.out, NBT: b.NBT}
		}
	}
	return b
}

func parseState(v any) int32 { return int32(feature.ParseState(v)) }

func parseRuleTest(m map[string]any) ruleTest {
	switch trimNS(m["predicate_type"].(string)) {
	case "always_true":
		return func(int32, rng.Source) bool { return true }
	case "block_match":
		name := m["block"].(string)
		return func(s int32, _ rng.Source) bool { return blockstate.States[s].Block == name }
	case "blockstate_match":
		want := parseState(m["block_state"])
		return func(s int32, _ rng.Source) bool { return s == want }
	case "tag_match":
		tag := feature.BlockTag(m["tag"].(string))
		return func(s int32, _ rng.Source) bool { return tag[s] }
	case "random_block_match":
		name := m["block"].(string)
		p := float32(m["probability"].(float64))
		return func(s int32, r rng.Source) bool {
			return blockstate.States[s].Block == name && r.NextFloat() < p
		}
	case "random_blockstate_match":
		want := parseState(m["block_state"])
		p := float32(m["probability"].(float64))
		return func(s int32, r rng.Source) bool { return s == want && r.NextFloat() < p }
	}
	panic("structure: 未対応の rule_test " + fmt.Sprint(m["predicate_type"]))
}

func parsePosTest(m map[string]any) posTest {
	if m == nil {
		return func([3]int32, [3]int32, rng.Source) bool { return true }
	}
	switch trimNS(m["predicate_type"].(string)) {
	case "always_true":
		return func([3]int32, [3]int32, rng.Source) bool { return true }
	case "axis_aligned_linear_pos":
		axis, _ := m["axis"].(string)
		minC, _ := m["min_chance"].(float64)
		maxC, _ := m["max_chance"].(float64)
		minD, _ := m["min_dist"].(float64)
		maxD, _ := m["max_dist"].(float64)
		var step [3]int32
		switch axis {
		case "x":
			step = [3]int32{1, 0, 0}
		case "y":
			step = [3]int32{0, 1, 0}
		default:
			step = [3]int32{0, 0, 1}
		}
		return func(world, pivot [3]int32, r rng.Source) bool {
			var d float32
			for i := 0; i < 3; i++ {
				v := (world[i] - pivot[i]) * step[i]
				if v < 0 {
					v = -v
				}
				d += float32(v)
			}
			dist := int32(d)
			f := r.NextFloat()
			// Mth.inverseLerp → Mth.clampedLerp
			t := (float32(dist) - float32(minD)) / (float32(maxD) - float32(minD))
			return f <= clampedLerp(float32(minC), float32(maxC), t)
		}
	}
	panic("structure: 未対応の pos_rule_test " + fmt.Sprint(m["predicate_type"]))
}

//go:noinline
func mul32(a, b float32) float32 { return a * b }

// clampedLerp は Mth.clampedLerp(a, b, t)(FMA を避けて加算と乗算を分ける)。
func clampedLerp(a, b, t float32) float32 {
	if t < 0 {
		return a
	}
	if t > 1 {
		return b
	}
	return a + mul32(t, b-a)
}

func parseProcessor(m map[string]any) processor {
	switch trimNS(m["processor_type"].(string)) {
	case "rule":
		var rules []procRule
		for _, x := range m["rules"].([]any) {
			rm := x.(map[string]any)
			if _, ok := rm["block_entity_modifier"]; ok {
				panic("structure: block_entity_modifier は未対応")
			}
			var pm map[string]any
			if v, ok := rm["position_predicate"].(map[string]any); ok {
				pm = v
			}
			rules = append(rules, procRule{
				input: parseRuleTest(rm["input_predicate"].(map[string]any)),
				loc:   parseRuleTest(rm["location_predicate"].(map[string]any)),
				pos:   parsePosTest(pm),
				out:   parseState(rm["output_state"]),
			})
		}
		return ruleProc{rules}
	case "protected_blocks":
		return protectedBlocks{feature.BlockTag(m["value"].(string))}
	case "block_rot":
		p := blockRot{integrity: float32(m["integrity"].(float64))}
		if t, ok := m["rottable_blocks"].(string); ok {
			p.tag = feature.BlockTag(t)
		}
		return p
	}
	panic("structure: 未対応のプロセッサー " + fmt.Sprint(m["processor_type"]))
}

var (
	plMu    sync.Mutex
	plCache = map[string][]processor{}
)

// processorList は processors の指定(名前の文字列、または {"processors": [...]} )から作る。
func processorList(v any) []processor {
	var key string
	var items []any
	switch t := v.(type) {
	case nil:
		return nil
	case string:
		key = trimNS(t)
		plMu.Lock()
		if l, ok := plCache[key]; ok {
			plMu.Unlock()
			return l
		}
		plMu.Unlock()
		raw, ok := data.Get("processor_list/" + key)
		if !ok {
			panic("structure: processor_list がない " + key)
		}
		var d struct {
			Processors []any `json:"processors"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			panic(err)
		}
		items = d.Processors
	case map[string]any:
		items, _ = t["processors"].([]any)
	default:
		panic("structure: processors の形")
	}
	out := make([]processor, 0, len(items))
	for _, x := range items {
		out = append(out, parseProcessor(x.(map[string]any)))
	}
	if key != "" {
		plMu.Lock()
		plCache[key] = out
		plMu.Unlock()
	}
	return out
}

// ---- テンプレートの配置(StructureTemplate.placeInWorld) ----

// isRandomizable は RandomizableContainer を実装するブロックエンティティか(置くとき LootTableSeed に乱数を 1 つ使う)。
func isRandomizable(beType string) bool {
	switch strings.TrimPrefix(beType, "minecraft:") {
	case "chest", "trapped_chest", "barrel", "dispenser", "dropper", "hopper", "shulker_box", "crafter", "decorated_pot":
		return true
	}
	return false
}

func fluidOf(s uint16) *blockstate.Fluid { return blockstate.States[s].Fluid }

func isWaterSource(s uint16) bool {
	f := fluidOf(s)
	return f != nil && f.Source && f.Type == "minecraft:water"
}

func isSource(s uint16) bool {
	f := fluidOf(s)
	return f != nil && f.Source
}

// placeLiquid は SimpleWaterloggedBlock.placeLiquid(水の源のとき waterlogged=true にする)。
func placeLiquid(reg *feature.Region, x, y, z int32, st uint16, fluid uint16) {
	if !isWaterSource(fluid) {
		return
	}
	if blockstate.States[st].Props["waterlogged"] != "false" {
		return
	}
	if id, ok := blockstate.With(int32(st), "waterlogged", "true"); ok {
		reg.SetBlock(x, y, z, uint16(id))
	}
}

// placeTemplate は StructureTemplate.placeInWorld(origin = pos、pivot = pos2。範囲外の書き込みは無視される)。
// 置いたら true。
func placeTemplate(reg *feature.Region, t *Template, origin, pivot [3]int32, set *placeSettings, rnd feature.Random) bool {
	if len(t.Palettes) == 0 {
		return false
	}
	// StructurePlaceSettings.getRandomPalette(palettes, pivot): random が無いので Mth.getSeed(pivot) の乱数
	pal := t.Palettes[0]
	if n := int32(len(t.Palettes)); n > 1 {
		pal = t.Palettes[rng.NewLegacy(mthGetSeed(pivot[0], pivot[1], pivot[2])).NextIntN(n)]
	}
	if len(pal) == 0 && len(t.Entities) == 0 {
		return false
	}
	if t.Size[0] < 1 || t.Size[1] < 1 || t.Size[2] < 1 {
		return false
	}
	ctx := &procCtx{reg: reg, pivot: pivot}

	// finalizeProcessing を持つプロセッサー(capped)があるときは、範囲の外のブロックも処理した並びが要る
	needAll := false
	for _, p := range set.processors {
		if _, ok := p.(finalizer); ok {
			needAll = true
		}
	}

	// processBlockInfos
	infos := make([]*BlockInfo, 0, len(pal))
	origs := make([]*TemplateBlock, 0, len(pal))
	for i := range pal {
		tb := &pal[i]
		rx, ry, rz := set.rot.Transform(tb.Pos[0], tb.Pos[1], tb.Pos[2])
		wx, wy, wz := rx+origin[0], ry+origin[1], rz+origin[2]
		if !needAll && set.bb != nil && !set.bb.IsInside(wx, wy, wz) {
			continue
		}
		var nbt map[string]any
		if tb.NBT != nil {
			nbt = copyMap(tb.NBT)
		}
		cur := &BlockInfo{X: wx, Y: wy, Z: wz, State: tb.State, NBT: nbt}
		for _, p := range set.processors {
			if cur == nil {
				break
			}
			cur = p.process(ctx, tb.Pos, cur)
		}
		if cur != nil {
			infos = append(infos, cur)
			origs = append(origs, tb)
		}
	}
	for _, p := range set.processors {
		if f, ok := p.(finalizer); ok {
			infos = f.finalize(ctx, origin, origs, infos)
		}
	}

	var waterlogged, sources, placed [][3]int32
	contains := func(l [][3]int32, p [3]int32) bool {
		for _, q := range l {
			if q == p {
				return true
			}
		}
		return false
	}
	for _, in := range infos {
		if set.bb != nil && !set.bb.IsInside(in.X, in.Y, in.Z) {
			continue
		}
		var fluid uint16
		if set.waterlog {
			fluid = reg.State(in.X, in.Y, in.Z)
		}
		state := uint16(RotateState(in.State, set.rot))
		if !reg.SetBlockQuiet(in.X, in.Y, in.Z, state) {
			continue
		}
		pos := [3]int32{in.X, in.Y, in.Z}
		placed = append(placed, pos)
		if in.NBT != nil && blockstate.States[state].BlockEntity {
			be := copyMap(in.NBT)
			delete(be, "x")
			delete(be, "y")
			delete(be, "z")
			bt := blockstate.BlockEntityType(state)
			if _, ok := be["id"]; !ok && bt != "" {
				be["id"] = bt
			}
			if isRandomizable(bt) {
				be["LootTableSeed"] = rnd.NextLong()
			}
			reg.SetBlockEntity(in.X, in.Y, in.Z, be)
		}
		if set.waterlog {
			if isSource(state) {
				sources = append(sources, pos)
			} else if blockstate.States[state].Props["waterlogged"] == "false" {
				placeLiquid(reg, in.X, in.Y, in.Z, state, fluid)
				if !isSource(fluid) {
					waterlogged = append(waterlogged, pos)
				}
			}
		}
	}

	// 水の流れの隣に置いた「水を含められるブロック」に水を含ませる
	dirs := [5][3]int32{{0, 1, 0}, {0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}}
	for changed := true; changed && len(waterlogged) > 0; {
		changed = false
		kept := waterlogged[:0]
		for _, p := range waterlogged {
			fl := reg.State(p[0], p[1], p[2])
			for _, d := range dirs {
				if isSource(fl) {
					break
				}
				q := [3]int32{p[0] + d[0], p[1] + d[1], p[2] + d[2]}
				nf := reg.State(q[0], q[1], q[2])
				if isSource(nf) && !contains(sources, q) {
					fl = nf
				}
			}
			if isSource(fl) {
				st := reg.State(p[0], p[1], p[2])
				if _, ok := blockstate.States[st].Props["waterlogged"]; ok {
					placeLiquid(reg, p[0], p[1], p[2], st, fl)
					changed = true
					continue
				}
			}
			kept = append(kept, p)
		}
		waterlogged = kept
	}

	// knownShape でないときは、置いたブロックの縁と、それぞれの隣との形を合わせる
	if set.updateShapes && len(placed) > 0 {
		updateShapeAtEdge(reg, placed)
		for _, p := range placed {
			st := reg.State(p[0], p[1], p[2])
			if u := updateFromNeighbourShapes(reg, st, p); u != st {
				reg.SetBlock(p[0], p[1], p[2], u)
			}
		}
	}
	return true
}

func copyMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		switch t := v.(type) {
		case map[string]any:
			out[k] = copyMap(t)
		case []any:
			out[k] = copyList(t)
		default:
			out[k] = v
		}
	}
	return out
}

func copyList(l []any) []any {
	out := make([]any, len(l))
	for i, v := range l {
		switch t := v.(type) {
		case map[string]any:
			out[i] = copyMap(t)
		case []any:
			out[i] = copyList(t)
		default:
			out[i] = v
		}
	}
	return out
}

// ---- ジグソーのピースの配置 ----

// settingsFor は SinglePoolElement.getSettings(rotation, box, liquidSettings, keepJigsaws)。
func (e *Element) settingsFor(rot Rotation, bb *BBox, liquid string, keepJigsaws bool) *placeSettings {
	if v, ok := e.Raw["override_liquid_settings"].(string); ok {
		liquid = trimNS(v)
	}
	set := &placeSettings{bb: bb, rot: rot, waterlog: trimNS(liquid) != "ignore_waterlogging"}
	legacy := e.Type == "legacy_single_pool_element"
	if !legacy {
		set.processors = append(set.processors, blockIgnore{[]string{"minecraft:structure_block"}})
	}
	if !keepJigsaws {
		set.processors = append(set.processors, jigsawReplacement{})
	}
	set.processors = append(set.processors, processorList(e.Raw["processors"])...)
	if e.Projection == "terrain_matching" {
		set.processors = append(set.processors, gravity{feature.WorldSurfaceWG, -1})
	}
	if legacy {
		// LegacySinglePoolElement.getSettings: STRUCTURE_BLOCK を外して STRUCTURE_AND_AIR を(最後に)足す
		set.processors = append(set.processors, blockIgnore{[]string{"minecraft:air", "minecraft:structure_block"}})
	}
	return set
}

// place は StructurePoolElement.place(...)。pos はピースの位置、pivot は StructureStart.placeInChunk が渡す基準位置。
func (e *Element) place(reg *feature.Region, pos, pivot [3]int32, rot Rotation, bb *BBox, rnd feature.Random, liquid string) bool {
	switch e.Type {
	case "single_pool_element", "legacy_single_pool_element":
		return placeTemplate(reg, e.template(), pos, pivot, e.settingsFor(rot, bb, liquid, false), rnd)
	case "feature_pool_element":
		name, _ := e.Raw["feature"].(string)
		return reg.PlaceNamed(name, rnd, pos[0], pos[1], pos[2])
	case "list_pool_element":
		for _, c := range e.Elems {
			if !c.place(reg, pos, pivot, rot, bb, rnd, liquid) {
				return false
			}
		}
		return true
	case "empty_pool_element":
		return true
	}
	panic("structure: 未対応のプール要素 " + e.Type)
}

// PostProcess は PoolElementStructurePiece.postProcess(WorldGenLevel, ..., writeBB, chunkPos, pivot)。
func (p *Piece) PostProcess(reg *feature.Region, rnd feature.Random, writeBB BBox, pivot [3]int32) {
	// 未対応のプロセッサー(capped など)に当たったピースは置かない(サーバーを落とさない)
	defer func() { _ = recover() }()
	if p.Impl != nil {
		p.Impl.PostProcess(&pieceEnv{reg: reg, p: p, rnd: rnd, clip: writeBB})
		return
	}
	p.Element.place(reg, [3]int32{p.X, p.Y, p.Z}, pivot, p.Rot, &writeBB, rnd, p.Liquid)
}

// PlaceInChunk は StructureStart.placeInChunk(writeBB の中に入るピースだけを順に置く)。
func (s *Start) PlaceInChunk(reg *feature.Region, rnd feature.Random, writeBB BBox, chunkX, chunkZ int32) {
	if len(s.Pieces) == 0 {
		return
	}
	first := s.Pieces[0].BB
	cx := first.MinX + (first.MaxX-first.MinX+1)/2 // BoundingBox.getCenter
	cz := first.MinZ + (first.MaxZ-first.MinZ+1)/2
	pivot := [3]int32{cx, first.MinY, cz}
	for _, p := range s.Pieces {
		if p.BB.Intersects(writeBB) {
			p.PostProcess(reg, rnd, writeBB, pivot)
		}
	}
	// Structure.afterPlace
	if sp := singlePieces[structTypeOf(s.Structure)]; sp != nil && sp.afterPlace != nil {
		func() {
			defer func() { _ = recover() }()
			sp.afterPlace(reg, rnd, writeBB, s)
		}()
	}
}
