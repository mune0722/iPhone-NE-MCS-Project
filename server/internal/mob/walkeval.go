package mob

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
)

// このファイルは NodeEvaluator と WalkNodeEvaluator(26.3 の javap で読んだ通り)。

// pathRegion は PathNavigationRegion。経路探索の間だけ世界を写し取る範囲で、
// 範囲の外と読み込まれていないチャンクは空気として扱う。
type pathRegion struct {
	w                World
	cx0, cx1         int
	cz0, cz1         int
	mobX, mobY, mobZ int
}

func newPathRegion(w World, minX, minZ, maxX, maxZ int) *pathRegion {
	return &pathRegion{w: w, cx0: minX >> 4, cx1: maxX >> 4, cz0: minZ >> 4, cz1: maxZ >> 4}
}

func (r *pathRegion) State(x, y, z int) (uint16, bool) {
	cx, cz := x>>4, z>>4
	if cx < r.cx0 || cx > r.cx1 || cz < r.cz0 || cz > r.cz1 {
		return 0, false
	}
	return r.w.State(x, y, z)
}

func (r *pathRegion) GameTime() int64 { return r.w.GameTime() }

// walkEval は WalkNodeEvaluator。
type walkEval struct {
	m                 *Mob
	w                 World
	nodes             map[int32]*Node
	typeCache         map[[3]int]PathType
	collCache         map[AABB]bool
	entW, entH, entD  int
	canFloat          bool
	canOpenDoors      bool
	canPassDoors      bool
	canWalkOverFences bool
	reusable          [4]*Node
	lastStart         [2]int
}

func newWalkEval() *walkEval {
	return &walkEval{canPassDoors: true, nodes: map[int32]*Node{}, typeCache: map[[3]int]PathType{}, collCache: map[AABB]bool{}}
}

// prepare は NodeEvaluator.prepare。
func (e *walkEval) prepare(r World, m *Mob) {
	e.w = r
	e.m = m
	e.nodes = map[int32]*Node{}
	e.entW = int(math.Floor(float64(m.Dims[0] + 1.0)))
	e.entH = int(math.Floor(float64(m.Dims[1] + 1.0)))
	e.entD = int(math.Floor(float64(m.Dims[0] + 1.0)))
}

// done は WalkNodeEvaluator.done。
func (e *walkEval) done() {
	e.typeCache = map[[3]int]PathType{}
	e.collCache = map[AABB]bool{}
	e.nodes = map[int32]*Node{}
}

// getNode は NodeEvaluator.getNode(hash で引く。ぶつかった節は同じものになる)。
func (e *walkEval) getNode(x, y, z int) *Node {
	h := createHash(x, y, z)
	if n, ok := e.nodes[h]; ok {
		return n
	}
	n := newNode(x, y, z)
	e.nodes[h] = n
	return n
}

func (e *walkEval) getTarget(x, y, z float64) *Target {
	return newTarget(e.getNode(Floor(x), Floor(y), Floor(z)))
}

func (e *walkEval) malus(t PathType) float32 { return e.m.PathfindingMalusOf(t) }

// stateAt は PathfindingContext.getBlockState。
func (e *walkEval) stateAt(x, y, z int) *blockstate.State { return st(e.w, x, y, z) }

func isAirState(s *blockstate.State) bool { return s.Air }

// isFloatableFluid は FluidState.is(ENTITY_FLOATABLE)(水)。
func isFloatableFluid(s *blockstate.State) bool { return fluidKind(s) == 1 }

// getStart は WalkNodeEvaluator.getStart。
func (e *walkEval) getStart() *Node {
	m := e.m
	_, by, _ := m.BlockPos()
	y := by
	bs := e.stateAt(Floor(m.X), y, Floor(m.Z))
	if m.standsOnFluid(fluidKind(bs)) {
		for m.standsOnFluid(fluidKind(bs)) {
			y++
			bs = e.stateAt(Floor(m.X), y, Floor(m.Z))
		}
		y--
	} else if e.canFloat && m.isInFloatableFluid() {
		for isFloatableFluid(bs) {
			y++
			bs = e.stateAt(Floor(m.X), y, Floor(m.Z))
		}
		y--
	} else if m.OnGround {
		y = Floor(m.Y + 0.5)
	} else {
		py := Floor(m.Y + 1)
		for py > chunk.MinY {
			y = py
			py--
			b2 := e.stateAt(Floor(m.X), py, Floor(m.Z))
			if !b2.Air && !isPathfindable(b2) {
				break
			}
		}
	}
	bx, _, bz := m.BlockPos()
	if !e.canStartAt(bx, y, bz) {
		bb := m.Box()
		if e.canStartAt(Floor(bb.MinX), y, Floor(bb.MinZ)) || e.canStartAt(Floor(bb.MinX), y, Floor(bb.MaxZ)) ||
			e.canStartAt(Floor(bb.MaxX), y, Floor(bb.MinZ)) || e.canStartAt(Floor(bb.MaxX), y, Floor(bb.MaxZ)) {
			return e.startNode(e.lastStart[0], y, e.lastStart[1])
		}
	}
	return e.startNode(bx, y, bz)
}

// isPathfindable は BlockState.isPathfindable(LAND)。
func isPathfindable(s *blockstate.State) bool {
	v := uint16(s.ID)
	lo, hi := 0, len(pathfindableRuns)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if pathfindableRuns[mid].from <= v {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return pathfindableRuns[lo].ok
}

func (e *walkEval) startNode(x, y, z int) *Node {
	n := e.getNode(x, y, z)
	n.Type = e.cachedType(n.X, n.Y, n.Z)
	n.CostMalus = e.malus(n.Type)
	return n
}

func (e *walkEval) canStartAt(x, y, z int) bool {
	t := e.cachedType(x, y, z)
	if t != PathOpen && e.malus(t) >= 0 {
		e.lastStart = [2]int{x, z}
		return true
	}
	return false
}

// getFloorLevel は WalkNodeEvaluator.getFloorLevel(BlockPos)(足元の高さ)。
func (e *walkEval) floorLevel(x, y, z int) float64 {
	if e.canFloat && isFloatableFluid(e.stateAt(x, y, z)) {
		return float64(y) + 0.5
	}
	return floorLevelOf(e.w, x, y, z)
}

// floorLevelOf は WalkNodeEvaluator.getFloorLevel(BlockGetter, BlockPos)(真下のブロックの当たり判定の上端)。
func floorLevelOf(w World, x, y, z int) float64 {
	s := st(w, x, y-1, z)
	return float64(y-1) + collisionTop(s)
}

func (e *walkEval) jumpHeight() float64 { return math.Max(1.125, float64(e.m.StepHeight())) }

// getNeighbors は WalkNodeEvaluator.getNeighbors。
func (e *walkEval) getNeighbors(out []*Node, cur *Node) int {
	count := 0
	jump := 0
	above := e.cachedType(cur.X, cur.Y+1, cur.Z)
	here := e.cachedType(cur.X, cur.Y, cur.Z)
	if e.malus(above) >= 0 && here != PathStickyHoney {
		up := float32(1)
		if s := e.m.StepHeight(); s > up {
			up = s
		}
		jump = int(math.Floor(float64(up)))
	}
	floor := e.floorLevel(cur.X, cur.Y, cur.Z)
	// Direction.Plane.HORIZONTAL の順(北・東・南・西)と、その 2D 番号(南 0 西 1 北 2 東 3)
	dirs := [4]struct{ dx, dz, d2 int }{{0, -1, 2}, {1, 0, 3}, {0, 1, 0}, {-1, 0, 1}}
	for _, d := range dirs {
		n := e.findAcceptedNode(cur.X+d.dx, cur.Y, cur.Z+d.dz, jump, floor, d.dx, d.dz, here)
		e.reusable[d.d2] = n
		if e.isNeighborValid(n, cur) {
			out[count] = n
			count++
		}
	}
	for _, d := range dirs {
		// getClockWise: 北→東→南→西→北
		var cw struct{ dx, dz, d2 int }
		switch d.d2 {
		case 2:
			cw = dirs[1]
		case 3:
			cw = dirs[2]
		case 0:
			cw = dirs[3]
		default:
			cw = dirs[0]
		}
		if e.isDiagonalValid3(cur, e.reusable[d.d2], e.reusable[cw.d2]) {
			n := e.findAcceptedNode(cur.X+d.dx+cw.dx, cur.Y, cur.Z+d.dz+cw.dz, jump, floor, d.dx, d.dz, here)
			if e.isDiagonalValid1(n) {
				out[count] = n
				count++
			}
		}
	}
	return count
}

func (e *walkEval) isNeighborValid(n, cur *Node) bool {
	return n != nil && !n.Closed && (n.CostMalus >= 0 || cur.CostMalus < 0)
}

// isDiagonalValid3 は isDiagonalValid(root, xNode, zNode)。
func (e *walkEval) isDiagonalValid3(root, xn, zn *Node) bool {
	if zn == nil || xn == nil || zn.Y > root.Y || xn.Y > root.Y {
		return false
	}
	if xn.Type == PathWalkableDoor || zn.Type == PathWalkableDoor {
		return false
	}
	if e.m.Dims[0] > 1 && (xn.CostMalus > 0 || zn.CostMalus > 0) {
		return false
	}
	fence := zn.Type == PathFence && xn.Type == PathFence && float64(e.m.Dims[0]) < 0.5
	return (zn.Y < root.Y || zn.CostMalus >= 0 || fence) && (xn.Y < root.Y || xn.CostMalus >= 0 || fence)
}

// isDiagonalValid1 は isDiagonalValid(node)。
func (e *walkEval) isDiagonalValid1(n *Node) bool {
	if n == nil || n.Closed {
		return false
	}
	if n.Type == PathWalkableDoor {
		return false
	}
	return n.CostMalus >= 0
}

func partialCollision(t PathType) bool {
	return t == PathFence || t == PathDoorWoodClosed || t == PathDoorIronClosed
}

// canReachWithoutCollision は WalkNodeEvaluator.canReachWithoutCollision。
func (e *walkEval) canReachWithoutCollision(n *Node) bool {
	m := e.m
	bb := m.Box()
	xs, ys, zs := bb.MaxX-bb.MinX, bb.MaxY-bb.MinY, bb.MaxZ-bb.MinZ
	v := Vec3{float64(n.X) - m.X + xs/2.0, float64(n.Y) - m.Y + ys/2.0, float64(n.Z) - m.Z + zs/2.0}
	size := (xs + ys + zs) / 3.0
	c := Ceil(v.Length() / size)
	v = v.Scale(float64(float32(1.0) / float32(c)))
	for j := 1; j <= c; j++ {
		bb = bb.Move(v.X, v.Y, v.Z)
		if e.hasCollisions(bb) {
			return false
		}
	}
	return true
}

// hasCollisions は WalkNodeEvaluator.hasCollisions(!level.noCollision(mob, aabb)。箱ごとに覚える)。
func (e *walkEval) hasCollisions(bb AABB) bool {
	if v, ok := e.collCache[bb]; ok {
		return v
	}
	v := !noCollision(e.w, bb)
	e.collCache[bb] = v
	return v
}

// noCollision は CollisionGetter.noCollision(エンティティの当たり判定は見ない)。
func noCollision(w World, bb AABB) bool {
	for _, b := range shapes(w, bb) {
		if bb.MinX < b.MaxX-eps && bb.MaxX > b.MinX+eps &&
			bb.MinY < b.MaxY-eps && bb.MaxY > b.MinY+eps &&
			bb.MinZ < b.MaxZ-eps && bb.MaxZ > b.MinZ+eps {
			return false
		}
	}
	return true
}

func (e *walkEval) getNodeAndUpdateCostToMax(x, y, z int, t PathType, malus float32) *Node {
	n := e.getNode(x, y, z)
	n.Type = t
	if malus > n.CostMalus {
		n.CostMalus = malus
	}
	return n
}

func (e *walkEval) blockedNode(x, y, z int) *Node {
	n := e.getNode(x, y, z)
	n.Type = PathBlocked
	n.CostMalus = -1
	return n
}

func (e *walkEval) closedNode(x, y, z int, t PathType) *Node {
	n := e.getNode(x, y, z)
	n.Closed = true
	n.Type = t
	n.CostMalus = pathMalus[t]
	return n
}

// findAcceptedNode は WalkNodeEvaluator.findAcceptedNode。dx,dz は進む向き。
func (e *walkEval) findAcceptedNode(x, y, z, jump int, curFloor float64, dx, dz int, curType PathType) *Node {
	var node *Node
	nodeFloor := e.floorLevel(x, y, z)
	if nodeFloor-curFloor > e.jumpHeight() {
		return nil
	}
	t := e.cachedType(x, y, z)
	malus := e.malus(t)
	if malus >= 0 {
		node = e.getNodeAndUpdateCostToMax(x, y, z, t, malus)
	}
	if partialCollision(curType) && node != nil && node.CostMalus >= 0 && !e.canReachWithoutCollision(node) {
		node = nil
	}
	if t == PathWalkable {
		return node
	}
	if (node == nil || node.CostMalus < 0) && jump > 0 && (t != PathFence || e.canWalkOverFences) &&
		t != PathUnpassableRail && t != PathTrapdoor && t != PathPowderSnow {
		node = e.tryJumpOn(x, y, z, jump, curFloor, dx, dz, curType)
	} else if t == PathWater && !e.canFloat {
		node = e.tryFindFirstNonWaterBelow(x, y, z, node)
	} else if t == PathOpen {
		node = e.tryFindFirstGroundNodeBelow(x, y, z)
	} else if partialCollision(t) && node == nil {
		node = e.closedNode(x, y, z, t)
	}
	return node
}

// tryJumpOn は WalkNodeEvaluator.tryJumpOn。
func (e *walkEval) tryJumpOn(x, y, z, jump int, curFloor float64, dx, dz int, curType PathType) *Node {
	node := e.findAcceptedNode(x, y+1, z, jump-1, curFloor, dx, dz, curType)
	if node == nil {
		return nil
	}
	if e.m.Dims[0] >= 1 {
		return node
	}
	if node.Type != PathOpen && node.Type != PathWalkable {
		return node
	}
	cx := float64(x-dx) + 0.5
	cz := float64(z-dz) + 0.5
	hw := float64(e.m.Dims[0]) / 2.0
	bb := AABB{
		cx - hw, e.floorLevel(Floor(cx), y+1, Floor(cz)) + 0.001, cz - hw,
		cx + hw, float64(e.m.Dims[1]) + e.floorLevel(node.X, node.Y, node.Z) - 0.002, cz + hw,
	}
	if e.hasCollisions(bb) {
		return nil
	}
	return node
}

// tryFindFirstNonWaterBelow は WalkNodeEvaluator.tryFindFirstNonWaterBelow。
func (e *walkEval) tryFindFirstNonWaterBelow(x, y, z int, node *Node) *Node {
	y--
	for y > chunk.MinY {
		t := e.cachedType(x, y, z)
		if t != PathWater {
			return node
		}
		node = e.getNodeAndUpdateCostToMax(x, y, z, t, e.malus(t))
		y--
	}
	return node
}

// tryFindFirstGroundNodeBelow は WalkNodeEvaluator.tryFindFirstGroundNodeBelow。
func (e *walkEval) tryFindFirstGroundNodeBelow(x, y, z int) *Node {
	for y2 := y - 1; y2 >= chunk.MinY; y2-- {
		if y-y2 > e.m.MaxFallDistance() {
			return e.blockedNode(x, y2, z)
		}
		t := e.cachedType(x, y2, z)
		malus := e.malus(t)
		if t != PathOpen {
			if malus >= 0 {
				return e.getNodeAndUpdateCostToMax(x, y2, z, t, malus)
			}
			return e.blockedNode(x, y2, z)
		}
	}
	return e.blockedNode(x, y, z)
}

// cachedType は getCachedPathType(位置ごとに覚える)。
func (e *walkEval) cachedType(x, y, z int) PathType {
	k := [3]int{x, y, z}
	if t, ok := e.typeCache[k]; ok {
		return t
	}
	t := e.pathTypeOfMob(e.w, x, y, z)
	e.typeCache[k] = t
	return t
}

// pathTypeOfMob は WalkNodeEvaluator.getPathTypeOfMob。
func (e *walkEval) pathTypeOfMob(w World, x, y, z int) PathType {
	m := e.m
	set := e.typesWithinMobBB(w, x, y, z)
	n := 0
	var only PathType
	for t := PathBlocked; t <= PathBigMobsCloseToDanger; t++ {
		if set[t] {
			n++
			only = t
		}
	}
	if n == 1 {
		return only
	}
	if set[PathFence] {
		return PathFence
	}
	if set[PathUnpassableRail] {
		return PathUnpassableRail
	}
	best := PathBlocked
	bestMalus := m.PathfindingMalusOf(best)
	for t := PathBlocked; t <= PathBigMobsCloseToDanger; t++ { // EnumSet の反復は序数順
		if !set[t] {
			continue
		}
		mm := m.PathfindingMalusOf(t)
		if mm < 0 {
			return t
		}
		if mm >= bestMalus {
			bestMalus = mm
			best = t
		}
	}
	pt := getPathType(w, x, y, z)
	if e.entW > 1 {
		closeToDanger := m.PathfindingMalusOf(pt) < bestMalus
		if closeToDanger && m.PathfindingMalusOf(PathBigMobsCloseToDanger) < bestMalus {
			return PathBigMobsCloseToDanger
		}
		return best
	}
	if pt == PathOpen && best != PathOpen && bestMalus == 0 {
		return PathOpen
	}
	return best
}

// typesWithinMobBB は getPathTypeWithinMobBB(体の大きさぶんの範囲の種類の集合)。
func (e *walkEval) typesWithinMobBB(w World, x, y, z int) map[PathType]bool {
	set := map[PathType]bool{}
	bx, by, bz := e.m.BlockPos()
	for dx := 0; dx < e.entW; dx++ {
		for dy := 0; dy < e.entH; dy++ {
			for dz := 0; dz < e.entD; dz++ {
				t := getPathType(w, x+dx, y+dy, z+dz)
				if t == PathDoorWoodClosed && e.canOpenDoors && e.canPassDoors {
					t = PathWalkableDoor
				}
				if t == PathDoorOpen && !e.canPassDoors {
					t = PathBlocked
				}
				if t == PathRail && getPathType(w, bx, by, bz) != PathRail && getPathType(w, bx, by-1, bz) != PathRail {
					t = PathUnpassableRail
				}
				set[t] = true
			}
		}
	}
	return set
}

// getPathType は WalkNodeEvaluator.getPathType / getPathTypeStatic(PathfindingContext, pos)。
func getPathType(w World, x, y, z int) PathType {
	t := stateType(w, x, y, z)
	if t != PathOpen || y < chunk.MinY+1 {
		return t
	}
	switch stateType(w, x, y-1, z) {
	case PathOpen, PathWater, PathLava, PathWalkable:
		return PathOpen
	case PathFire:
		return PathFire
	case PathDamaging:
		return PathDamaging
	case PathStickyHoney:
		return PathStickyHoney
	case PathPowderSnow:
		return PathOnTopOfPowderSnow
	case PathDamageCautious:
		return PathDamageCautious
	case PathTrapdoor:
		return PathOnTopOfTrapdoor
	}
	return checkNeighbourBlocks(w, x, y, z, PathWalkable)
}

// checkNeighbourBlocks は WalkNodeEvaluator.checkNeighbourBlocks。
func checkNeighbourBlocks(w World, x, y, z int, t PathType) PathType {
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dz == 0 {
					continue
				}
				switch stateType(w, x+dx, y+dy, z+dz) {
				case PathDamaging:
					return PathDamagingInNeighbor
				case PathFire, PathLava:
					return PathFireInNeighbor
				case PathWater:
					return PathWaterBorder
				case PathDamageCautious:
					return PathDamageCautious
				}
			}
		}
	}
	return t
}

// stateType は getPathTypeFromState(世界の座標のブロックから)。
func stateType(w World, x, y, z int) PathType {
	return pathTypeFromState(uint16(st(w, x, y, z).ID))
}

// PathTypeAt は MoveControl.isWalkable が使う NodeEvaluator.getPathType。
func (e *walkEval) PathTypeAt(m *Mob, x, y, z int) PathType { return getPathType(m.W, x, y, z) }

// PathfindingMalusOf は Mob.getPathfindingMalus(個別の設定がなければ PathType の既定値)。
func (m *Mob) PathfindingMalusOf(t PathType) float32 {
	if v, ok := m.PathfindingMalus[t]; ok {
		return v
	}
	return pathMalus[t]
}

// isInFloatableFluid は Entity.isInFloatableFluid(水に浸かっている)。
func (m *Mob) isInFloatableFluid() bool { return m.FluidHeightWater > 0 }

// MaxFallDistance は Mob.getMaxFallDistance(標的がなければ安全に落ちられる 3)。
func (m *Mob) MaxFallDistance() int {
	if m.Target == nil {
		return int(math.Floor(0 + 3))
	}
	i := int(m.Health - m.MaxHealthF()*0.33)
	i -= (3 - m.Difficulty) * 4
	if i < 0 {
		i = 0
	}
	return int(math.Floor(float64(float32(i) + 3)))
}
