package mob

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
)

// PathType は pathfinder.PathType(26.3 の名前)。
type PathType int

const (
	PathBlocked PathType = iota
	PathOpen
	PathWalkable
	PathWalkableDoor
	PathTrapdoor
	PathPowderSnow
	PathOnTopOfPowderSnow
	PathFence
	PathLava
	PathWater
	PathWaterBorder
	PathRail
	PathUnpassableRail
	PathFireInNeighbor
	PathFire
	PathDamagingInNeighbor
	PathDamaging
	PathDoorOpen
	PathDoorWoodClosed
	PathDoorIronClosed
	PathBreach
	PathLeaves
	PathStickyHoney
	PathCocoa
	PathDamageCautious
	PathOnTopOfTrapdoor
	PathBigMobsCloseToDanger
)

// Malus は PathType.getMalus(既定の通りにくさ)。
var pathMalus = [...]float32{-1, 0, 0, 0, 0, -1, 0, -1, -1, 8, 8, 0, -1, 8, 16, 8, -1, 0, -1, -1, 4, -1, 8, 0, 0, 0, 4}

// Evaluator は NodeEvaluator のうちモブの MoveControl から見える所。
type Evaluator interface {
	PathTypeAt(m *Mob, x, y, z int) PathType
}

// Navigation は GroundPathNavigation(PathNavigation の動き)。
type Navigation struct {
	m    *Mob
	Eval Evaluator
	ev   *walkEval
	pf   *pathFinder

	path                *Path
	speedModifier       float64
	tick                int
	lastStuckCheck      int
	lastStuckCheckPos   Vec3
	timeoutCachedNode   Pos
	timeoutTimer        int64
	lastTimeoutCheck    int64
	timeoutLimit        float64
	maxDistToWaypoint   float32
	hasDelayedRecompute bool
	timeLastRecompute   int64
	targetPos           *Pos
	reachRange          int
	maxVisitedMult      float32
	isStuck             bool
	requiredPathLength  float32

	avoidSun                     bool
	canPathToTargetsBelowSurface bool
}

func newNavigation(m *Mob) *Navigation {
	n := &Navigation{m: m, maxDistToWaypoint: 0.5, maxVisitedMult: 1, requiredPathLength: 16}
	n.ev = newWalkEval()
	n.Eval = n.ev
	// PathNavigation の構築: floor(follow_range の基準値 16 × 16)
	n.pf = newPathFinder(n.ev, int(math.Floor(16.0*16.0)))
	return n
}

// SetCanFloat は PathNavigation.setCanFloat。
func (n *Navigation) SetCanFloat(v bool) { n.ev.canFloat = v }

// CanFloat は PathNavigation.canFloat。
func (n *Navigation) CanFloat() bool { return n.ev.canFloat }

// SetSpeedModifier は PathNavigation.setSpeedModifier。
func (n *Navigation) SetSpeedModifier(v float64) { n.speedModifier = v }

// SetRequiredPathLength は PathNavigation.setRequiredPathLength。
func (n *Navigation) SetRequiredPathLength(v float32) {
	n.requiredPathLength = v
	n.updateMaxVisited()
}

func (n *Navigation) followRange() float64 { return 16 * (1 + n.m.FollowRangeBonus) }

func (n *Navigation) maxPathLength() float32 {
	f := float32(n.followRange())
	if n.requiredPathLength > f {
		return n.requiredPathLength
	}
	return f
}

func (n *Navigation) updateMaxVisited() {
	n.pf.maxVisited = int(math.Floor(float64(n.maxPathLength() * 16)))
}

// Path は PathNavigation.getPath。
func (n *Navigation) Path() *Path { return n.path }

// IsStuck は PathNavigation.isStuck。
func (n *Navigation) IsStuck() bool { return n.isStuck }

// IsDone は PathNavigation.isDone。
func (n *Navigation) IsDone() bool { return n.path == nil || n.path.IsDone() }

// IsInProgress は PathNavigation.isInProgress。
func (n *Navigation) IsInProgress() bool { return !n.IsDone() }

// Stop は PathNavigation.stop。
func (n *Navigation) Stop() { n.path = nil }

// TargetPos は PathNavigation.getTargetPos。
func (n *Navigation) TargetPos() *Pos { return n.targetPos }

func (n *Navigation) canUpdatePath() bool { return n.m.OnGround || n.m.IsInLiquid() }

// tempMobPos は GroundPathNavigation.getTempMobPos。
func (n *Navigation) tempMobPos() Vec3 {
	return Vec3{n.m.X, float64(n.surfaceY()), n.m.Z}
}

// surfaceY は GroundPathNavigation.getSurfaceY。
func (n *Navigation) surfaceY() int {
	m := n.m
	if !m.isInFloatableFluid() || !n.CanFloat() {
		return Floor(m.Y + 0.5)
	}
	_, by, _ := m.BlockPos()
	y := by
	s := st(m.W, Floor(m.X), y, Floor(m.Z))
	i := 0
	for isFloatableFluid(s) {
		y++
		s = st(m.W, Floor(m.X), y, Floor(m.Z))
		i++
		if i > 16 {
			return by
		}
	}
	return y
}

// CreatePathTo は GroundPathNavigation.createPath(BlockPos, reach)。
func (n *Navigation) CreatePathTo(x, y, z, reach int) *Path {
	if !loadedAt(n.m.W, x, y, z) {
		return nil
	}
	if !n.canPathToTargetsBelowSurface {
		x, y, z = n.findSurfacePosition(x, y, z)
	}
	return n.createPath([]Pos{{x, y, z}}, 8, false, reach, n.maxPathLength())
}

// CreatePathToEntity は GroundPathNavigation.createPath(Entity, reach)。
func (n *Navigation) CreatePathToEntity(x, y, z, reach int) *Path {
	return n.CreatePathTo(x, y, z, reach)
}

// CreatePathToPos は PathNavigation.createPath(double,double,double,int)(BlockPos.containing)。
func (n *Navigation) CreatePathToPos(x, y, z float64, reach int) *Path {
	return n.CreatePathTo(Floor(x), Floor(y), Floor(z), reach)
}

// findSurfacePosition は GroundPathNavigation.findSurfacePosition。
func (n *Navigation) findSurfacePosition(x, y, z int) (int, int, int) {
	w := n.m.W
	minY := chunk.MinY
	maxY := chunk.MinY + chunk.Height - 1
	if st(w, x, y, z).Air {
		p := y - 1
		for p >= minY && st(w, x, p, z).Air {
			p--
		}
		if p >= minY {
			return x, p + 1, z
		}
		p = y + 1
		for p <= maxY && st(w, x, p, z).Air {
			p++
		}
		y = p
	}
	if st(w, x, y, z).Solid {
		p := y + 1
		for p <= maxY && st(w, x, p, z).Solid {
			p++
		}
		return x, p, z
	}
	return x, y, z
}

// createPath は PathNavigation.createPath(targets, regionOffset, above, reach, maxPathLength)。
func (n *Navigation) createPath(targets []Pos, regionOffset int, above bool, reach int, maxLen float32) *Path {
	m := n.m
	if len(targets) == 0 {
		return nil
	}
	if m.Y < float64(chunk.MinY) {
		return nil
	}
	if !n.canUpdatePath() {
		return nil
	}
	if n.path != nil && !n.path.IsDone() && n.targetPos != nil {
		for _, t := range targets {
			if t == *n.targetPos {
				return n.path
			}
		}
	}
	bx, by, bz := m.BlockPos()
	if above {
		by++
	}
	r := int(maxLen + float32(regionOffset))
	reg := newPathRegion(m.W, bx-r, bz-r, bx+r, bz+r)
	path := n.pf.FindPath(reg, m, targets, maxLen, reach, n.maxVisitedMult)
	if path != nil {
		t := path.Target
		n.targetPos = &t
		n.reachRange = reach
		n.resetStuckTimeout()
	}
	return path
}

// MoveToPos は PathNavigation.moveTo(x, y, z, speed)。
func (n *Navigation) MoveToPos(x, y, z, speed float64) bool {
	return n.MoveToPath(n.CreatePathToPos(x, y, z, 1), speed)
}

// MoveToEntity は PathNavigation.moveTo(entity, speed)(目標の足元のブロックへ)。
func (n *Navigation) MoveToEntity(x, y, z float64, speed float64) bool {
	p := n.CreatePathTo(Floor(x), Floor(y), Floor(z), 1)
	return p != nil && n.MoveToPath(p, speed)
}

// MoveToPath は PathNavigation.moveTo(path, speed)。
func (n *Navigation) MoveToPath(p *Path, speed float64) bool {
	if p == nil {
		n.path = nil
		return false
	}
	if !p.SameAs(n.path) {
		n.path = p
	}
	if n.IsDone() {
		return false
	}
	n.trimPath()
	if n.path.NodeCount() <= 0 {
		return false
	}
	n.speedModifier = speed
	pos := n.tempMobPos()
	n.lastStuckCheck = n.tick
	n.lastStuckCheckPos = pos
	return true
}

// trimPath は PathNavigation.trimPath(大釜の上に節を持ち上げる。日よけは動物では使わない)。
func (n *Navigation) trimPath() {
	if n.path == nil {
		return
	}
	n.trimSun()
	for i := 0; i < n.path.NodeCount(); i++ {
		node := n.path.Node(i)
		var next *Node
		if i+1 < n.path.NodeCount() {
			next = n.path.Node(i + 1)
		}
		if inTag("block", "cauldrons", st(n.m.W, node.X, node.Y, node.Z).Block) {
			n.path.ReplaceNode(i, node.cloneAndMove(node.X, node.Y+1, node.Z))
			if next != nil && node.Y >= next.Y {
				n.path.ReplaceNode(i+1, next.cloneAndMove(next.X, node.Y+1, next.Z))
			}
		}
	}
}

// SetAvoidSun は GroundPathNavigation.setAvoidSun。
func (n *Navigation) SetAvoidSun(v bool) { n.avoidSun = v }

// trimSun は GroundPathNavigation.trimPath の日よけ(日の当たる節の手前で経路を切る)。
func (n *Navigation) trimSun() {
	if !n.avoidSun {
		return
	}
	e := n.m.env()
	if e == nil {
		return
	}
	if e.CanSeeSky(Floor(n.m.X), Floor(n.m.Y+0.5), Floor(n.m.Z)) {
		return
	}
	for i := 0; i < n.path.NodeCount(); i++ {
		node := n.path.Node(i)
		if e.CanSeeSky(node.X, node.Y, node.Z) {
			n.path.TruncateNodes(i)
			return
		}
	}
}

// RecomputePath は PathNavigation.recomputePath。
func (n *Navigation) RecomputePath() {
	now := n.m.W.GameTime()
	if now-n.timeLastRecompute > 20 {
		if n.targetPos != nil {
			n.path = nil
			n.path = n.CreatePathTo(n.targetPos.X, n.targetPos.Y, n.targetPos.Z, n.reachRange)
			n.timeLastRecompute = now
			n.hasDelayedRecompute = false
		}
	} else {
		n.hasDelayedRecompute = true
	}
}

// Tick は PathNavigation.tick。
func (n *Navigation) Tick() {
	n.tick++
	if n.hasDelayedRecompute {
		n.RecomputePath()
	}
	if n.IsDone() {
		return
	}
	if n.canUpdatePath() {
		n.followThePath()
	} else if n.path != nil && !n.path.IsDone() {
		pos := n.tempMobPos()
		nx := n.path.NextEntityPos(n.m)
		if pos.Y > nx.Y && !n.m.OnGround && Floor(pos.X) == Floor(nx.X) && Floor(pos.Z) == Floor(nx.Z) {
			n.path.Advance()
		}
	}
	if n.IsDone() {
		return
	}
	t := n.path.NextEntityPos(n.m)
	n.m.Move.SetWantedPosition(t.X, n.groundY(t), t.Z, n.speedModifier)
}

// groundY は PathNavigation.getGroundY。
func (n *Navigation) groundY(v Vec3) float64 {
	bx, by, bz := Floor(v.X), Floor(v.Y), Floor(v.Z)
	if st(n.m.W, bx, by-1, bz).Air {
		return v.Y
	}
	return floorLevelOf(n.m.W, bx, by, bz)
}

func (n *Navigation) followThePath() {
	m := n.m
	pos := n.tempMobPos()
	if w := m.Dims[0]; w > 0.75 {
		n.maxDistToWaypoint = w / 2
	} else {
		n.maxDistToWaypoint = 0.75 - w/2
	}
	nx := n.path.NextNode()
	dx := math.Abs(m.X - (float64(nx.X) + 0.5))
	dy := math.Abs(m.Y - float64(nx.Y))
	dz := math.Abs(m.Z - (float64(nx.Z) + 0.5))
	md := float64(n.maxDistToWaypoint)
	if dx < md && dz < md && dy < 1.0 || n.canCutCorner(nx.Type) && n.shouldTargetNextNodeInDirection(pos) {
		n.path.Advance()
	}
	n.doStuckDetection(pos)
}

// canCutCorner は PathNavigation.canCutCorner。
func (n *Navigation) canCutCorner(t PathType) bool {
	return t != PathFireInNeighbor && t != PathDamagingInNeighbor && t != PathWalkableDoor
}

func bottomCenter(x, y, z int) Vec3 { return Vec3{float64(x) + 0.5, float64(y), float64(z) + 0.5} }

func (n *Navigation) shouldTargetNextNodeInDirection(pos Vec3) bool {
	p := n.path
	if p.NextIndex()+1 >= p.NodeCount() {
		return false
	}
	nb := p.NextNode()
	nextBC := bottomCenter(nb.X, nb.Y, nb.Z)
	if !(nextBC.DistanceSqr(pos) < 2.0*2.0) {
		return false
	}
	// canMoveDirectly は地上では常に false
	nn := p.Node(p.NextIndex() + 1)
	nextNextBC := bottomCenter(nn.X, nn.Y, nn.Z)
	toNext := nextBC.Sub(pos)
	toNextNext := nextNextBC.Sub(pos)
	a, b := toNext.LengthSqr(), toNextNext.LengthSqr()
	if b < a || a < 0.5 {
		na, nb2 := toNext.Normalize(), toNextNext.Normalize()
		return nb2.X*na.X+nb2.Y*na.Y+nb2.Z*na.Z < 0
	}
	return false
}

func (n *Navigation) doStuckDetection(pos Vec3) {
	m := n.m
	if n.tick-n.lastStuckCheck > 100 {
		sp := m.Speed
		f := sp
		if !(sp >= 1) {
			f = sp * sp
		}
		th := float32(f*100) * 0.25
		if pos.DistanceSqr(n.lastStuckCheckPos) < float64(float32(th*th)) {
			n.isStuck = true
			n.Stop()
		} else {
			n.isStuck = false
		}
		n.lastStuckCheck = n.tick
		n.lastStuckCheckPos = pos
	}
	if n.path != nil && !n.path.IsDone() {
		nx := n.path.NextNode()
		next := Pos{nx.X, nx.Y, nx.Z}
		now := m.W.GameTime()
		if next == n.timeoutCachedNode {
			n.timeoutTimer += now - n.lastTimeoutCheck
		} else {
			n.timeoutCachedNode = next
			d := pos.Sub(bottomCenter(next.X, next.Y, next.Z)).Length()
			if m.Speed > 0 {
				n.timeoutLimit = d / float64(m.Speed) * 20.0
			} else {
				n.timeoutLimit = 0
			}
		}
		if n.timeoutLimit > 0 && float64(n.timeoutTimer) > n.timeoutLimit*3.0 {
			n.resetStuckTimeout()
			n.Stop()
		}
		n.lastTimeoutCheck = now
	}
}

func (n *Navigation) resetStuckTimeout() {
	n.timeoutCachedNode = Pos{}
	n.timeoutTimer = 0
	n.timeoutLimit = 0
	n.isStuck = false
}

// IsStableDestination は PathNavigation.isStableDestination(足元が不透明な固体)。
func (n *Navigation) IsStableDestination(x, y, z int) bool {
	s := st(n.m.W, x, y-1, z)
	return s.Occlude && s.OccFaces == "FFFFFF" // isSolidRender(遮る形が丸ごと 1 ブロック)
}

// pathTypeFromState は WalkNodeEvaluator.getPathTypeFromState(状態だけで決まる。バニラから表にしてある)。
func pathTypeFromState(v uint16) PathType {
	lo, hi := 0, len(pathTypeRuns)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if pathTypeRuns[mid].from <= v {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return pathTypeRuns[lo].t
}
