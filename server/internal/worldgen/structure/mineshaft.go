package structure

import (
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
)

// 廃坑(MineshaftPieces / MineshaftStructure)。javap で読んだ内容は struct-notes/mineshaft.md に記録した。

const (
	msNormal = 0
	msMesa   = 1
)

type shaftStates struct {
	air, caveAir, cobweb, spawner, rail, railEW, lava, ironChain uint16
	torchS, torchN                                               uint16
	wood, planks, fence                                          [2]uint16
	fenceW, fenceE                                               [2]uint16
}

var (
	shaftOnce sync.Once
	shaftSt   shaftStates
)

func mustID(block string, kv ...string) uint16 {
	p := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		p[kv[i]] = kv[i+1]
	}
	id, ok := blockstate.ID("minecraft:"+block, p)
	if !ok {
		panic("structure: 状態がない " + block)
	}
	return uint16(id)
}

func shaft() *shaftStates {
	shaftOnce.Do(func() {
		s := &shaftSt
		s.air, s.caveAir = mustID("air"), mustID("cave_air")
		s.cobweb, s.spawner = mustID("cobweb"), mustID("spawner")
		s.rail, s.railEW = mustID("rail", "shape", "north_south"), mustID("rail", "shape", "east_west")
		s.lava, s.ironChain = mustID("lava"), mustID("iron_chain")
		s.torchS, s.torchN = mustID("wall_torch", "facing", "south"), mustID("wall_torch", "facing", "north")
		for i, w := range []string{"oak", "dark_oak"} {
			s.wood[i], s.planks[i], s.fence[i] = mustID(w+"_log"), mustID(w+"_planks"), mustID(w+"_fence")
			s.fenceW[i] = mustID(w+"_fence", "west", "true")
			s.fenceE[i] = mustID(w+"_fence", "east", "true")
		}
	})
	return &shaftSt
}

func stAir() uint16 { return shaft().air }

// piecesBuilder は StructurePiecesBuilder。
type piecesBuilder struct{ pieces []*Piece }

func (b *piecesBuilder) add(p *Piece) { b.pieces = append(b.pieces, p) }

func (b *piecesBuilder) findCollision(bb BBox) *Piece {
	for _, p := range b.pieces {
		if p.BB.Intersects(bb) {
			return p
		}
	}
	return nil
}

func (b *piecesBuilder) bbox() BBox {
	r := b.pieces[0].BB
	for _, p := range b.pieces[1:] {
		r.Encapsulate(p.BB.MinX, p.BB.MinY, p.BB.MinZ)
		r.Encapsulate(p.BB.MaxX, p.BB.MaxY, p.BB.MaxZ)
	}
	return r
}

func (b *piecesBuilder) offsetVertically(dy int32) {
	for _, p := range b.pieces {
		p.move(0, dy, 0)
	}
}

// moveBelowSeaLevel は StructurePiecesBuilder.moveBelowSeaLevel。
func (b *piecesBuilder) moveBelowSeaLevel(sea, minY int32, rnd feature.Random, off int32) int32 {
	lim := sea - off
	bb := b.bbox()
	v := bb.YSpan() + minY + 1
	if v < lim {
		v += rnd.NextIntN(lim - v)
	}
	d := v - bb.MaxY
	b.offsetVertically(d)
	return d
}

func absI(a int32) int32 {
	if a < 0 {
		return -a
	}
	return a
}

// 廃坑ピースの共通部分(MineShaftPiece)。
type shaftCommon struct{ typ int }

type shaftChild interface {
	PieceImpl
	shaftType() int
	addChildren(self, parent *Piece, b *piecesBuilder, rnd feature.Random)
}

func (c shaftCommon) shaftType() int { return c.typ }

func (c shaftCommon) tagBase(extra map[string]any) map[string]any {
	extra["MST"] = int32(c.typ)
	return extra
}

func (c shaftCommon) canRep(e *pieceEnv, x, y, z int32) bool {
	b := blockstate.States[e.getBlock(x, y, z)].Block
	t := c.typ
	return !(b == blockstate.States[shaft().planks[t]].Block || b == blockstate.States[shaft().wood[t]].Block ||
		b == blockstate.States[shaft().fence[t]].Block || b == "minecraft:iron_chain")
}

// isSupportingBox は MineShaftPiece.isSupportingBox。
func (e *pieceEnv) isSupportingBox(x0, x1, y, z int32) bool {
	for x := x0; x <= x1; x++ {
		if isAirState(e.getBlock(x, y+1, z)) {
			return false
		}
	}
	return true
}

// isInInvalidLocation は MineShaftPiece.isInInvalidLocation(周りが液体・深層暗黒のバイオームなら置かない)。
func (e *pieceEnv) isInInvalidLocation() bool {
	b, c := e.p.BB, e.clip
	x0, y0, z0 := max(b.MinX-1, c.MinX), max(b.MinY-1, c.MinY), max(b.MinZ-1, c.MinZ)
	x1, y1, z1 := min(b.MaxX+1, c.MaxX), min(b.MaxY+1, c.MaxY), min(b.MaxZ+1, c.MaxZ)
	biome := e.reg.Biome((x0+x1)/2, (y0+y1)/2, (z0+z1)/2)
	if trimNS(biome) == "deep_dark" {
		return true
	}
	liquid := func(x, y, z int32) bool { return blockstate.States[e.reg.State(x, y, z)].Liquid }
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			if liquid(x, y0, z) || liquid(x, y1, z) {
				return true
			}
		}
	}
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			if liquid(x, y, z0) || liquid(x, y, z1) {
				return true
			}
		}
	}
	for z := z0; z <= z1; z++ {
		for y := y0; y <= y1; y++ {
			if liquid(x0, y, z) || liquid(x1, y, z) {
				return true
			}
		}
	}
	return false
}

// setPlanksBlock は MineShaftPiece.setPlanksBlock。
func (e *pieceEnv) setPlanksBlock(planks uint16, x, y, z int32) {
	if !e.isInterior(x, y, z) {
		return
	}
	p := e.worldPos(x, y, z)
	if !sturdy(e.reg.State(p[0], p[1], p[2]), Up) {
		e.reg.SetBlock(p[0], p[1], p[2], planks)
	}
}

func newShaftPiece(impl shaftChild, depth int32, bb BBox, dir Direction, hasDir bool) *Piece {
	p := &Piece{BB: bb, GenDepth: depth, Impl: impl}
	p.Orient.set(dir, hasDir)
	return p
}

func createRandomShaftPiece(b *piecesBuilder, rnd feature.Random, x, y, z int32, dir Direction, depth int32, typ int) *Piece {
	r := rnd.NextIntN(100)
	switch {
	case r >= 80:
		bb, ok := findCrossing(b, rnd, x, y, z, dir)
		if !ok {
			return nil
		}
		return newShaftPiece(&shaftCrossing{shaftCommon{typ}, bb.YSpan() > 3, dir}, depth, bb, dir, false)
	case r >= 70:
		bb, ok := findStairs(b, x, y, z, dir)
		if !ok {
			return nil
		}
		return newShaftPiece(&shaftStairs{shaftCommon{typ}}, depth, bb, dir, true)
	}
	bb, ok := findCorridorSize(b, rnd, x, y, z, dir)
	if !ok {
		return nil
	}
	c := &shaftCorridor{shaftCommon: shaftCommon{typ}}
	c.hasRails = rnd.NextIntN(3) == 0
	c.spider = !c.hasRails && rnd.NextIntN(23) == 0
	if dir == North || dir == South {
		c.numSections = bb.MaxZ - bb.MinZ + 1
	} else {
		c.numSections = bb.MaxX - bb.MinX + 1
	}
	c.numSections /= 5
	return newShaftPiece(c, depth, bb, dir, true)
}

// generateAndAddPiece は MineshaftPieces.generateAndAddPiece。parent は最初の部屋(全ピースで共通)。
func generateAndAddPiece(parent *Piece, b *piecesBuilder, rnd feature.Random, x, y, z int32, dir Direction, depth int32) *Piece {
	if depth > 8 {
		return nil
	}
	if absI(parent.BB.MinX-x) > 80 || absI(parent.BB.MinZ-z) > 80 {
		return nil
	}
	typ := parent.Impl.(shaftChild).shaftType()
	p := createRandomShaftPiece(b, rnd, x, y, z, dir, depth+1, typ)
	if p != nil {
		b.add(p)
		p.Impl.(shaftChild).addChildren(p, parent, b, rnd)
	}
	return p
}

// ---- Room ----

type shaftRoom struct {
	shaftCommon
	entrances []BBox
}

func (r *shaftRoom) Tag() (string, map[string]any) {
	l := make([]any, len(r.entrances))
	for i, b := range r.entrances {
		l[i] = b.Ints()
	}
	return "minecraft:msroom", r.tagBase(map[string]any{"Entrances": l})
}

func (r *shaftRoom) MoveExtra(dx, dy, dz int32) {
	for i := range r.entrances {
		r.entrances[i] = r.entrances[i].Moved(dx, dy, dz)
	}
}

func (r *shaftRoom) addChildren(self, parent *Piece, b *piecesBuilder, rnd feature.Random) {
	d := self.GenDepth
	bb := self.BB
	h := bb.YSpan() - 3 - 1
	if h <= 0 {
		h = 1
	}
	xs, zs := bb.MaxX-bb.MinX+1, bb.MaxZ-bb.MinZ+1
	for i := int32(0); i < xs; i += 4 {
		i += rnd.NextIntN(xs)
		if i+3 > xs {
			break
		}
		if c := generateAndAddPiece(parent, b, rnd, bb.MinX+i, bb.MinY+rnd.NextIntN(h)+1, bb.MinZ-1, North, d); c != nil {
			cb := c.BB
			r.entrances = append(r.entrances, BBox{cb.MinX, cb.MinY, bb.MinZ, cb.MaxX, cb.MaxY, bb.MinZ + 1})
		}
	}
	for i := int32(0); i < xs; i += 4 {
		i += rnd.NextIntN(xs)
		if i+3 > xs {
			break
		}
		if c := generateAndAddPiece(parent, b, rnd, bb.MinX+i, bb.MinY+rnd.NextIntN(h)+1, bb.MaxZ+1, South, d); c != nil {
			cb := c.BB
			r.entrances = append(r.entrances, BBox{cb.MinX, cb.MinY, bb.MaxZ - 1, cb.MaxX, cb.MaxY, bb.MaxZ})
		}
	}
	for i := int32(0); i < zs; i += 4 {
		i += rnd.NextIntN(zs)
		if i+3 > zs {
			break
		}
		if c := generateAndAddPiece(parent, b, rnd, bb.MinX-1, bb.MinY+rnd.NextIntN(h)+1, bb.MinZ+i, West, d); c != nil {
			cb := c.BB
			r.entrances = append(r.entrances, BBox{bb.MinX, cb.MinY, cb.MinZ, bb.MinX + 1, cb.MaxY, cb.MaxZ})
		}
	}
	for i := int32(0); i < zs; i += 4 {
		i += rnd.NextIntN(zs)
		if i+3 > zs {
			break
		}
		if c := generateAndAddPiece(parent, b, rnd, bb.MaxX+1, bb.MinY+rnd.NextIntN(h)+1, bb.MinZ+i, East, d); c != nil {
			cb := c.BB
			r.entrances = append(r.entrances, BBox{bb.MaxX - 1, cb.MinY, cb.MinZ, bb.MaxX, cb.MaxY, cb.MaxZ})
		}
	}
}

func (r *shaftRoom) PostProcess(e *pieceEnv) {
	e.canRep = r.canRep
	if e.isInInvalidLocation() {
		return
	}
	s := shaft()
	b := e.p.BB
	e.generateBox(b.MinX, b.MinY+1, b.MinZ, b.MaxX, min(b.MinY+3, b.MaxY), b.MaxZ, s.caveAir, s.caveAir, false)
	for _, c := range r.entrances {
		e.generateBox(c.MinX, c.MaxY-2, c.MinZ, c.MaxX, c.MaxY, c.MaxZ, s.caveAir, s.caveAir, false)
	}
	e.generateUpperHalfSphere(b.MinX, b.MinY+4, b.MinZ, b.MaxX, b.MaxY, b.MaxZ, s.caveAir, false)
}

// ---- Crossing ----

type shaftCrossing struct {
	shaftCommon
	twoFloor bool
	dir      Direction
}

func (c *shaftCrossing) Tag() (string, map[string]any) {
	tf := int8(0)
	if c.twoFloor {
		tf = 1
	}
	return "minecraft:mscrossing", c.tagBase(map[string]any{"tf": tf, "D": dataValue2D(c.dir)})
}

func (c *shaftCrossing) MoveExtra(dx, dy, dz int32) {}

func findCrossing(b *piecesBuilder, rnd feature.Random, x, y, z int32, dir Direction) (BBox, bool) {
	h := int32(2)
	if rnd.NextIntN(4) == 0 {
		h = 6
	}
	var bb BBox
	switch dir {
	case South:
		bb = BBox{-1, 0, 0, 3, h, 4}
	case West:
		bb = BBox{-4, 0, -1, 0, h, 3}
	case East:
		bb = BBox{0, 0, -1, 4, h, 3}
	default:
		bb = BBox{-1, 0, -4, 3, h, 0}
	}
	bb = bb.Moved(x, y, z)
	if b.findCollision(bb) != nil {
		return bb, false
	}
	return bb, true
}

func (c *shaftCrossing) addChildren(self, parent *Piece, b *piecesBuilder, rnd feature.Random) {
	d := self.GenDepth
	bb := self.BB
	g := func(x, y, z int32, dir Direction) { generateAndAddPiece(parent, b, rnd, x, y, z, dir, d) }
	switch c.dir {
	case South:
		g(bb.MinX+1, bb.MinY, bb.MaxZ+1, South)
		g(bb.MinX-1, bb.MinY, bb.MinZ+1, West)
		g(bb.MaxX+1, bb.MinY, bb.MinZ+1, East)
	case West:
		g(bb.MinX+1, bb.MinY, bb.MinZ-1, North)
		g(bb.MinX+1, bb.MinY, bb.MaxZ+1, South)
		g(bb.MinX-1, bb.MinY, bb.MinZ+1, West)
	case East:
		g(bb.MinX+1, bb.MinY, bb.MinZ-1, North)
		g(bb.MinX+1, bb.MinY, bb.MaxZ+1, South)
		g(bb.MaxX+1, bb.MinY, bb.MinZ+1, East)
	default:
		g(bb.MinX+1, bb.MinY, bb.MinZ-1, North)
		g(bb.MinX-1, bb.MinY, bb.MinZ+1, West)
		g(bb.MaxX+1, bb.MinY, bb.MinZ+1, East)
	}
	if c.twoFloor {
		y := bb.MinY + 3 + 1
		if rnd.NextBoolean() {
			g(bb.MinX+1, y, bb.MinZ-1, North)
		}
		if rnd.NextBoolean() {
			g(bb.MinX-1, y, bb.MinZ+1, West)
		}
		if rnd.NextBoolean() {
			g(bb.MaxX+1, y, bb.MinZ+1, East)
		}
		if rnd.NextBoolean() {
			g(bb.MinX+1, y, bb.MaxZ+1, South)
		}
	}
}

func (c *shaftCrossing) PostProcess(e *pieceEnv) {
	e.canRep = c.canRep
	if e.isInInvalidLocation() {
		return
	}
	s := shaft()
	planks := s.planks[c.typ]
	b := e.p.BB
	box := func(x0, y0, z0, x1, y1, z1 int32) { e.generateBox(x0, y0, z0, x1, y1, z1, s.caveAir, s.caveAir, false) }
	if c.twoFloor {
		box(b.MinX+1, b.MinY, b.MinZ, b.MaxX-1, b.MinY+3-1, b.MaxZ)
		box(b.MinX, b.MinY, b.MinZ+1, b.MaxX, b.MinY+3-1, b.MaxZ-1)
		box(b.MinX+1, b.MaxY-2, b.MinZ, b.MaxX-1, b.MaxY, b.MaxZ)
		box(b.MinX, b.MaxY-2, b.MinZ+1, b.MaxX, b.MaxY, b.MaxZ-1)
		box(b.MinX+1, b.MinY+3, b.MinZ+1, b.MaxX-1, b.MinY+3, b.MaxZ-1)
	} else {
		box(b.MinX+1, b.MinY, b.MinZ, b.MaxX-1, b.MaxY, b.MaxZ)
		box(b.MinX, b.MinY, b.MinZ+1, b.MaxX, b.MaxY, b.MaxZ-1)
	}
	c.pillar(e, b.MinX+1, b.MinY, b.MinZ+1, b.MaxY)
	c.pillar(e, b.MinX+1, b.MinY, b.MaxZ-1, b.MaxY)
	c.pillar(e, b.MaxX-1, b.MinY, b.MinZ+1, b.MaxY)
	c.pillar(e, b.MaxX-1, b.MinY, b.MaxZ-1, b.MaxY)
	y := b.MinY - 1
	for x := b.MinX; x <= b.MaxX; x++ {
		for z := b.MinZ; z <= b.MaxZ; z++ {
			e.setPlanksBlock(planks, x, y, z)
		}
	}
}

func (c *shaftCrossing) pillar(e *pieceEnv, x, y, z, maxY int32) {
	if !isAirState(e.getBlock(x, maxY+1, z)) {
		s := shaft()
		e.generateBox(x, y, z, x, maxY, z, s.planks[c.typ], s.caveAir, false)
	}
}

// ---- Stairs ----

type shaftStairs struct{ shaftCommon }

func (s *shaftStairs) Tag() (string, map[string]any) {
	return "minecraft:msstairs", s.tagBase(map[string]any{})
}

func (s *shaftStairs) MoveExtra(dx, dy, dz int32) {}

func findStairs(b *piecesBuilder, x, y, z int32, dir Direction) (BBox, bool) {
	var bb BBox
	switch dir {
	case South:
		bb = BBox{0, -5, 0, 2, 2, 8}
	case West:
		bb = BBox{-8, -5, 0, 0, 2, 2}
	case East:
		bb = BBox{0, -5, 0, 8, 2, 2}
	default:
		bb = BBox{0, -5, -8, 2, 2, 0}
	}
	bb = bb.Moved(x, y, z)
	if b.findCollision(bb) != nil {
		return bb, false
	}
	return bb, true
}

func (s *shaftStairs) addChildren(self, parent *Piece, b *piecesBuilder, rnd feature.Random) {
	if !self.Orient.Has {
		return
	}
	d, bb := self.GenDepth, self.BB
	switch self.Orient.Dir {
	case South:
		generateAndAddPiece(parent, b, rnd, bb.MinX, bb.MinY, bb.MaxZ+1, South, d)
	case West:
		generateAndAddPiece(parent, b, rnd, bb.MinX-1, bb.MinY, bb.MinZ, West, d)
	case East:
		generateAndAddPiece(parent, b, rnd, bb.MaxX+1, bb.MinY, bb.MinZ, East, d)
	default:
		generateAndAddPiece(parent, b, rnd, bb.MinX, bb.MinY, bb.MinZ-1, North, d)
	}
}

func (st *shaftStairs) PostProcess(e *pieceEnv) {
	e.canRep = st.canRep
	if e.isInInvalidLocation() {
		return
	}
	s := shaft()
	box := func(x0, y0, z0, x1, y1, z1 int32) { e.generateBox(x0, y0, z0, x1, y1, z1, s.caveAir, s.caveAir, false) }
	box(0, 5, 0, 2, 7, 1)
	box(0, 0, 7, 2, 2, 8)
	for i := int32(0); i < 5; i++ {
		y0 := 5 - i
		if i < 4 {
			y0--
		}
		box(0, y0, 2+i, 2, 7-i, 2+i)
	}
}

// ---- Corridor ----

type shaftCorridor struct {
	shaftCommon
	hasRails, spider, placedSpider bool
	numSections                    int32
}

func b8(b bool) int8 {
	if b {
		return 1
	}
	return 0
}

func (c *shaftCorridor) Tag() (string, map[string]any) {
	return "minecraft:mscorridor", c.tagBase(map[string]any{
		"hr": b8(c.hasRails), "sc": b8(c.spider), "hps": b8(c.placedSpider), "Num": c.numSections,
	})
}

func (c *shaftCorridor) MoveExtra(dx, dy, dz int32) {}

func findCorridorSize(b *piecesBuilder, rnd feature.Random, x, y, z int32, dir Direction) (BBox, bool) {
	n := rnd.NextIntN(3) + 2
	for n > 0 {
		l := n * 5
		var bb BBox
		switch dir {
		case South:
			bb = BBox{0, 0, 0, 2, 2, l - 1}
		case West:
			bb = BBox{-(l - 1), 0, 0, 0, 2, 2}
		case East:
			bb = BBox{0, 0, 0, l - 1, 2, 2}
		default:
			bb = BBox{0, 0, -(l - 1), 2, 2, 0}
		}
		bb = bb.Moved(x, y, z)
		if b.findCollision(bb) == nil {
			return bb, true
		}
		n--
	}
	return BBox{}, false
}

func (c *shaftCorridor) addChildren(self, parent *Piece, b *piecesBuilder, rnd feature.Random) {
	d, bb := self.GenDepth, self.BB
	k := rnd.NextIntN(4)
	o := self.Orient.Dir
	y := func() int32 { return bb.MinY - 1 + rnd.NextIntN(3) }
	g := func(x, yy, z int32, dir Direction, dd int32) { generateAndAddPiece(parent, b, rnd, x, yy, z, dir, dd) }
	if self.Orient.Has {
		switch o {
		case South:
			switch {
			case k <= 1:
				g(bb.MinX, y(), bb.MaxZ+1, o, d)
			case k == 2:
				g(bb.MinX-1, y(), bb.MaxZ-3, West, d)
			default:
				g(bb.MaxX+1, y(), bb.MaxZ-3, East, d)
			}
		case West:
			switch {
			case k <= 1:
				g(bb.MinX-1, y(), bb.MinZ, o, d)
			case k == 2:
				g(bb.MinX, y(), bb.MinZ-1, North, d)
			default:
				g(bb.MinX, y(), bb.MaxZ+1, South, d)
			}
		case East:
			switch {
			case k <= 1:
				g(bb.MaxX+1, y(), bb.MinZ, o, d)
			case k == 2:
				g(bb.MaxX-3, y(), bb.MinZ-1, North, d)
			default:
				g(bb.MaxX-3, y(), bb.MaxZ+1, South, d)
			}
		default:
			switch {
			case k <= 1:
				g(bb.MinX, y(), bb.MinZ-1, o, d)
			case k == 2:
				g(bb.MinX-1, y(), bb.MinZ, West, d)
			default:
				g(bb.MaxX+1, y(), bb.MinZ, East, d)
			}
		}
	}
	if d < 8 {
		if o == North || o == South {
			for z := bb.MinZ + 3; z+3 <= bb.MaxZ; z += 5 {
				switch rnd.NextIntN(5) {
				case 0:
					g(bb.MinX-1, bb.MinY, z, West, d+1)
				case 1:
					g(bb.MaxX+1, bb.MinY, z, East, d+1)
				}
			}
		} else {
			for x := bb.MinX + 3; x+3 <= bb.MaxX; x += 5 {
				switch rnd.NextIntN(5) {
				case 0:
					g(x, bb.MinY, bb.MinZ-1, North, d+1)
				case 1:
					g(x, bb.MinY, bb.MaxZ+1, South, d+1)
				}
			}
		}
	}
}

// createChest は MineShaftCorridor.createChest(チェスト付きトロッコ。エンティティは置けないので乱数だけ消費する)。
func (c *shaftCorridor) createChestMinecart(e *pieceEnv, x, y, z int32) bool {
	p := e.worldPos(x, y, z)
	if !e.clip.inside(p) || !isAirState(e.reg.State(p[0], p[1], p[2])) || isAirState(e.reg.State(p[0], p[1]-1, p[2])) {
		return false
	}
	s := shaft()
	rail := s.railEW
	if e.rnd.NextBoolean() {
		rail = s.rail
	}
	e.placeBlock(rail, x, y, z)
	e.rnd.NextLong() // setLootTable の乱数(エンティティは未対応)
	return true
}

func (c *shaftCorridor) placeSupport(e *pieceEnv, x0, y0, z, y1, x1 int32) {
	if !e.isSupportingBox(x0, x1, y1, z) {
		return
	}
	s := shaft()
	planks := s.planks[c.typ]
	e.generateBox(x0, y0, z, x0, y1-1, z, s.fenceW[c.typ], s.caveAir, false)
	e.generateBox(x1, y0, z, x1, y1-1, z, s.fenceE[c.typ], s.caveAir, false)
	if e.rnd.NextIntN(4) == 0 {
		e.generateBox(x0, y1, z, x0, y1, z, planks, s.caveAir, false)
		e.generateBox(x1, y1, z, x1, y1, z, planks, s.caveAir, false)
	} else {
		e.generateBox(x0, y1, z, x1, y1, z, planks, s.caveAir, false)
		// 松明は else 側だけ(javap: i4==0 の枝は 270 へ goto して戻る)
		e.maybeGenerateBlock(0.05, x0+1, y1, z-1, s.torchS)
		e.maybeGenerateBlock(0.05, x0+1, y1, z+1, s.torchN)
	}
}

func (e *pieceEnv) hasSturdyNeighbours(x, y, z, n int32) bool {
	p := e.worldPos(x, y, z)
	cnt := int32(0)
	for d := Down; d <= East; d++ {
		st := dirStep[d]
		p[0], p[1], p[2] = p[0]+st[0], p[1]+st[1], p[2]+st[2]
		if e.clip.inside(p) && sturdy(e.reg.State(p[0], p[1], p[2]), d.Opposite()) {
			cnt++
			if cnt >= n {
				return true
			}
		}
		p[0], p[1], p[2] = p[0]-st[0], p[1]-st[1], p[2]-st[2]
	}
	return false
}

func (c *shaftCorridor) maybeCobweb(e *pieceEnv, prob float32, x, y, z int32) {
	if e.isInterior(x, y, z) && e.rnd.NextFloat() < prob && e.hasSturdyNeighbours(x, y, z, 2) {
		e.placeBlock(shaft().cobweb, x, y, z)
	}
}

// canSupportCenter は Block.canSupportCenter(pos, DOWN)(下面の中心が支えられるか)。
func canSupportCenterDown(s uint16) bool {
	st := &blockstate.States[s]
	if st.Sturdy[Down] == '1' {
		return true
	}
	if len(st.Block) > 7 && st.Block[len(st.Block)-7:] == "_leaves" {
		return false
	}
	for _, b := range st.Collision {
		if b[1] <= 0 && b[0] <= 0.4375 && b[3] >= 0.5625 && b[2] <= 0.4375 && b[5] >= 0.5625 {
			return true
		}
	}
	return false
}

func isFallingBlock(s uint16) bool {
	b := blockstate.States[s].Block
	switch b {
	case "minecraft:sand", "minecraft:red_sand", "minecraft:gravel", "minecraft:anvil", "minecraft:chipped_anvil",
		"minecraft:damaged_anvil", "minecraft:dragon_egg":
		return true
	}
	return len(b) > 15 && b[len(b)-15:] == "concrete_powder"
}

func fillColumnBetween(e *pieceEnv, s uint16, p [3]int32, from, to int32) {
	for y := from; y < to; y++ {
		e.reg.SetBlock(p[0], y, p[2], s)
	}
}

func (c *shaftCorridor) fillPillarDownOrChainUp(e *pieceEnv, s uint16, x, y, z int32) {
	p := e.worldPos(x, y, z)
	if !e.clip.inside(p) {
		return
	}
	y0 := p[1]
	sh := shaft()
	down, up := true, true
	for i := int32(1); down || up; i++ {
		if down {
			p[1] = y0 - i
			st := e.reg.State(p[0], p[1], p[2])
			rep := isReplaceableByStructures(st) && st != sh.lava && blockstate.States[st].Block != "minecraft:lava"
			if !rep && sturdy(st, Up) {
				fillColumnBetween(e, s, p, y0-i+1, y0)
				return
			}
			down = i <= 20 && rep && p[1] > feature.MinY+1
		}
		if up {
			p[1] = y0 + i
			st := e.reg.State(p[0], p[1], p[2])
			rep := isReplaceableByStructures(st)
			if !rep && canSupportCenterDown(st) && !isFallingBlock(st) {
				p[1] = y0 + 1
				e.reg.SetBlock(p[0], p[1], p[2], sh.fence[c.typ])
				fillColumnBetween(e, sh.ironChain, p, y0+2, y0+i)
				return
			}
			up = i <= 50 && rep && p[1] < feature.MaxY
		}
	}
}

func (c *shaftCorridor) placeDoubleLowerOrUpperSupport(e *pieceEnv, x, y, z int32) {
	s := shaft()
	pb := blockstate.States[s.planks[c.typ]].Block
	if blockstate.States[e.getBlock(x, y, z)].Block == pb {
		c.fillPillarDownOrChainUp(e, s.wood[c.typ], x, y, z)
	}
	if blockstate.States[e.getBlock(x+2, y, z)].Block == pb {
		c.fillPillarDownOrChainUp(e, s.wood[c.typ], x+2, y, z)
	}
}

func (c *shaftCorridor) PostProcess(e *pieceEnv) {
	e.canRep = c.canRep
	if e.isInInvalidLocation() {
		return
	}
	s := shaft()
	l := c.numSections*5 - 1
	planks := s.planks[c.typ]
	e.generateBox(0, 0, 0, 2, 1, l, s.caveAir, s.caveAir, false)
	e.generateMaybeBox(0.8, 0, 2, 0, 2, 2, l, s.caveAir, s.caveAir, false, false)
	if c.spider {
		e.generateMaybeBox(0.6, 0, 0, 0, 2, 1, l, s.cobweb, s.caveAir, false, true)
	}
	for i := int32(0); i < c.numSections; i++ {
		z := 2 + i*5
		c.placeSupport(e, 0, 0, z, 2, 2)
		c.maybeCobweb(e, 0.1, 0, 2, z-1)
		c.maybeCobweb(e, 0.1, 2, 2, z-1)
		c.maybeCobweb(e, 0.1, 0, 2, z+1)
		c.maybeCobweb(e, 0.1, 2, 2, z+1)
		c.maybeCobweb(e, 0.05, 0, 2, z-2)
		c.maybeCobweb(e, 0.05, 2, 2, z-2)
		c.maybeCobweb(e, 0.05, 0, 2, z+2)
		c.maybeCobweb(e, 0.05, 2, 2, z+2)
		if e.rnd.NextIntN(100) == 0 {
			c.createChestMinecart(e, 2, 0, z-1)
		}
		if e.rnd.NextIntN(100) == 0 {
			c.createChestMinecart(e, 0, 0, z+1)
		}
		if c.spider && !c.placedSpider {
			zz := z - 1 + e.rnd.NextIntN(3)
			p := e.worldPos(1, 0, zz)
			if e.clip.inside(p) && e.isInterior(1, 0, zz) {
				c.placedSpider = true
				e.reg.SetBlock(p[0], p[1], p[2], s.spawner)
				// SpawnerBlockEntity.setEntityId は乱数を使わない(spawnPotentials が空)
				e.reg.SetBlockEntity(p[0], p[1], p[2], map[string]any{
					"id": "minecraft:mob_spawner", "Delay": int16(20), "MinSpawnDelay": int16(200), "MaxSpawnDelay": int16(800),
					"SpawnCount": int16(4), "MaxNearbyEntities": int16(6), "RequiredPlayerRange": int16(16), "SpawnRange": int16(4),
					"SpawnData": map[string]any{"entity": map[string]any{"id": "minecraft:cave_spider"}},
				})
			}
		}
	}
	for x := int32(0); x <= 2; x++ {
		for z := int32(0); z <= l; z++ {
			e.setPlanksBlock(planks, x, -1, z)
		}
	}
	c.placeDoubleLowerOrUpperSupport(e, 0, -1, 2)
	if c.numSections > 1 {
		c.placeDoubleLowerOrUpperSupport(e, 0, -1, l-2)
	}
	if c.hasRails {
		for z := int32(0); z <= l; z++ {
			st := e.getBlock(1, -1, z)
			if !isAirState(st) && isSolidRenderState(st) {
				f := float32(0.9)
				if e.isInterior(1, 0, z) {
					f = 0.7
				}
				e.maybeGenerateBlock(f, 1, 0, z, s.rail)
			}
		}
	}
}

// ---- 構造物本体(MineshaftStructure.findGenerationPoint) ----

// mineshaftStub は findGenerationPoint。開始位置と全ピースを返す。
func mineshaftStub(c *GenContext, mesa bool) (px, py, pz int32, pieces []*Piece) {
	rnd := feature.Random(c.Random)
	rnd.NextDouble()
	px, py, pz = c.ChunkX*16+8, 50, c.ChunkZ*16
	typ := msNormal
	if mesa {
		typ = msMesa
	}
	b := &piecesBuilder{}
	room := newShaftPiece(&shaftRoom{shaftCommon: shaftCommon{typ}},
		0, roomBB(rnd, c.ChunkX*16+2, c.ChunkZ*16+2), North, false)
	b.add(room)
	room.Impl.(shaftChild).addChildren(room, room, b, rnd)
	const sea, minY = 63, -64
	var dy int32
	if mesa {
		bb := b.bbox()
		cx := bb.MinX + (bb.MaxX-bb.MinX+1)/2
		cy := bb.MinY + (bb.MaxY-bb.MinY+1)/2
		cz := bb.MinZ + (bb.MaxZ-bb.MinZ+1)/2
		h := c.World.BaseHeight(cx, cz, terrain.WorldSurfaceWG)
		var y int32
		if h <= sea {
			y = sea
		} else {
			y = rnd.NextIntN(h-sea+1) + sea
		}
		dy = y - cy
		b.offsetVertically(dy)
	} else {
		dy = b.moveBelowSeaLevel(sea, minY, rnd, 10)
	}
	return px, py + dy, pz, b.pieces
}

func roomBB(rnd feature.Random, x, z int32) BBox {
	maxX := x + 7 + rnd.NextIntN(6)
	maxY := 54 + rnd.NextIntN(6)
	maxZ := z + 7 + rnd.NextIntN(6)
	return BBox{x, 50, z, maxX, maxY, maxZ}
}
