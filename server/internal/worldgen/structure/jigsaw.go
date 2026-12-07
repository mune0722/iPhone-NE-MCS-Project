package structure

import (
	"encoding/json"
	"fmt"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
)

// Junction は JigsawJunction。
type Junction struct {
	SourceX, SourceGroundY, SourceZ, DeltaY int32
	DestProj                                string
}

// Piece は PoolElementStructurePiece(ジグソーのピース)。
type Piece struct {
	Element          *Element
	X, Y, Z          int32 // position
	GroundLevelDelta int32
	Rot              Rotation
	BB               BBox
	GenDepth         int32
	Junctions        []Junction
	Liquid           string // liquid_settings(apply_waterlogging / ignore_waterlogging)
	// ジグソーでないピース(廃坑など)。Impl が非 nil なら Element は nil。
	Impl   PieceImpl
	Orient pieceOrient
}

func (p *Piece) move(dx, dy, dz int32) {
	p.BB = p.BB.Moved(dx, dy, dz)
	if p.Impl != nil {
		p.Impl.MoveExtra(dx, dy, dz)
	}
	p.X += dx
	p.Y += dy
	p.Z += dz
}

// World は構造物の開始位置を決めるのに要る世界の情報(ChunkGenerator・BiomeSource・RandomState 相当)。
type World interface {
	// BaseHeight は ChunkGenerator.getFirstFreeHeight / getBaseHeight。
	BaseHeight(x, z int32, hm terrain.Heightmap) int32
	// NoiseBiome はクォート座標のバイオーム名(minecraft: なし)。
	NoiseBiome(qx, qy, qz int32) string
}

const (
	worldMinY = -64
	worldMaxY = 319
)

// GenContext は Structure$GenerationContext。
type GenContext struct {
	World      World
	Seed       int64
	ChunkX     int32
	ChunkZ     int32
	Random     *rng.Legacy
	ValidBiome func(biome string) bool
}

// NewGenContext は GenerationContext の makeRandom(WorldgenRandom.setLargeFeatureSeed(seed, chunkX, chunkZ))込み。
func NewGenContext(w World, seed int64, cx, cz int32, valid func(string) bool) *GenContext {
	r := rng.NewLegacy(0)
	setLargeFeatureSeed(r, seed, cx, cz)
	return &GenContext{World: w, Seed: seed, ChunkX: cx, ChunkZ: cz, Random: r, ValidBiome: valid}
}

func (c *GenContext) biomeAt(x, y, z int32) string {
	return trimNS(c.World.NoiseBiome(x>>2, y>>2, z>>2))
}

// couldStructureExistInColumn は GenerationContext.couldStructureExistInColumn(x, z, minY, maxY)。
func (c *GenContext) couldStructureExistInColumn(x, z, minY, maxY int32) bool {
	qx, qz := x>>2, z>>2
	for qy := minY >> 2; qy <= maxY>>2; qy++ {
		if c.ValidBiome(trimNS(c.World.NoiseBiome(qx, qy, qz))) {
			return true
		}
	}
	return false
}

// JigsawStructure は structure/*.json の type=jigsaw。
type JigsawStructure struct {
	Name           string
	Biomes         string
	StartPool      string
	Size           int32
	StartY         int32
	StartJigsaw    string // 空なら指定なし
	MaxHorizontal  int32
	MaxVertical    int32
	UseHack        bool
	ProjectToMap   string // WORLD_SURFACE_WG など(空なら指定なし)
	PaddingTop     int32
	PaddingBottom  int32
	LiquidSettings string
	Step           string
	Adaptation     string
}

func parseJigsawStructure(name string, raw json.RawMessage) (*JigsawStructure, error) {
	var j struct {
		Biomes      string          `json:"biomes"`
		StartPool   string          `json:"start_pool"`
		Size        int32           `json:"size"`
		StartHeight map[string]int  `json:"start_height"`
		StartJigsaw string          `json:"start_jigsaw_name"`
		MaxDist     json.RawMessage `json:"max_distance_from_center"`
		UseHack     bool            `json:"use_expansion_hack"`
		Project     string          `json:"project_start_to_heightmap"`
		Padding     json.RawMessage `json:"dimension_padding"`
		Liquid      string          `json:"liquid_settings"`
		Aliases     []any           `json:"pool_aliases"`
		Step        string          `json:"step"`
		Adapt       string          `json:"terrain_adaptation"`
	}
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, err
	}
	if len(j.Aliases) > 0 {
		return nil, fmt.Errorf("%s: pool_aliases は未対応", name)
	}
	s := &JigsawStructure{Name: name, Biomes: j.Biomes, StartPool: trimNS(j.StartPool), Size: j.Size, StartJigsaw: trimNS(j.StartJigsaw),
		UseHack: j.UseHack, ProjectToMap: j.Project, LiquidSettings: j.Liquid, Step: j.Step, Adaptation: j.Adapt}
	if s.LiquidSettings == "" {
		s.LiquidSettings = "apply_waterlogging"
	}
	if v, ok := j.StartHeight["absolute"]; ok && len(j.StartHeight) == 1 {
		s.StartY = int32(v)
	} else {
		return nil, fmt.Errorf("%s: start_height %v は未対応", name, j.StartHeight)
	}
	var n int32
	if err := json.Unmarshal(j.MaxDist, &n); err == nil {
		s.MaxHorizontal, s.MaxVertical = n, n
	} else {
		var m struct{ Horizontal, Vertical int32 }
		if err := json.Unmarshal(j.MaxDist, &m); err != nil {
			return nil, err
		}
		s.MaxHorizontal, s.MaxVertical = m.Horizontal, m.Vertical
	}
	if len(j.Padding) > 0 {
		var m struct{ Top, Bottom int32 }
		var k int32
		if json.Unmarshal(j.Padding, &k) == nil {
			s.PaddingTop, s.PaddingBottom = k, k
		} else if err := json.Unmarshal(j.Padding, &m); err == nil {
			s.PaddingTop, s.PaddingBottom = m.Top, m.Bottom
		}
	}
	return s, nil
}

// shape は VoxelShape(外枠から、置いたボックスを引いたもの。座標は整数、max は排他的)。
type shape struct {
	x0, y0, z0, x1, y1, z1 int32
	holes                  []BBox
}

func shapeOfBox(b BBox) *shape {
	return &shape{b.MinX, b.MinY, b.MinZ, b.MaxX + 1, b.MaxY + 1, b.MaxZ + 1, nil}
}

// fits は「AABB.of(box).deflate(0.25) が形に収まる」(joinIsNotEmpty(ONLY_SECOND) が偽)。
// 0.25 縮めても整数ボックス同士の重なりは変わらないので整数で判定する。
func (s *shape) fits(b BBox) bool {
	if b.MinX < s.x0 || b.MinY < s.y0 || b.MinZ < s.z0 || b.MaxX+1 > s.x1 || b.MaxY+1 > s.y1 || b.MaxZ+1 > s.z1 {
		return false
	}
	for _, h := range s.holes {
		if b.Intersects(h) {
			return false
		}
	}
	return true
}

func (s *shape) subtract(b BBox) { s.holes = append(s.holes, b) }

// holder は MutableObject<VoxelShape>。
type holder struct{ s *shape }

type pieceState struct {
	piece *Piece
	free  *holder
	depth int32
	prio  int32
}

// seqQueue は SequencedPriorityIterator(優先度の高い順、同じ優先度は追加順)。
type seqQueue struct {
	q    map[int32][]pieceState
	prio []int32
}

func (s *seqQueue) add(st pieceState, prio int32) {
	if s.q == nil {
		s.q = map[int32][]pieceState{}
	}
	if _, ok := s.q[prio]; !ok {
		s.prio = append(s.prio, prio)
	}
	s.q[prio] = append(s.q[prio], st)
}

func (s *seqQueue) next() (pieceState, bool) {
	best, ok := int32(0), false
	for _, p := range s.prio {
		if len(s.q[p]) > 0 && (!ok || p > best) {
			best, ok = p, true
		}
	}
	if !ok {
		return pieceState{}, false
	}
	st := s.q[best][0]
	s.q[best] = s.q[best][1:]
	return st, true
}

func (s *JigsawStructure) hmType() terrain.Heightmap {
	switch s.ProjectToMap {
	case "WORLD_SURFACE_WG":
		return terrain.WorldSurfaceWG
	case "OCEAN_FLOOR_WG":
		return terrain.OceanFloorWG
	}
	panic("structure: project_start_to_heightmap " + s.ProjectToMap + " は未対応")
}

// FindGenerationPoint は JigsawStructure.findGenerationPoint + JigsawPlacement.addPieces。
// 開始位置(スタブの位置)とピース列を返す。ok が偽なら開始できない(Optional.empty)。
func (s *JigsawStructure) FindGenerationPoint(c *GenContext) (px, py, pz int32, pieces []*Piece, ok bool) {
	if s.StartJigsaw != "" {
		panic("structure: start_jigsaw_name は未対応(" + s.Name + ")")
	}
	startX, startY, startZ := c.ChunkX*16, s.StartY, c.ChunkZ*16
	r := c.Random
	rot := Rotation(r.NextIntN(4)) // Rotation.getRandom
	pool := GetPool(s.StartPool)
	if pool == nil {
		panic("structure: プールがない " + s.StartPool)
	}
	el := pool.RandomTemplate(r)
	if el == Empty {
		return 0, 0, 0, nil, false
	}
	// 開始ジグソー名なし: 位置は開始位置そのまま
	pieceX, pieceY, pieceZ := startX, startY, startZ
	start := &Piece{Element: el, X: pieceX, Y: pieceY, Z: pieceZ, GroundLevelDelta: el.GroundLevelDelta(), Rot: rot,
		BB: el.BoundingBox(pieceX, pieceY, pieceZ, rot), Liquid: s.LiquidSettings}
	bb := start.BB
	centerX := (bb.MaxX + bb.MinX) / 2
	centerZ := (bb.MaxZ + bb.MinZ) / 2
	var y int32
	if s.ProjectToMap == "" {
		y = pieceY
	} else {
		if !c.couldStructureExistInColumn(centerX, centerZ, worldMinY, worldMaxY) {
			return 0, 0, 0, nil, false
		}
		y = startY + c.World.BaseHeight(centerX, centerZ, s.hmType())
	}
	groundY := bb.MinY + start.GroundLevelDelta
	start.move(0, y-groundY, 0)
	if s.PaddingTop != 0 || s.PaddingBottom != 0 {
		lo, hi := worldMinY+s.PaddingBottom, worldMaxY-s.PaddingTop
		if start.BB.MinY < lo || start.BB.MaxY > hi {
			return 0, 0, 0, nil, false
		}
	}
	stubY := y + 0
	// consumer(JigsawPlacement.lambda$addPieces$2)
	list := []*Piece{start}
	if s.Size > 0 {
		hy0 := max(stubY-s.MaxVertical, worldMinY+s.PaddingBottom)
		hy1 := min(stubY+s.MaxVertical+1, worldMaxY+1-s.PaddingTop)
		outer := &shape{centerX - s.MaxHorizontal, hy0, centerZ - s.MaxHorizontal, centerX + s.MaxHorizontal + 1, hy1, centerZ + s.MaxHorizontal + 1, nil}
		outer.subtract(start.BB)
		pl := &placer{s: s, c: c, r: r, pieces: &list, maxDepth: s.Size}
		pl.tryPlacingChildren(start, &holder{outer}, 0)
		for {
			st, more := pl.queue.next()
			if !more {
				break
			}
			pl.tryPlacingChildren(st.piece, st.free, st.depth)
		}
	}
	return centerX, stubY, centerZ, list, true
}

type placer struct {
	s        *JigsawStructure
	c        *GenContext
	r        *rng.Legacy
	pieces   *[]*Piece
	maxDepth int32
	queue    seqQueue
}

func canAttach(a, b JigsawInfo) bool {
	if a.Front != b.Front.Opposite() {
		return false
	}
	if !a.Rollable && a.Top != b.Top {
		return false
	}
	return !b.HasName || a.Target == b.Name
}

func (p *placer) tryPlacingChildren(piece *Piece, free *holder, depth int32) {
	el := piece.Element
	rigid := el.Projection == "rigid"
	var inside holder
	pbb := piece.BB
	pieceMinY := pbb.MinY
	for _, jig := range el.ShuffledJigsaws(piece.X, piece.Y, piece.Z, piece.Rot, p.r) {
		front := jig.Front
		jx, jy, jz := jig.X, jig.Y, jig.Z
		cx, cy, cz := jx+dirStep[front][0], jy+dirStep[front][1], jz+dirStep[front][2]
		relY := jy - pieceMinY
		surface := int32(-2147483648)
		pool := GetPool(jig.Pool)
		if pool == nil {
			continue
		}
		if pool.Size() == 0 && jig.Pool != "empty" {
			continue
		}
		fallback := GetPool(pool.Fallback)
		if fallback == nil || (fallback.Size() == 0 && pool.Fallback != "empty") {
			continue
		}
		var hold *holder
		if pbb.IsInside(cx, cy, cz) {
			hold = &inside
			if inside.s == nil {
				inside.s = shapeOfBox(pbb)
			}
		} else {
			hold = free
		}
		var cands []*Element
		if depth != p.maxDepth {
			cands = append(cands, pool.ShuffledTemplates(p.r)...)
		}
		cands = append(cands, fallback.ShuffledTemplates(p.r)...)
		prio := jig.PlacePrio
	cand:
		for _, ce := range cands {
			if ce == Empty {
				break
			}
			for _, rot := range shuffledRotations(p.r) {
				cj := ce.ShuffledJigsaws(0, 0, 0, rot, p.r)
				cbox := ce.BoundingBox(0, 0, 0, rot)
				var hack int32
				if p.s.UseHack && cbox.YSpan() <= 16 {
					for _, j := range cj {
						if !cbox.IsInside(j.X+dirStep[j.Front][0], j.Y+dirStep[j.Front][1], j.Z+dirStep[j.Front][2]) {
							continue
						}
						pl := GetPool(j.Pool)
						var a, b int32
						if pl != nil {
							a = pl.MaxSize()
							if fb := GetPool(pl.Fallback); fb != nil {
								b = fb.MaxSize()
							}
						}
						hack = max(hack, max(a, b))
					}
				}
				for _, cjig := range cj {
					if !canAttach(jig, cjig) {
						continue
					}
					ox, oy, oz := cx-cjig.X, cy-cjig.Y, cz-cjig.Z
					_ = oy
					obox := ce.BoundingBox(ox, oy, oz, rot)
					candRigid := ce.Projection == "rigid"
					cjy := cjig.Y
					deltaY := relY - cjy + dirStep[front][1] // 48
					var targetMinY int32                     // 49
					if rigid && candRigid {
						targetMinY = pieceMinY + deltaY
					} else {
						if surface == -2147483648 {
							surface = p.c.World.BaseHeight(jx, jz, terrain.WorldSurfaceWG)
						}
						targetMinY = surface - cjy
					}
					dy := targetMinY - obox.MinY
					nb := obox.Moved(0, dy, 0)
					nx, ny, nz := ox, oy+dy, oz
					if hack > 0 {
						h := max(hack+1, nb.MaxY-nb.MinY)
						nb.Encapsulate(nb.MinX, nb.MinY+h, nb.MinZ)
					}
					if !hold.s.fits(nb) {
						continue
					}
					hold.s.subtract(nb)
					pg := piece.GroundLevelDelta
					var cg int32
					if candRigid {
						cg = pg - deltaY
					} else {
						cg = ce.GroundLevelDelta()
					}
					np := &Piece{Element: ce, X: nx, Y: ny, Z: nz, GroundLevelDelta: cg, Rot: rot, BB: nb, Liquid: p.s.LiquidSettings}
					var jy2 int32
					switch {
					case rigid:
						jy2 = pieceMinY + relY
					case candRigid:
						jy2 = targetMinY + cjy
					default:
						if surface == -2147483648 {
							surface = p.c.World.BaseHeight(jx, jz, terrain.WorldSurfaceWG)
						}
						jy2 = surface + deltaY/2
					}
					piece.Junctions = append(piece.Junctions, Junction{cx, jy2 - relY + pg, cz, deltaY, ce.Projection})
					np.Junctions = append(np.Junctions, Junction{jx, jy2 - cjy + cg, jz, -deltaY, el.Projection})
					*p.pieces = append(*p.pieces, np)
					if depth+1 <= p.maxDepth {
						p.queue.add(pieceState{np, hold, depth + 1, prio}, prio)
					}
					break cand
				}
			}
		}
	}
}

func shuffledRotations(r rng.Source) []Rotation {
	rs := []Rotation{RotNone, RotCW90, RotCW180, RotCCW90}
	shuffle(rs, r)
	return rs
}
