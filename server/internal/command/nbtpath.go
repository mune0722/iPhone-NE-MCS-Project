package command

import (
	"strconv"
)

// NBT パスの評価(NbtPathArgument$NbtPath と各 Node を javap で確認して移植)。
// 値は変更できる木(nbtNode)に変えてから操作し、終わったら Go の値(map[string]any など)に戻す。

const (
	nkScalar = iota
	nkCompound
	nkList
	nkByteArr
	nkIntArr
	nkLongArr
)

type nbtNode struct {
	kind int
	val  any // nkScalar: int8 int16 int32 int64 float32 float64 string
	m    map[string]*nbtNode
	l    []*nbtNode
	arr  []int64 // 配列(要素の幅は kind で決まる)
}

func toNode(v any) *nbtNode {
	switch x := v.(type) {
	case map[string]any:
		n := &nbtNode{kind: nkCompound, m: make(map[string]*nbtNode, len(x))}
		for k, e := range x {
			n.m[k] = toNode(e)
		}
		return n
	case []any:
		n := &nbtNode{kind: nkList, l: make([]*nbtNode, len(x))}
		for i, e := range x {
			n.l[i] = toNode(e)
		}
		return n
	case []byte:
		n := &nbtNode{kind: nkByteArr, arr: make([]int64, len(x))}
		for i, e := range x {
			n.arr[i] = int64(int8(e))
		}
		return n
	case []int32:
		n := &nbtNode{kind: nkIntArr, arr: make([]int64, len(x))}
		for i, e := range x {
			n.arr[i] = int64(e)
		}
		return n
	case []int64:
		return &nbtNode{kind: nkLongArr, arr: append([]int64(nil), x...)}
	}
	return &nbtNode{kind: nkScalar, val: v}
}

func (n *nbtNode) value() any {
	switch n.kind {
	case nkCompound:
		m := make(map[string]any, len(n.m))
		for k, e := range n.m {
			m[k] = e.value()
		}
		return m
	case nkList:
		l := make([]any, len(n.l))
		for i, e := range n.l {
			l[i] = e.value()
		}
		return l
	case nkByteArr:
		b := make([]byte, len(n.arr))
		for i, e := range n.arr {
			b[i] = byte(e)
		}
		return b
	case nkIntArr:
		b := make([]int32, len(n.arr))
		for i, e := range n.arr {
			b[i] = int32(e)
		}
		return b
	case nkLongArr:
		return append([]int64(nil), n.arr...)
	}
	return n.val
}

func (n *nbtNode) copy() *nbtNode { return toNode(n.value()) }

func (n *nbtNode) isCollection() bool { return n.kind >= nkList && n.kind != nkCompound }

func (n *nbtNode) size() int {
	if n.kind == nkList {
		return len(n.l)
	}
	return len(n.arr)
}

func (n *nbtNode) elem(i int) *nbtNode {
	switch n.kind {
	case nkList:
		return n.l[i]
	case nkByteArr:
		return &nbtNode{val: int8(n.arr[i])}
	case nkIntArr:
		return &nbtNode{val: int32(n.arr[i])}
	}
	return &nbtNode{val: n.arr[i]}
}

// numeric は NumericTag の値(longValue 相当)。
func (n *nbtNode) numeric() (int64, bool) {
	if n.kind != nkScalar {
		return 0, false
	}
	switch v := n.val.(type) {
	case int8:
		return int64(v), true
	case int16:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case float32:
		return javaD2L(float64(v)), true
	case float64:
		return javaD2L(v), true
	}
	return 0, false
}

func javaD2L(f float64) int64 {
	switch {
	case f != f:
		return 0
	case f >= 9.223372036854775807e18:
		return 9223372036854775807
	case f <= -9.223372036854775808e18:
		return -9223372036854775808
	}
	return int64(f)
}

func (n *nbtNode) narrow(x int64) int64 {
	switch n.kind {
	case nkByteArr:
		return int64(int8(x))
	case nkIntArr:
		return int64(int32(x))
	}
	return x
}

// addTag は CollectionTag.addTag(index, tag)。入らなければ false。index が範囲外なら panic(Java の IndexOutOfBoundsException)。
func (n *nbtNode) addTag(i int, t *nbtNode) bool {
	if n.kind == nkList {
		if i < 0 || i > len(n.l) {
			panic(errIndex)
		}
		n.l = append(n.l, nil)
		copy(n.l[i+1:], n.l[i:])
		n.l[i] = t
		return true
	}
	v, ok := t.numeric()
	if !ok {
		return false
	}
	if i < 0 || i > len(n.arr) {
		panic(errIndex)
	}
	n.arr = append(n.arr, 0)
	copy(n.arr[i+1:], n.arr[i:])
	n.arr[i] = n.narrow(v)
	return true
}

func (n *nbtNode) setTag(i int, t *nbtNode) bool {
	if n.kind == nkList {
		n.l[i] = t
		return true
	}
	v, ok := t.numeric()
	if !ok {
		return false
	}
	n.arr[i] = n.narrow(v)
	return true
}

func (n *nbtNode) removeAt(i int) {
	if n.kind == nkList {
		n.l = append(n.l[:i], n.l[i+1:]...)
		return
	}
	n.arr = append(n.arr[:i], n.arr[i+1:]...)
}

func (n *nbtNode) clear() {
	n.l = nil
	n.arr = nil
}

func (n *nbtNode) children() []*nbtNode {
	if n.kind == nkList {
		return n.l
	}
	out := make([]*nbtNode, len(n.arr))
	for i := range n.arr {
		out[i] = n.elem(i)
	}
	return out
}

func (n *nbtNode) equal(o *nbtNode) bool { return nbtEqual(n.value(), o.value()) }

var errIndex = &struct{ s string }{"index"}

// nbtMerge は CompoundTag.merge(両方がコンパウンドなら再帰、それ以外は other の値の写しで置き換える)。
func nbtMerge(dst, src *nbtNode) {
	for k, v := range src.m {
		if v.kind == nkCompound {
			if d, ok := dst.m[k]; ok && d.kind == nkCompound {
				nbtMerge(d, v)
				continue
			}
		}
		dst.m[k] = v.copy()
	}
}

// nbtTooDeep は NbtPath.isTooDeep(深さが 512 以上)。
func nbtTooDeep(n *nbtNode, depth int) bool {
	if depth >= 512 {
		return true
	}
	switch n.kind {
	case nkCompound:
		for _, c := range n.m {
			if nbtTooDeep(c, depth+1) {
				return true
			}
		}
	case nkList:
		for _, c := range n.l {
			if nbtTooDeep(c, depth+1) {
				return true
			}
		}
	}
	return false
}

// --- パスの各節 ---

func (p *NbtPath) preferredParent(i int) *nbtNode {
	// createPreferredParentTag: 添字・全要素・条件つき要素なら空のリスト、それ以外は空のコンパウンド
	switch p.Nodes[i].kind {
	case 3, 4:
		return &nbtNode{kind: nkList}
	case 5:
		return &nbtNode{kind: nkList}
	}
	return &nbtNode{kind: nkCompound, m: map[string]*nbtNode{}}
}

func nodeMatches(filter map[string]any, t *nbtNode) bool { return nbtSubset(filter, t.value()) }

func (p *NbtPath) getTag(nd pathNode, in *nbtNode, out *[]*nbtNode) {
	switch nd.kind {
	case 0: // MatchRootObject
		if in.kind == nkCompound && nodeMatches(nd.filter, in) {
			*out = append(*out, in)
		}
	case 1:
		if in.kind == nkCompound {
			if c, ok := in.m[nd.key]; ok {
				*out = append(*out, c)
			}
		}
	case 2: // MatchObject
		if in.kind == nkCompound {
			if c, ok := in.m[nd.key]; ok && nodeMatches(nd.filter, c) {
				*out = append(*out, c)
			}
		}
	case 3:
		if in.isCollection() {
			size := in.size()
			i := nd.index
			if i < 0 {
				i += size
			}
			if i >= 0 && i < size {
				*out = append(*out, in.elem(i))
			}
		}
	case 4:
		if in.isCollection() {
			*out = append(*out, in.children()...)
		}
	case 5: // MatchElement
		if in.kind == nkList {
			for _, c := range in.l {
				if nodeMatches(nd.filter, c) {
					*out = append(*out, c)
				}
			}
		}
	}
}

func (p *NbtPath) getOrCreateTag(nd pathNode, in *nbtNode, mk func() *nbtNode, out *[]*nbtNode) {
	switch nd.kind {
	case 0, 3:
		p.getTag(nd, in, out)
	case 1:
		if in.kind == nkCompound {
			c, ok := in.m[nd.key]
			if !ok {
				c = mk()
				in.m[nd.key] = c
			}
			*out = append(*out, c)
		}
	case 2:
		if in.kind == nkCompound {
			c, ok := in.m[nd.key]
			if !ok {
				c = toNode(nd.filter).copy()
				in.m[nd.key] = c
				*out = append(*out, c)
			} else if nodeMatches(nd.filter, c) {
				*out = append(*out, c)
			}
		}
	case 4:
		if in.isCollection() {
			if in.size() == 0 {
				t := mk()
				if in.addTag(0, t) {
					*out = append(*out, t)
				}
			} else {
				*out = append(*out, in.children()...)
			}
		}
	case 5:
		if in.kind == nkList {
			matched := false
			for _, c := range in.l {
				if nodeMatches(nd.filter, c) {
					*out = append(*out, c)
					matched = true
				}
			}
			if !matched {
				t := toNode(nd.filter).copy()
				in.l = append(in.l, t)
				*out = append(*out, t)
			}
		}
	}
}

// setTag は Node.setTag(parent, supplier)(変えた数)。
func (p *NbtPath) setTag(nd pathNode, in *nbtNode, mk func() *nbtNode) int {
	switch nd.kind {
	case 1:
		if in.kind == nkCompound {
			t := mk()
			old := in.m[nd.key]
			in.m[nd.key] = t
			if old == nil || !old.equal(t) {
				return 1
			}
		}
	case 2:
		if in.kind == nkCompound {
			if c, ok := in.m[nd.key]; ok && nodeMatches(nd.filter, c) {
				t := mk()
				if !t.equal(c) {
					in.m[nd.key] = t
					return 1
				}
			}
		}
	case 3:
		if in.isCollection() {
			size := in.size()
			i := nd.index
			if i < 0 {
				i += size
			}
			if i >= 0 && i < size {
				t := mk()
				if !in.elem(i).equal(t) && in.setTag(i, t) {
					return 1
				}
			}
		}
	case 4:
		if in.isCollection() {
			size := in.size()
			if size == 0 {
				in.addTag(0, mk())
				return 1
			}
			t := mk()
			same := 0
			for _, c := range in.children() {
				if c.equal(t) {
					same++
				}
			}
			changed := size - same
			if changed == 0 {
				return 0
			}
			in.clear()
			if !in.addTag(0, t) {
				return 0
			}
			for i := 1; i < size; i++ {
				in.addTag(i, mk())
			}
			return changed
		}
	case 5:
		changed := 0
		if in.kind == nkList {
			if len(in.l) == 0 {
				in.l = append(in.l, mk())
				changed++
			} else {
				for i := range in.l {
					if nodeMatches(nd.filter, in.l[i]) {
						t := mk()
						if !t.equal(in.l[i]) {
							in.l[i] = t
							changed++
						}
					}
				}
			}
		}
		return changed
	}
	return 0
}

func (p *NbtPath) removeTag(nd pathNode, in *nbtNode) int {
	switch nd.kind {
	case 1:
		if in.kind == nkCompound {
			if _, ok := in.m[nd.key]; ok {
				delete(in.m, nd.key)
				return 1
			}
		}
	case 2:
		if in.kind == nkCompound {
			if c, ok := in.m[nd.key]; ok && nodeMatches(nd.filter, c) {
				delete(in.m, nd.key)
				return 1
			}
		}
	case 3:
		if in.isCollection() {
			size := in.size()
			i := nd.index
			if i < 0 {
				i += size
			}
			if i >= 0 && i < size {
				in.removeAt(i)
				return 1
			}
		}
	case 4:
		if in.isCollection() && in.size() > 0 {
			n := in.size()
			in.clear()
			return n
		}
	case 5:
		removed := 0
		if in.kind == nkList {
			for i := len(in.l) - 1; i >= 0; i-- {
				if nodeMatches(nd.filter, in.l[i]) {
					in.removeAt(i)
					removed++
				}
			}
		}
		return removed
	}
	return 0
}

func (p *NbtPath) notFound(i int) *SyntaxError {
	end := p.Nodes[i].end
	if end <= 0 || end > len(p.Raw) {
		end = len(p.Raw)
	}
	return fail("arguments.nbtpath.nothing_found", p.Raw[:end])
}

// Get は NbtPath.get(見つからない節があれば nothing_found)。
func (p *NbtPath) Get(root *nbtNode) ([]*nbtNode, error) {
	cur := []*nbtNode{root}
	for i, nd := range p.Nodes {
		var next []*nbtNode
		for _, t := range cur {
			p.getTag(nd, t, &next)
		}
		if len(next) == 0 {
			return nil, p.notFound(i)
		}
		cur = next
	}
	return cur, nil
}

func (p *NbtPath) getOrCreateParents(root *nbtNode) ([]*nbtNode, error) {
	cur := []*nbtNode{root}
	for i := 0; i < len(p.Nodes)-1; i++ {
		var next []*nbtNode
		idx := i + 1
		mk := func() *nbtNode { return p.preferredParent(idx) }
		for _, t := range cur {
			p.getOrCreateTag(p.Nodes[i], t, mk, &next)
		}
		if len(next) == 0 {
			return nil, p.notFound(i)
		}
		cur = next
	}
	return cur, nil
}

// GetOrCreate は NbtPath.getOrCreate(root, supplier)。
func (p *NbtPath) GetOrCreate(root *nbtNode, mk func() *nbtNode) ([]*nbtNode, error) {
	parents, err := p.getOrCreateParents(root)
	if err != nil {
		return nil, err
	}
	var out []*nbtNode
	for _, t := range parents {
		p.getOrCreateTag(p.Nodes[len(p.Nodes)-1], t, mk, &out)
	}
	return out, nil
}

// Set は NbtPath.set(root, value)(変えた数)。
func (p *NbtPath) Set(root, v *nbtNode) (int, error) {
	if nbtTooDeep(v, len(p.Nodes)) {
		return 0, fail("arguments.nbtpath.too_deep")
	}
	tag := v.copy()
	parents, err := p.getOrCreateParents(root)
	if err != nil {
		return 0, err
	}
	if len(parents) == 0 {
		return 0, nil
	}
	last := p.Nodes[len(p.Nodes)-1]
	used := false
	mk := func() *nbtNode {
		if !used {
			used = true
			return tag
		}
		return tag.copy()
	}
	n := 0
	for _, t := range parents {
		n += p.setTag(last, t, mk)
	}
	return n, nil
}

// Insert は NbtPath.insert(index, root, tags)。
func (p *NbtPath) Insert(index int, root *nbtNode, tags []*nbtNode) (n int, err error) {
	copies := make([]*nbtNode, len(tags))
	for i, t := range tags {
		copies[i] = t.copy()
		if nbtTooDeep(copies[i], len(p.Nodes)) {
			return 0, fail("arguments.nbtpath.too_deep")
		}
	}
	targets, err := p.GetOrCreate(root, func() *nbtNode { return &nbtNode{kind: nkList} })
	if err != nil {
		return 0, err
	}
	for _, t := range targets {
		if !t.isCollection() {
			return 0, fail("commands.data.modify.expected_list", snbtString(t.value()))
		}
		idx := index
		if index < 0 {
			idx = t.size() + index + 1
		}
		changed := false
		for k, c := range copies {
			ok, bad := func() (ok, bad bool) {
				defer func() {
					if r := recover(); r == errIndex {
						bad = true
					} else if r != nil {
						panic(r)
					}
				}()
				item := c
				if k > 0 {
					item = c.copy()
				}
				return t.addTag(idx, item), false
			}()
			if bad {
				return 0, fail("commands.data.modify.invalid_index", strconv.Itoa(idx))
			}
			if ok {
				idx++
				changed = true
			}
		}
		if changed {
			n++
		}
	}
	return n, nil
}

// Remove は NbtPath.remove(最後の節の手前までは見つからなくてもよい)。
func (p *NbtPath) Remove(root *nbtNode) int {
	cur := []*nbtNode{root}
	for i := 0; i < len(p.Nodes)-1; i++ {
		var next []*nbtNode
		for _, t := range cur {
			p.getTag(p.Nodes[i], t, &next)
		}
		cur = next
	}
	n := 0
	for _, t := range cur {
		n += p.removeTag(p.Nodes[len(p.Nodes)-1], t)
	}
	return n
}
