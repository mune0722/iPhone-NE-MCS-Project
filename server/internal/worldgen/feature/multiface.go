package feature

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

func init() { featureTypes["multiface_growth"] = parseMultiface }

// multiface は MultifaceGrowthFeature(glow_lichen / sculk_vein)。
type multiface struct {
	block         string
	searchRange   int
	floor, ceil   bool
	wall          bool
	chance        float32
	placedOnSet   map[string]bool
	placedOnTag   []bool
	sculk         bool // SculkVeinSpreaderConfig を使うか
	validDirOrder []int
}

func parseMultiface(m map[string]any) Feature {
	f := &multiface{block: m["block"].(string), searchRange: 10, chance: 0.5}
	if v, ok := m["search_range"].(float64); ok {
		f.searchRange = int(v)
	}
	f.floor, _ = m["can_place_on_floor"].(bool)
	f.ceil, _ = m["can_place_on_ceiling"].(bool)
	f.wall, _ = m["can_place_on_wall"].(bool)
	if v, ok := m["chance_of_spreading"].(float64); ok {
		f.chance = float32(v)
	}
	f.placedOnSet, f.placedOnTag = parseBlockSet(m["can_be_placed_on"])
	f.sculk = f.block == "minecraft:sculk_vein"
	if f.block != "minecraft:glow_lichen" && !f.sculk {
		panic(ErrUnsupported{"multiface_growth のブロック " + f.block})
	}
	// validDirections: 上(天井)、下(床)、水平 4 方向(北東南西)
	if f.ceil {
		f.validDirOrder = append(f.validDirOrder, dirUp)
	}
	if f.floor {
		f.validDirOrder = append(f.validDirOrder, dirDown)
	}
	if f.wall {
		f.validDirOrder = append(f.validDirOrder, horizontalDirs[:]...)
	}
	return f
}

func (f *multiface) canBePlacedOn(s uint16) bool {
	if f.placedOnTag != nil {
		return f.placedOnTag[s]
	}
	return f.placedOnSet[blockstate.States[s].Block]
}

func isAirOrWaterBlock(s uint16) bool {
	st := &blockstate.States[s]
	return st.Air || st.Block == "minecraft:water"
}

func (f *multiface) hasFace(s uint16, d int) bool {
	st := &blockstate.States[s]
	return st.Block == f.block && st.Props[dirName(d)] == "true"
}

// canAttachTo は MultifaceBlock.canAttachTo(level, dir, relPos, relState)。
func canAttachToFace(rel uint16, d int) bool {
	st := &blockstate.States[rel]
	o := oppositeDir[d]
	return st.Sturdy[o] == '1' || faceFullCollision(st, o)
}

// stateForPlacement は MultifaceBlock.getStateForPlacement(state, level, pos, dir)。無理なら ok=false。
func (f *multiface) stateForPlacement(reg *Region, s uint16, p Pos, d int) (uint16, bool) {
	if f.hasFace(s, d) { // isFaceSupported は常に真
		return 0, false
	}
	q := p.Rel(d)
	if !canAttachToFace(reg.State(q.X, q.Y, q.Z), d) {
		return 0, false
	}
	var base map[string]string
	st := &blockstate.States[s]
	if st.Block == f.block {
		out, _ := blockstate.With(int32(s), dirName(d), "true")
		return uint16(out), true
	}
	if fl := st.Fluid; fl != nil && fl.Type == "minecraft:water" && fl.Source {
		base = map[string]string{"waterlogged": "true"}
	} else {
		base = map[string]string{}
	}
	base[dirName(d)] = "true"
	id, ok := blockstate.ID(f.block, base)
	if !ok {
		panic("feature: multiface の状態")
	}
	return uint16(id), true
}

// stateCanBeReplaced は DefaultSpreaderConfig / SculkVeinSpreaderConfig の stateCanBeReplaced。
func (f *multiface) stateCanBeReplaced(reg *Region, pos, sp Pos, face int, s uint16) bool {
	st := &blockstate.States[s]
	def := func() bool {
		return st.Air || st.Block == f.block || (st.Block == "minecraft:water" && st.Fluid != nil && st.Fluid.Source)
	}
	if !f.sculk {
		return def()
	}
	q := sp.Rel(face)
	b := blockstate.States[reg.State(q.X, q.Y, q.Z)].Block
	if b == "minecraft:sculk" || b == "minecraft:sculk_catalyst" || b == "minecraft:moving_piston" {
		return false
	}
	if abs32(pos.X-sp.X)+abs32(pos.Y-sp.Y)+abs32(pos.Z-sp.Z) == 2 {
		o := pos.Rel(oppositeDir[face])
		if blockstate.States[reg.State(o.X, o.Y, o.Z)].Sturdy[face] == '1' {
			return false
		}
	}
	if fl := st.Fluid; fl != nil && fl.Amount > 0 && !(fl.Type == "minecraft:water" && fl.Source) {
		return false
	}
	if BlockTag("fire")[s] {
		return false
	}
	return st.Replaceable || def()
}

// spreadPos は SpreadType.getSpreadPos(pos, spreadDirection, face)。
func spreadPos(kind int, pos Pos, dir, face int) (Pos, int) {
	switch kind {
	case 0: // SAME_POSITION
		return pos, dir
	case 1: // SAME_PLANE
		return pos.Rel(dir), face
	}
	return pos.Rel(dir).Rel(face), oppositeDir[dir] // WRAP_AROUND
}

func axisOf(d int) int { return [6]int{1, 1, 2, 2, 0, 0}[d] }

// spreadFromFaceTowardDirection は MultifaceSpreader.spreadFromFaceTowardDirection(置けたら true)。
func (f *multiface) spreadFromFaceTowardDirection(reg *Region, s uint16, pos Pos, face, dir int) bool {
	if axisOf(dir) == axisOf(face) {
		return false
	}
	other := f.sculk && blockstate.States[s].Block != "minecraft:sculk_vein"
	if !other && (!f.hasFace(s, face) || f.hasFace(s, dir)) {
		return false
	}
	// feature が使う getSpreader() は DEFAULT_SPREAD_ORDER(SAME_POSITION, SAME_PLANE, WRAP_AROUND)
	for k := 0; k < 3; k++ {
		sp, sf := spreadPos(k, pos, dir, face)
		cur := reg.State(sp.X, sp.Y, sp.Z)
		// canSpreadInto
		if !f.stateCanBeReplaced(reg, pos, sp, sf, cur) {
			continue
		}
		if !f.validForPlacement(reg, cur, sp, sf) {
			continue
		}
		// spreadToFace → placeBlock
		ns, ok := f.stateForPlacement(reg, cur, sp, sf)
		if !ok {
			return false
		}
		reg.SetBlock(sp.X, sp.Y, sp.Z, ns)
		return true
	}
	return false
}

// validForPlacement は MultifaceBlock.isValidStateForPlacement。
func (f *multiface) validForPlacement(reg *Region, s uint16, p Pos, d int) bool {
	if f.hasFace(s, d) {
		return false
	}
	q := p.Rel(d)
	return canAttachToFace(reg.State(q.X, q.Y, q.Z), d)
}

// spreadFromFaceTowardRandomDirection は Direction.allShuffled の順に試し、最初に置けた所で止める。
func (f *multiface) spreadFromFaceTowardRandomDirection(reg *Region, r Random, s uint16, pos Pos, face int) {
	dirs := []int{0, 1, 2, 3, 4, 5}
	shuffleDirs(dirs, r)
	for _, d := range dirs {
		if f.spreadFromFaceTowardDirection(reg, s, pos, face, d) {
			return
		}
	}
}

func (f *multiface) placeGrowthIfPossible(reg *Region, r Random, pos Pos, s uint16, dirs []int) bool {
	for _, d := range dirs {
		q := pos.Rel(d)
		if !f.canBePlacedOn(reg.State(q.X, q.Y, q.Z)) {
			continue
		}
		ns, ok := f.stateForPlacement(reg, s, pos, d)
		if !ok {
			return false
		}
		reg.SetBlock(pos.X, pos.Y, pos.Z, ns)
		if r.NextFloat() < f.chance {
			f.spreadFromFaceTowardRandomDirection(reg, r, ns, pos, d)
		}
		return true
	}
	return false
}

func (f *multiface) Place(reg *Region, r Random, origin Pos) bool {
	s0 := reg.State(origin.X, origin.Y, origin.Z)
	if !isAirOrWaterBlock(s0) {
		return false
	}
	dirs := append([]int(nil), f.validDirOrder...)
	shuffleDirs(dirs, r)
	if f.placeGrowthIfPossible(reg, r, origin, s0, dirs) {
		return true
	}
	for _, d := range dirs {
		var ex []int
		for _, v := range f.validDirOrder {
			if v != oppositeDir[d] {
				ex = append(ex, v)
			}
		}
		shuffleDirs(ex, r)
		for i := 0; i < f.searchRange; i++ {
			// 実装どおり setWithOffset(origin, d)(毎回 origin の隣を見る)
			q := origin.Rel(d)
			cs := reg.State(q.X, q.Y, q.Z)
			if !isAirOrWaterBlock(cs) && blockstate.States[cs].Block != f.block {
				break
			}
			if f.placeGrowthIfPossible(reg, r, q, cs, ex) {
				return true
			}
		}
	}
	return false
}

func init() { featureTypes["no_op"] = func(map[string]any) Feature { return noOp{} } }

// noOp は NoneFeature(何もせず成功を返す)。
type noOp struct{}

func (noOp) Place(*Region, Random, Pos) bool { return true }
