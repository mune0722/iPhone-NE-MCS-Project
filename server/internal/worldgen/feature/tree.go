package feature

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

func init() {
	featureTypes["tree"] = parseTree
}

// horizontalDirs は Direction.Plane.HORIZONTAL の並び(北, 東, 南, 西)。
var horizontalDirs = [4]int{2, 5, 3, 4}

const (
	dirDown  = 0
	dirUp    = 1
	dirNorth = 2
	dirSouth = 3
	dirWest  = 4
	dirEast  = 5
)

func opposite(d int) int { return [6]int{1, 0, 3, 2, 5, 4}[d] }

// clockWise は Direction.getClockWise(水平のみ)。
func clockWise(d int) int {
	switch d {
	case dirNorth:
		return dirEast
	case dirEast:
		return dirSouth
	case dirSouth:
		return dirWest
	case dirWest:
		return dirNorth
	}
	panic("feature: clockWise")
}

// counterClockWise は Direction.getCounterClockWise。
func counterClockWise(d int) int { return opposite(clockWise(d)) }

func (p Pos) Above(n int32) Pos { return Pos{p.X, p.Y + n, p.Z} }
func (p Pos) Below(n int32) Pos { return Pos{p.X, p.Y - n, p.Z} }
func (p Pos) Move(d int, n int32) Pos {
	return Pos{p.X + dirVec[d][0]*n, p.Y + dirVec[d][1]*n, p.Z + dirVec[d][2]*n}
}

func randomHorizontal(r Random) int { return horizontalDirs[r.NextIntN(4)] }

// treeLevel は木の配置が使う LevelSimulatedReader / WorldGenLevel の読み書き。
type treeCtx struct {
	reg *Region
	cfg *treeConfig
	r   Random
	// 木が置いたブロックの集合(Java の HashSet と同じ走査順)
	roots, trunk, foliage, deco *JSet
}

type treeConfig struct {
	trunkProvider stateProvider
	trunk         trunkPlacer
	foliageProv   stateProvider
	foliage       foliagePlacer
	root          rootPlacer
	size          featureSize
	decorators    []treeDecorator
	ignoreVines   bool
	below         stateProvider
}

type featureSize interface {
	sizeAtHeight(treeHeight, y int32) int32
	minClipped() (int32, bool)
}

type twoLayers struct {
	limit, lower, upper int32
	minClip             int32
	hasMin              bool
}

func (t twoLayers) sizeAtHeight(_, y int32) int32 {
	if y < t.limit {
		return t.lower
	}
	return t.upper
}
func (t twoLayers) minClipped() (int32, bool) { return t.minClip, t.hasMin }

type threeLayers struct {
	limit, upperLimit, lower, middle, upper int32
	minClip                                 int32
	hasMin                                  bool
}

func (t threeLayers) sizeAtHeight(h, y int32) int32 {
	if y < t.limit {
		return t.lower
	}
	if y >= h-t.upperLimit {
		return t.upper
	}
	return t.middle
}
func (t threeLayers) minClipped() (int32, bool) { return t.minClip, t.hasMin }

func optInt(m map[string]any, k string, def int32) int32 {
	if v, ok := m[k]; ok {
		return asInt(v)
	}
	return def
}

func parseFeatureSize(m map[string]any) featureSize {
	mc, has := m["min_clipped_height"]
	var minClip int32
	if has {
		minClip = asInt(mc)
	}
	switch typeOf(m) {
	case "two_layers_feature_size":
		return twoLayers{optInt(m, "limit", 1), optInt(m, "lower_size", 0), optInt(m, "upper_size", 1), minClip, has}
	case "three_layers_feature_size":
		return threeLayers{optInt(m, "limit", 1), optInt(m, "upper_limit", 1), optInt(m, "lower_size", 0),
			optInt(m, "middle_size", 1), optInt(m, "upper_size", 1), minClip, has}
	}
	panic(ErrUnsupported{"feature_size " + typeOf(m)})
}

type tree struct{ cfg *treeConfig }

func parseTree(m map[string]any) Feature {
	c := &treeConfig{}
	c.trunkProvider = parseStateProvider(m["trunk_provider"])
	c.trunk = parseTrunkPlacer(asMap(m["trunk_placer"]))
	c.foliageProv = parseStateProvider(m["foliage_provider"])
	c.foliage = parseFoliagePlacer(asMap(m["foliage_placer"]))
	if v, ok := m["root_placer"]; ok {
		c.root = parseRootPlacer(asMap(v))
	}
	c.size = parseFeatureSize(asMap(m["minimum_size"]))
	for _, e := range asList(m["decorators"]) {
		c.decorators = append(c.decorators, parseTreeDecorator(asMap(e)))
	}
	if b, ok := m["ignore_vines"].(bool); ok {
		c.ignoreVines = b
	}
	if v, ok := m["below_trunk_provider"]; ok {
		c.below = parseStateProvider(v)
	} else {
		c.below = parseStateProvider("soil_beneath_tree")
	}
	return &tree{c}
}

// ---- 読み書き ----

func isAirState(s uint16) bool { return blockstate.States[s].Air }

func validTreeState(s uint16) bool {
	return blockstate.States[s].Air || BlockTag("replaceable_by_trees")[s]
}

// validTreePos は TreeFeature.validTreePos。
func validTreePos(reg *Region, p Pos) bool { return validTreeState(reg.State(p.X, p.Y, p.Z)) }

func isAirOrLeaves(reg *Region, p Pos) bool {
	s := reg.State(p.X, p.Y, p.Z)
	return blockstate.States[s].Air || BlockTag("leaves")[s]
}

func isVine(reg *Region, p Pos) bool {
	return blockstate.States[reg.State(p.X, p.Y, p.Z)].Block == "minecraft:vine"
}

func (c *treeCtx) setBlock(p Pos, s uint16) { c.reg.SetBlock(p.X, p.Y, p.Z, s) }

// trunkSet は TreeFeature の trunkSetter(幹・根の下のブロックなど)。
func (c *treeCtx) trunkSet(p Pos, s uint16) {
	c.trunk.Add(p)
	c.setBlock(p, s)
}

func (c *treeCtx) rootSet(p Pos, s uint16) {
	c.roots.Add(p)
	c.setBlock(p, s)
}

func (c *treeCtx) foliageSet(p Pos, s uint16) {
	c.foliage.Add(p)
	c.setBlock(p, s)
}

func (c *treeCtx) decoSet(p Pos, s uint16) {
	c.deco.Add(p)
	c.setBlock(p, s)
}

// Place は TreeFeature.place。
func (t *tree) Place(reg *Region, r Random, origin Pos) bool {
	c := &treeCtx{reg: reg, cfg: t.cfg, r: r, roots: NewJSet(), trunk: NewJSet(), foliage: NewJSet(), deco: NewJSet()}
	if !c.doPlace(origin) {
		return false
	}
	if c.trunk.Len() == 0 && c.foliage.Len() == 0 {
		return false
	}
	if len(t.cfg.decorators) > 0 {
		dc := newDecoCtx(c)
		for _, d := range t.cfg.decorators {
			d.place(dc)
		}
	}
	// BoundingBox.encapsulatingPositions(trunk + foliage + decoration + roots)
	var all []Pos
	all = append(all, c.trunk.Slice()...)
	all = append(all, c.foliage.Slice()...)
	all = append(all, c.deco.Slice()...)
	all = append(all, c.roots.Slice()...)
	if len(all) == 0 {
		return false
	}
	bb := boundsOf(all)
	full, sx, sy, sz := c.updateLeaves(bb)
	c.updateShapeAtEdge(full, sx, sy, sz, bb.minX, bb.minY, bb.minZ)
	return true
}

type boundingBox struct{ minX, minY, minZ, maxX, maxY, maxZ int32 }

func boundsOf(ps []Pos) boundingBox {
	b := boundingBox{ps[0].X, ps[0].Y, ps[0].Z, ps[0].X, ps[0].Y, ps[0].Z}
	for _, p := range ps[1:] {
		b.minX, b.maxX = min(b.minX, p.X), max(b.maxX, p.X)
		b.minY, b.maxY = min(b.minY, p.Y), max(b.maxY, p.Y)
		b.minZ, b.maxZ = min(b.minZ, p.Z), max(b.maxZ, p.Z)
	}
	return b
}

func (b boundingBox) inside(p Pos) bool {
	return p.X >= b.minX && p.X <= b.maxX && p.Y >= b.minY && p.Y <= b.maxY && p.Z >= b.minZ && p.Z <= b.maxZ
}

// updateLeaves は TreeFeature.updateLeaves(幹からの距離で葉の distance を設定する)。
func (c *treeCtx) updateLeaves(bb boundingBox) (full []bool, sx, sy, sz int32) {
	sx, sy, sz = bb.maxX-bb.minX+1, bb.maxY-bb.minY+1, bb.maxZ-bb.minZ+1
	full = make([]bool, int(sx)*int(sy)*int(sz))
	at := func(p Pos) int { return (int(p.X-bb.minX)*int(sy)+int(p.Y-bb.minY))*int(sz) + int(p.Z-bb.minZ) }
	for _, p := range c.deco.Slice() {
		if bb.inside(p) {
			full[at(p)] = true
		}
	}
	for _, p := range c.roots.Slice() {
		if bb.inside(p) {
			full[at(p)] = true
		}
	}
	var toCheck [7]*JSet
	for i := range toCheck {
		toCheck[i] = NewJSet()
	}
	for _, p := range c.trunk.Slice() {
		toCheck[0].Add(p)
	}
	logsTag := BlockTag("prevents_nearby_leaf_decay")
	smallest := 0
	for {
		for smallest < 7 && toCheck[smallest].Len() == 0 {
			smallest++
		}
		if smallest >= 7 {
			break
		}
		p, _ := toCheck[smallest].PopFirst()
		if !bb.inside(p) {
			continue
		}
		if smallest != 0 {
			s := c.reg.State(p.X, p.Y, p.Z)
			if ns, ok := blockstate.With(int32(s), "distance", itoa32(int32(smallest))); ok {
				c.setBlock(p, uint16(ns))
			}
		}
		full[at(p)] = true
		for d := 0; d < 6; d++ {
			q := p.Rel(d)
			if !bb.inside(q) || full[at(q)] {
				continue
			}
			s := c.reg.State(q.X, q.Y, q.Z)
			var dist int32
			if logsTag[s] {
				dist = 0
			} else if v, ok := blockstate.States[s].Props["distance"]; ok {
				dist = atoi32(v)
			} else {
				continue
			}
			nd := min(dist, int32(smallest)+1)
			if nd < 7 {
				toCheck[nd].Add(q)
				smallest = min(smallest, int(nd))
			}
		}
	}
	return full, sx, sy, sz
}

func atoi32(s string) int32 {
	var n int32
	for _, ch := range s {
		n = n*10 + int32(ch-'0')
	}
	return n
}

// maxFreeTreeHeight は TreeFeature.getMaxFreeTreeHeight。
func (c *treeCtx) maxFreeTreeHeight(height int32, p Pos) int32 {
	for y := int32(0); y <= height+1; y++ {
		sz := c.cfg.size.sizeAtHeight(height, y)
		for dx := -sz; dx <= sz; dx++ {
			for dz := -sz; dz <= sz; dz++ {
				q := p.Add(dx, y, dz)
				if !c.isFree(q) || (!c.cfg.ignoreVines && isVine(c.reg, q)) {
					return y - 2
				}
			}
		}
	}
	return height
}

// isFree は TrunkPlacer.isFree。
func (c *treeCtx) isFree(p Pos) bool {
	return validTreePos(c.reg, p) || BlockTag("logs")[c.reg.State(p.X, p.Y, p.Z)]
}

func (c *treeCtx) doPlace(origin Pos) bool {
	cfg := c.cfg
	height := cfg.trunk.treeHeight(c.r)
	foliageHeight := cfg.foliage.foliageHeight(c.r, height)
	trunkLength := height - foliageHeight
	leafRadius := cfg.foliage.foliageRadius(c.r, trunkLength)
	rootPos := origin
	if cfg.root != nil {
		rootPos = cfg.root.trunkOrigin(origin, c.r)
	}
	minY := min(origin.Y, rootPos.Y)
	maxY := max(origin.Y, rootPos.Y) + height + 1
	if minY < MinY+1 || maxY > MaxY+1 {
		return false
	}
	free := c.maxFreeTreeHeight(height, rootPos)
	mc, has := cfg.size.minClipped()
	if free < height && (!has || free < mc) {
		return false
	}
	if cfg.root != nil && !cfg.root.placeRoots(c, origin, rootPos) {
		return false
	}
	atts := cfg.trunk.placeTrunk(c, free, rootPos)
	for _, a := range atts {
		cfg.foliage.createFoliage(c, free, a, foliageHeight, leafRadius)
	}
	return true
}

// ---- 共通の補助 ----

func (c *treeCtx) trunkState(p Pos) uint16 {
	s, _ := c.cfg.trunkProvider.state(c.reg, c.r, p)
	return s
}

// placeBelowTrunkBlock は TrunkPlacer.placeBelowTrunkBlock。
func (c *treeCtx) placeBelowTrunkBlock(p Pos) {
	if s, ok := c.cfg.below.state(c.reg, c.r, p); ok {
		c.trunkSet(p, s)
	}
}

// placeLog は TrunkPlacer.placeLog(変換つき)。
func (c *treeCtx) placeLogWith(p Pos, mod func(uint16) uint16) bool {
	if validTreePos(c.reg, p) {
		s := c.trunkState(p)
		if mod != nil {
			s = mod(s)
		}
		c.trunkSet(p, s)
		return true
	}
	return false
}

func (c *treeCtx) placeLog(p Pos) bool { return c.placeLogWith(p, nil) }

func (c *treeCtx) placeLogIfFree(p Pos) {
	if c.isFree(p) {
		c.placeLog(p)
	}
}

var _ = math.Pi

// rootPlacer は RootPlacer(マングローブの根)。
type rootPlacer interface {
	trunkOrigin(origin Pos, r Random) Pos
	placeRoots(c *treeCtx, origin, trunkOrigin Pos) bool
}

func parseRootPlacer(m map[string]any) rootPlacer {
	panic(ErrUnsupported{"root_placer " + typeOf(m)})
}
