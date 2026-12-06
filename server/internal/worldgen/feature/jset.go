package feature

// Java の HashSet<BlockPos>(Sets.newHashSet())の挿入と走査の順序を再現する。
// 木の装飾(TreeDecorator.Context が HashSet の走査順で ObjectArrayList を作り、Y の昇順に安定ソートする)が
// 同じ Y の中の並び(=乱数の消費順)を HashSet の走査順に依存するため。
// 木の根の位置はたかだか数百個で、1 つの鎖が 8 個を超えて木構造になるほど偏らない前提で、
// 表が 64 未満のときの「鎖が 9 個になったら表を倍にする」(treeifyBin)までを再現する。

// posHash は Vec3i.hashCode()。
func posHash(p Pos) int32 { return (p.Y+p.Z*31)*31 + p.X }

type jnode struct {
	p Pos
	h int32 // spread した後のハッシュ
}

// JSet は走査順が Java の HashSet と同じ Pos の集合。
type JSet struct {
	tab  [][]jnode
	seen map[Pos]struct{}
	size int
	thr  int
	lo   int // これより前の鎖は空(PopFirst の走査の始点)
}

func NewJSet() *JSet { return &JSet{seen: map[Pos]struct{}{}} }

func (s *JSet) Len() int { return s.size }

func (s *JSet) Has(p Pos) bool { _, ok := s.seen[p]; return ok }

func (s *JSet) resize() {
	if s.tab == nil {
		s.tab = make([][]jnode, 16)
		s.thr = 12
		return
	}
	old := s.tab
	oc := len(old)
	nt := make([][]jnode, oc*2)
	for i, b := range old {
		for _, n := range b {
			if int(n.h)&oc == 0 {
				nt[i] = append(nt[i], n)
			} else {
				nt[i+oc] = append(nt[i+oc], n)
			}
		}
	}
	s.tab = nt
	s.thr *= 2
	s.lo = 0
}

// Add は HashSet.add(重複なら何もしない)。
func (s *JSet) Add(p Pos) {
	if _, ok := s.seen[p]; ok {
		return
	}
	s.seen[p] = struct{}{}
	if s.tab == nil {
		s.resize()
	}
	h := posHash(p)
	h ^= int32(uint32(h) >> 16)
	i := int(h) & (len(s.tab) - 1)
	if i < s.lo {
		s.lo = i
	}
	s.tab[i] = append(s.tab[i], jnode{p, h})
	if len(s.tab[i]) >= 9 && len(s.tab) < 64 {
		s.resize()
	}
	s.size++
	if s.size > s.thr {
		s.resize()
	}
}

// Slice は走査順の並び。
func (s *JSet) Slice() []Pos {
	out := make([]Pos, 0, s.size)
	for _, b := range s.tab {
		for _, n := range b {
			out = append(out, n.p)
		}
	}
	return out
}

// PopFirst は iterator().next() してから iterator.remove() するのと同じ(走査順の先頭を取り除く)。空なら ok=false。
func (s *JSet) PopFirst() (Pos, bool) {
	for s.lo < len(s.tab) {
		b := s.tab[s.lo]
		if len(b) > 0 {
			n := b[0]
			s.tab[s.lo] = b[1:]
			delete(s.seen, n.p)
			s.size--
			return n.p, true
		}
		s.lo++
	}
	return Pos{}, false
}
