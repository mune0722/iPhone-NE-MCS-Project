package mob

import (
	"math"
	"sort"
)

// このファイルは world.level.pathfinder の Node・Target・Path・BinaryHeap・PathFinder
// (26.3 の javap で読んだ通りの手順)。距離やコストは Java と同じく float32 で計算する。

// Node は pathfinder.Node。
type Node struct {
	X, Y, Z        int
	hash           int32
	heapIdx        int
	G, H, F        float32
	CameFrom       *Node
	Closed         bool
	WalkedDistance float32
	CostMalus      float32
	Type           PathType
}

// createHash は Node.createHash。y は下位 8 ビットだけ、x と z は下位 15 ビットだけなので、離れた座標とぶつかる(バニラも同じ)。
func createHash(x, y, z int) int32 {
	h := int32(y&0xFF) | int32((x&32767)<<8) | int32(uint32(z&32767)<<24)
	if x < 0 {
		h |= math.MinInt32
	}
	if z < 0 {
		h |= 32768
	}
	return h
}

func newNode(x, y, z int) *Node {
	return &Node{X: x, Y: y, Z: z, hash: createHash(x, y, z), heapIdx: -1, Type: PathBlocked}
}

func f32sqrt(v float32) float32 { return float32(math.Sqrt(float64(v))) }

// DistanceTo は Node.distanceTo(Node)。
func (n *Node) DistanceTo(o *Node) float32 {
	dx := float32(o.X - n.X)
	dy := float32(o.Y - n.Y)
	dz := float32(o.Z - n.Z)
	return f32sqrt(float32(dx*dx) + float32(dy*dy) + float32(dz*dz))
}

// DistanceToPos は Node.distanceTo(BlockPos)。
func (n *Node) DistanceToPos(x, y, z int) float32 {
	dx := float32(x - n.X)
	dy := float32(y - n.Y)
	dz := float32(z - n.Z)
	return f32sqrt(float32(dx*dx) + float32(dy*dy) + float32(dz*dz))
}

func absI(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// DistanceManhattan は Node.distanceManhattan(Node)。
func (n *Node) DistanceManhattan(o *Node) float32 {
	return float32(absI(o.X-n.X)) + float32(absI(o.Y-n.Y)) + float32(absI(o.Z-n.Z))
}

// DistanceManhattanPos は Node.distanceManhattan(BlockPos)。
func (n *Node) DistanceManhattanPos(x, y, z int) float32 {
	return float32(absI(x-n.X)) + float32(absI(y-n.Y)) + float32(absI(z-n.Z))
}

// InOpenSet は Node.inOpenSet。
func (n *Node) InOpenSet() bool { return n.heapIdx >= 0 }

// cloneAndMove は Node.cloneAndMove。
func (n *Node) cloneAndMove(x, y, z int) *Node {
	c := newNode(x, y, z)
	c.heapIdx = n.heapIdx
	c.G, c.H, c.F = n.G, n.H, n.F
	c.CameFrom = n.CameFrom
	c.Closed = n.Closed
	c.WalkedDistance = n.WalkedDistance
	c.CostMalus = n.CostMalus
	c.Type = n.Type
	return c
}

// Target は pathfinder.Target(目標の節。Node.equals は hash の一致)。
type Target struct {
	*Node
	bestHeuristic float32
	bestNode      *Node
	Reached       bool
}

func newTarget(n *Node) *Target { return &Target{Node: n, bestHeuristic: math.MaxFloat32} }

// updateBest は Target.updateBest。
func (t *Target) updateBest(d float32, n *Node) {
	if d < t.bestHeuristic {
		t.bestHeuristic = d
		t.bestNode = n
	}
}

// Pos は経路の目標のブロック座標。
type Pos struct{ X, Y, Z int }

// Path は pathfinder.Path。
type Path struct {
	nodes        []*Node
	Target       Pos
	DistToTarget float32
	Reached      bool
	next         int
}

func newPath(nodes []*Node, target Pos, reached bool) *Path {
	p := &Path{nodes: nodes, Target: target, Reached: reached}
	if len(nodes) == 0 {
		p.DistToTarget = math.MaxFloat32
	} else {
		p.DistToTarget = nodes[len(nodes)-1].DistanceManhattanPos(target.X, target.Y, target.Z)
	}
	return p
}

func (p *Path) Advance()                   { p.next++ }
func (p *Path) NotStarted() bool           { return p.next <= 0 }
func (p *Path) IsDone() bool               { return p.next >= len(p.nodes) }
func (p *Path) NodeCount() int             { return len(p.nodes) }
func (p *Path) NextIndex() int             { return p.next }
func (p *Path) Node(i int) *Node           { return p.nodes[i] }
func (p *Path) NextNode() *Node            { return p.nodes[p.next] }
func (p *Path) EndNode() *Node             { return p.nodes[len(p.nodes)-1] }
func (p *Path) ReplaceNode(i int, n *Node) { p.nodes[i] = n }
func (p *Path) TruncateNodes(n int) {
	if len(p.nodes) > n {
		p.nodes = p.nodes[:n]
	}
}

// EntityPosAtNode は Path.getEntityPosAtNode(節の中央に立つ位置。幅 1 を超える体は半分ずらす)。
func (p *Path) EntityPosAtNode(m *Mob, i int) Vec3 {
	n := p.nodes[i]
	d := float64(int(m.Dims[0]+1.0)) * 0.5
	return Vec3{float64(n.X) + d, float64(n.Y), float64(n.Z) + d}
}

// NextEntityPos は Path.getNextEntityPos。
func (p *Path) NextEntityPos(m *Mob) Vec3 { return p.EntityPosAtNode(m, p.next) }

// SameAs は Path.sameAs(節の座標が全部同じ)。
func (p *Path) SameAs(o *Path) bool {
	if o == nil || len(o.nodes) != len(p.nodes) {
		return false
	}
	for i, n := range p.nodes {
		b := o.nodes[i]
		if n.X != b.X || n.Y != b.Y || n.Z != b.Z {
			return false
		}
	}
	return true
}

// binaryHeap は pathfinder.BinaryHeap。
type binaryHeap struct {
	heap []*Node
	size int
}

func newBinaryHeap() *binaryHeap { return &binaryHeap{heap: make([]*Node, 128)} }

func (h *binaryHeap) clear() { h.size = 0 }

func (h *binaryHeap) insert(n *Node) *Node {
	if h.size == len(h.heap) {
		nh := make([]*Node, h.size<<1)
		copy(nh, h.heap)
		h.heap = nh
	}
	h.heap[h.size] = n
	n.heapIdx = h.size
	h.upHeap(h.size)
	h.size++
	return n
}

func (h *binaryHeap) pop() *Node {
	r := h.heap[0]
	h.size--
	h.heap[0] = h.heap[h.size]
	h.heap[h.size] = nil
	if h.size > 0 {
		h.downHeap(0)
	}
	r.heapIdx = -1
	return r
}

func (h *binaryHeap) changeCost(n *Node, f float32) {
	old := n.F
	n.F = f
	if f < old {
		h.upHeap(n.heapIdx)
	} else {
		h.downHeap(n.heapIdx)
	}
}

func (h *binaryHeap) upHeap(i int) {
	n := h.heap[i]
	f := n.F
	for i > 0 {
		parent := (i - 1) >> 1
		p := h.heap[parent]
		if f >= p.F {
			break
		}
		h.heap[i] = p
		p.heapIdx = i
		i = parent
	}
	h.heap[i] = n
	n.heapIdx = i
}

func (h *binaryHeap) downHeap(i int) {
	n := h.heap[i]
	f := n.F
	for {
		l := 1 + (i << 1)
		r := l + 1
		if l >= h.size {
			break
		}
		ln := h.heap[l]
		lf := ln.F
		var rn *Node
		var rf float32
		if r >= h.size {
			rf = float32(math.Inf(1))
		} else {
			rn = h.heap[r]
			rf = rn.F
		}
		if lf < rf {
			if lf >= f {
				break
			}
			h.heap[i] = ln
			ln.heapIdx = i
			i = l
		} else {
			if rf >= f {
				break
			}
			h.heap[i] = rn
			rn.heapIdx = i
			i = r
		}
	}
	h.heap[i] = n
	n.heapIdx = i
}

// pathFinder は PathFinder。
type pathFinder struct {
	ev         *walkEval
	maxVisited int
	open       *binaryHeap
	neighbors  [32]*Node
}

func newPathFinder(ev *walkEval, maxVisited int) *pathFinder {
	return &pathFinder{ev: ev, maxVisited: maxVisited, open: newBinaryHeap()}
}

// javaHashOrder は HashMap<Target, …> の反復順(バケット番号、同じバケット内は挿入順)に並べ替える。
// 表の大きさは 16 から始まり、要素数が 3/4 を超えるたびに倍になる。
func javaHashOrder(ts []*Target) []*Target {
	n := 16
	for len(ts) > n*3/4 {
		n *= 2
	}
	idx := make([]int, len(ts))
	for i, t := range ts {
		h := uint32(t.hash)
		h ^= h >> 16
		idx[i] = int(h) & (n - 1)
	}
	order := make([]int, len(ts))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return idx[order[a]] < idx[order[b]] })
	out := make([]*Target, len(ts))
	for i, o := range order {
		out[i] = ts[o]
	}
	return out
}

// FindPath は PathFinder.findPath(region, mob, targets, maxRange, reachRange, multiplier)。
func (pf *pathFinder) FindPath(reg *pathRegion, m *Mob, targets []Pos, maxRange float32, reachRange int, mult float32) *Path {
	pf.open.clear()
	pf.ev.prepare(reg, m)
	start := pf.ev.getStart()
	if start == nil {
		return nil
	}
	// Map<Target, BlockPos>(toMap は重複キーを許さない)
	var ts []*Target
	pos := map[*Target]Pos{}
	seen := map[int32]bool{}
	for _, p := range targets {
		t := pf.ev.getTarget(float64(p.X), float64(p.Y), float64(p.Z))
		if seen[t.hash] {
			continue
		}
		seen[t.hash] = true
		ts = append(ts, t)
		pos[t] = p
	}
	ts = javaHashOrder(ts)
	path := pf.findPath(start, ts, pos, maxRange, reachRange, mult)
	pf.ev.done()
	return path
}

func getBestH(n *Node, ts []*Target) float32 {
	best := float32(math.MaxFloat32)
	for _, t := range ts {
		d := n.DistanceTo(t.Node)
		t.updateBest(d, n)
		if d < best {
			best = d
		}
	}
	return best
}

func (pf *pathFinder) findPath(start *Node, ts []*Target, pos map[*Target]Pos, maxRange float32, reachRange int, mult float32) *Path {
	start.G = 0
	start.H = getBestH(start, ts)
	start.F = start.H
	pf.open.clear()
	pf.open.insert(start)
	var reached []*Target
	count := 0
	maxVisited := int(float32(pf.maxVisited) * mult)
	for pf.open.size > 0 {
		count++
		if count >= maxVisited {
			break
		}
		cur := pf.open.pop()
		cur.Closed = true
		for _, t := range ts {
			if cur.DistanceManhattan(t.Node) <= float32(reachRange) {
				t.Reached = true
				reached = append(reached, t)
			}
		}
		if len(reached) > 0 {
			break
		}
		if cur.DistanceTo(start) >= maxRange {
			continue
		}
		n := pf.ev.getNeighbors(pf.neighbors[:], cur)
		for i := 0; i < n; i++ {
			nb := pf.neighbors[i]
			dist := cur.DistanceTo(nb)
			nb.WalkedDistance = cur.WalkedDistance + dist
			tentative := cur.G + dist + nb.CostMalus
			if nb.WalkedDistance < maxRange && (!nb.InOpenSet() || tentative < nb.G) {
				nb.CameFrom = cur
				nb.G = tentative
				nb.H = getBestH(nb, ts) * 1.5
				if nb.InOpenSet() {
					pf.open.changeCost(nb, nb.G+nb.H)
				} else {
					nb.F = nb.G + nb.H
					pf.open.insert(nb)
				}
			}
		}
	}
	var best *Path
	if len(reached) > 0 {
		for _, t := range reached {
			p := reconstruct(t.bestNode, pos[t], true)
			if best == nil || len(p.nodes) < len(best.nodes) {
				best = p
			}
		}
		return best
	}
	for _, t := range ts {
		p := reconstruct(t.bestNode, pos[t], false)
		if best == nil || p.DistToTarget < best.DistToTarget ||
			p.DistToTarget == best.DistToTarget && len(p.nodes) < len(best.nodes) {
			best = p
		}
	}
	return best
}

// reconstruct は PathFinder.reconstructPath。
func reconstruct(closest *Node, target Pos, reached bool) *Path {
	var rev []*Node
	for n := closest; n != nil; n = n.CameFrom {
		rev = append(rev, n)
	}
	nodes := make([]*Node, len(rev))
	for i, n := range rev {
		nodes[len(rev)-1-i] = n
	}
	return newPath(nodes, target, reached)
}
