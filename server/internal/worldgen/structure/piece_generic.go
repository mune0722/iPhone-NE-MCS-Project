package structure

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
)

// PieceImpl はジグソーでない StructurePiece(廃坑・要塞など)の実装。Piece.Impl に入れる。
type PieceImpl interface {
	// PostProcess は StructurePiece.postProcess。
	PostProcess(e *pieceEnv)
	// Tag は createTag の id と、ピースごとの追加タグ(addAdditionalSaveData)。
	Tag() (id string, extra map[string]any)
	// MoveExtra は move(dx,dy,dz) のときに BB 以外に動かす状態。
	MoveExtra(dx, dy, dz int32)
}

// pieceEnv は postProcess 中のピースの作業台(StructurePiece の generateBox・placeBlock など)。
type pieceEnv struct {
	reg    *feature.Region
	p      *Piece
	rnd    feature.Random
	clip   BBox // postProcess の chunkBB(書き込める範囲)
	canRep func(e *pieceEnv, x, y, z int32) bool
}

// pieceOrient は StructurePiece.orientation / rotation / mirror。
type pieceOrient struct {
	Has    bool
	Dir    Direction
	Rot    Rotation
	Mirror bool // LEFT_RIGHT
}

// setOrientation は StructurePiece.setOrientation。
func (o *pieceOrient) set(d Direction, has bool) {
	o.Has, o.Dir = has, d
	o.Rot, o.Mirror = RotNone, false
	if !has {
		return
	}
	switch d {
	case South:
		o.Mirror = true
	case West:
		o.Mirror, o.Rot = true, RotCW90
	case East:
		o.Rot = RotCW90
	}
}

// dataValue2D は Direction.get2DDataValue(南0・西1・北2・東3)。
func dataValue2D(d Direction) int32 {
	switch d {
	case South:
		return 0
	case West:
		return 1
	case North:
		return 2
	}
	return 3
}

func (e *pieceEnv) bb() BBox { return e.p.BB }

func (e *pieceEnv) worldX(x, z int32) int32 {
	o := e.p.Orient
	if !o.Has {
		return x
	}
	switch o.Dir {
	case North, South:
		return e.p.BB.MinX + x
	case West:
		return e.p.BB.MaxX - z
	case East:
		return e.p.BB.MinX + z
	}
	return x
}

func (e *pieceEnv) worldY(y int32) int32 {
	if !e.p.Orient.Has {
		return y
	}
	return y + e.p.BB.MinY
}

func (e *pieceEnv) worldZ(x, z int32) int32 {
	o := e.p.Orient
	if !o.Has {
		return z
	}
	switch o.Dir {
	case North:
		return e.p.BB.MaxZ - z
	case South:
		return e.p.BB.MinZ + z
	case West, East:
		return e.p.BB.MinZ + x
	}
	return z
}

func (e *pieceEnv) worldPos(x, y, z int32) [3]int32 {
	return [3]int32{e.worldX(x, z), e.worldY(y), e.worldZ(x, z)}
}

func (b BBox) inside(p [3]int32) bool { return b.IsInside(p[0], p[1], p[2]) }

// MirrorLR は BlockState.mirror(LEFT_RIGHT)(Z 軸方向の反転: 北と南が入れ替わる)。
func MirrorLR(s uint16) uint16 {
	st := &blockstate.States[s]
	if len(st.Props) == 0 {
		return s
	}
	props := make(map[string]string, len(st.Props))
	for k, v := range st.Props {
		props[k] = v
	}
	swap := func(v string) string {
		switch v {
		case "north":
			return "south"
		case "south":
			return "north"
		}
		return v
	}
	changed := false
	if v, ok := props["facing"]; ok && (v == "north" || v == "south") {
		props["facing"] = swap(v)
		changed = true
	}
	if _, ok := props["north"]; ok {
		if _, ok2 := props["south"]; ok2 {
			props["north"], props["south"] = props["south"], props["north"]
			changed = true
		}
	}
	if v, ok := props["shape"]; ok {
		nv := v
		switch {
		case strings.HasSuffix(st.Block, "_stairs"):
			if f := st.Props["facing"]; f == "north" || f == "south" {
				switch v {
				case "inner_left":
					nv = "inner_right"
				case "inner_right":
					nv = "inner_left"
				case "outer_left":
					nv = "outer_right"
				case "outer_right":
					nv = "outer_left"
				}
			}
		case strings.Contains(v, "north") || strings.Contains(v, "south"):
			parts := strings.Split(v, "_")
			for i, p := range parts {
				parts[i] = swap(p)
			}
			nv = strings.Join(parts, "_")
			if _, ok := blockstate.ID(st.Block, map[string]string{"shape": nv}); !ok && len(parts) == 2 {
				nv = parts[1] + "_" + parts[0]
			}
		}
		if nv != v {
			props["shape"] = nv
			changed = true
		}
	}
	if !changed {
		return s
	}
	id, ok := blockstate.ID(st.Block, props)
	if !ok {
		return s
	}
	return uint16(id)
}

func (e *pieceEnv) getBlock(x, y, z int32) uint16 {
	p := e.worldPos(x, y, z)
	if !e.clip.inside(p) {
		return stAir()
	}
	return e.reg.State(p[0], p[1], p[2])
}

// placeBlock は StructurePiece.placeBlock(clip の外・置換不可なら何もしない。ミラー→回転)。
func (e *pieceEnv) placeBlock(s uint16, x, y, z int32) {
	p := e.worldPos(x, y, z)
	if !e.clip.inside(p) {
		return
	}
	if e.canRep != nil && !e.canRep(e, x, y, z) {
		return
	}
	if e.p.Orient.Mirror {
		s = MirrorLR(s)
	}
	if e.p.Orient.Rot != RotNone {
		s = uint16(RotateState(int32(s), e.p.Orient.Rot))
	}
	e.reg.SetBlock(p[0], p[1], p[2], s)
	if s != shaft().caveAir && feature.IsShapeCheckBlock(s) {
		e.reg.MarkShape(p[0], p[1], p[2]) // SHAPE_CHECK_BLOCKS は完成時に隣に合わせて更新される
	}
}

// isInterior は StructurePiece.isInterior((x, y+1, z) が clip の中で、OCEAN_FLOOR_WG の高さより下)。
func (e *pieceEnv) isInterior(x, y, z int32) bool {
	p := e.worldPos(x, y+1, z)
	if !e.clip.inside(p) {
		return false
	}
	return p[1] < e.reg.Height(feature.OceanFloorWG, p[0], p[2])
}

func (e *pieceEnv) generateAirBox(x0, y0, z0, x1, y1, z1 int32) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for z := z0; z <= z1; z++ {
				e.placeBlock(stAir(), x, y, z)
			}
		}
	}
}

// generateBox は StructurePiece.generateBox(y・x・z の順)。
func (e *pieceEnv) generateBox(x0, y0, z0, x1, y1, z1 int32, edge, fill uint16, skipAir bool) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for z := z0; z <= z1; z++ {
				if skipAir && isAirState(e.getBlock(x, y, z)) {
					continue
				}
				if y == y0 || y == y1 || x == x0 || x == x1 || z == z0 || z == z1 {
					e.placeBlock(edge, x, y, z)
				} else {
					e.placeBlock(fill, x, y, z)
				}
			}
		}
	}
}

// generateMaybeBox は generateMaybeBox(セルごとに nextFloat を引き、確率を超えたら飛ばす)。
func (e *pieceEnv) generateMaybeBox(prob float32, x0, y0, z0, x1, y1, z1 int32, edge, fill uint16, skipAir, hasInterior bool) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for z := z0; z <= z1; z++ {
				if e.rnd.NextFloat() > prob {
					continue
				}
				if skipAir && isAirState(e.getBlock(x, y, z)) {
					continue
				}
				if hasInterior && !e.isInterior(x, y, z) {
					continue
				}
				if y == y0 || y == y1 || x == x0 || x == x1 || z == z0 || z == z1 {
					e.placeBlock(edge, x, y, z)
				} else {
					e.placeBlock(fill, x, y, z)
				}
			}
		}
	}
}

func (e *pieceEnv) maybeGenerateBlock(prob float32, x, y, z int32, s uint16) {
	if e.rnd.NextFloat() < prob {
		e.placeBlock(s, x, y, z)
	}
}

// generateUpperHalfSphere は generateUpperHalfSphere(float 計算。FMA にならないよう mulF を使う)。
func (e *pieceEnv) generateUpperHalfSphere(x0, y0, z0, x1, y1, z1 int32, s uint16, skipAir bool) {
	dx := float32(x1 - x0 + 1)
	dy := float32(y1 - y0 + 1)
	dz := float32(z1 - z0 + 1)
	cx := float32(x0) + dx/2
	cz := float32(z0) + dz/2
	for y := y0; y <= y1; y++ {
		ny := float32(y-y0) / dy
		for x := x0; x <= x1; x++ {
			nx := (float32(x) - cx) / mulF(dx, 0.5)
			for z := z0; z <= z1; z++ {
				nz := (float32(z) - cz) / mulF(dz, 0.5)
				if skipAir && isAirState(e.getBlock(x, y, z)) {
					continue
				}
				d := mulF(nx, nx)
				d += mulF(ny, ny)
				d += mulF(nz, nz)
				if d <= 1.05 {
					e.placeBlock(s, x, y, z)
				}
			}
		}
	}
}

// isReplaceableByStructures は StructurePiece.isReplaceableByStructures。
func isReplaceableByStructures(s uint16) bool {
	st := &blockstate.States[s]
	return st.Air || st.Liquid || st.Block == "minecraft:glow_lichen" || st.Block == "minecraft:seagrass" || st.Block == "minecraft:tall_seagrass"
}

func isAirState(s uint16) bool { return blockstate.States[s].Air }

func isSolidRenderState(s uint16) bool {
	st := &blockstate.States[s]
	return st.Occlude && st.OccFaces == "FFFFFF"
}

// sturdy は BlockState.isFaceSturdy(面)(面の並びは 下・上・北・南・西・東 = Direction の番号)。
func sturdy(s uint16, d Direction) bool { return blockstate.States[s].Sturdy[int(d)] == '1' }

// reorient は StructurePiece.reorient(チェストの向きを周りの壁から決める)。
func (e *pieceEnv) reorient(p [3]int32, s uint16) uint16 {
	get := func(d Direction) uint16 {
		st := dirStep[d]
		return e.reg.State(p[0]+st[0], p[1]+st[1], p[2]+st[2])
	}
	var dir Direction
	has := false
	for _, d := range []Direction{North, East, South, West} {
		n := get(d)
		if blockstate.States[n].Block == "minecraft:chest" {
			return s
		}
		if isSolidRenderState(n) {
			if !has {
				dir, has = d, true
			} else {
				has = false
				break
			}
		}
	}
	setFacing := func(d Direction) uint16 {
		id, ok := blockstate.With(int32(s), "facing", dirNames[d])
		if !ok {
			return s
		}
		return uint16(id)
	}
	if has {
		return setFacing(dir.Opposite())
	}
	f := dirByName(blockstate.States[s].Props["facing"])
	if isSolidRenderState(get(f)) {
		f = f.Opposite()
		if isSolidRenderState(get(f)) {
			f = clockWise(f)
			if isSolidRenderState(get(f)) {
				f = f.Opposite()
			}
		}
	}
	return setFacing(f)
}

func clockWise(d Direction) Direction {
	switch d {
	case North:
		return East
	case East:
		return South
	case South:
		return West
	case West:
		return North
	}
	return d
}

var _ = mulF
