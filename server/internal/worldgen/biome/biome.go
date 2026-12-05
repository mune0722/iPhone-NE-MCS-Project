// Package biome はバニラ 26.3 のマルチノイズ・バイオーム選択(Climate.ParameterList と RTree)を
// 量子化済みの long で完全に再現する。
//
// overworld_params.txt.gz は tools/worldgen-oracle/BiomeOracle.java の params 出力
// (MultiNoiseBiomeSourceParameterList.Preset.OVERWORLD を順番どおりに書き出したもの)。
package biome

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/density"
)

const dims = 7
const childrenPerNode = 19

type param struct{ min, max int64 }

func (p param) distance(v int64) int64 {
	a := v - p.max
	b := p.min - v
	if a > 0 {
		return a
	}
	if b > 0 {
		return b
	}
	return 0
}

type rnode struct {
	space    [dims]param
	children []*rnode // nil なら葉
	value    string
}

func (n *rnode) distance(t *[dims]int64) int64 {
	var d int64
	for i := 0; i < dims; i++ {
		x := n.space[i].distance(t[i])
		d += x * x
	}
	return d
}

func (n *rnode) search(t *[dims]int64, closest *rnode) *rnode {
	if n.children == nil {
		return n
	}
	dist := int64(math.MaxInt64)
	if closest != nil {
		dist = closest.distance(t)
	}
	result := closest
	for _, c := range n.children {
		d1 := c.distance(t)
		if dist > d1 {
			leaf := c.search(t, result)
			d2 := d1
			if c != leaf {
				d2 = leaf.distance(t)
			}
			if dist > d2 {
				dist = d2
				result = leaf
			}
		}
	}
	return result
}

func subtree(children []*rnode) *rnode {
	n := &rnode{children: append([]*rnode(nil), children...)}
	for i := 0; i < dims; i++ {
		lo, hi := int64(math.MaxInt64), int64(math.MinInt64)
		for _, c := range children {
			lo = min(lo, c.space[i].min)
			hi = max(hi, c.space[i].max)
		}
		n.space[i] = param{lo, hi}
	}
	return n
}

func mid(p param) int64 { return (p.min + p.max) / 2 }

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func sortNodes(ns []*rnode, dim int, absolute bool) {
	key := func(n *rnode, d int) int64 {
		m := mid(n.space[d])
		if absolute {
			return abs64(m)
		}
		return m
	}
	sort.SliceStable(ns, func(i, j int) bool {
		for k := 0; k < dims; k++ {
			d := (dim + k) % dims
			a, b := key(ns[i], d), key(ns[j], d)
			if a != b {
				return a < b
			}
		}
		return false
	})
}

func bucketize(ns []*rnode) []*rnode {
	size := int(math.Pow(childrenPerNode, math.Floor(math.Log(float64(len(ns))-0.01)/math.Log(childrenPerNode))))
	var out []*rnode
	var cur []*rnode
	for _, n := range ns {
		cur = append(cur, n)
		if len(cur) >= size {
			out = append(out, subtree(cur))
			cur = nil
		}
	}
	if len(cur) > 0 {
		out = append(out, subtree(cur))
	}
	return out
}

func cost(sp [dims]param) int64 {
	var c int64
	for _, p := range sp {
		c += abs64(p.max - p.min)
	}
	return c
}

func build(ns []*rnode) *rnode {
	if len(ns) == 1 {
		return ns[0]
	}
	if len(ns) <= childrenPerNode {
		sort.SliceStable(ns, func(i, j int) bool {
			var a, b int64
			for d := 0; d < dims; d++ {
				a += abs64(mid(ns[i].space[d]))
				b += abs64(mid(ns[j].space[d]))
			}
			return a < b
		})
		return subtree(ns)
	}
	best := int64(math.MaxInt64)
	bestDim := -1
	var bestList []*rnode
	for d := 0; d < dims; d++ {
		sortNodes(ns, d, false)
		list := bucketize(ns)
		var c int64
		for _, st := range list {
			c += cost(st.space)
		}
		if best > c {
			best, bestDim, bestList = c, d, list
		}
	}
	sortNodes(bestList, bestDim, true)
	children := make([]*rnode, len(bestList))
	for i, st := range bestList {
		children[i] = build(append([]*rnode(nil), st.children...))
	}
	return subtree(children)
}

// List は Climate.ParameterList(RTree 付き)。
type List struct {
	root *rnode
	mu   sync.Mutex
	last *rnode // RTree.lastResult(バニラはスレッドごと)
}

//go:embed overworld_params.txt.gz
var overworldParams []byte

var (
	owOnce   sync.Once
	owLeaves []*rnode
)

func loadOverworld() {
	r, err := gzip.NewReader(bytes.NewReader(overworldParams))
	if err != nil {
		panic(err)
	}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 14 {
			continue
		}
		n := &rnode{value: "minecraft:" + f[0]}
		for i := 0; i < 6; i++ {
			a, _ := strconv.ParseInt(f[1+2*i], 10, 64)
			b, _ := strconv.ParseInt(f[2+2*i], 10, 64)
			n.space[i] = param{a, b}
		}
		off, _ := strconv.ParseInt(f[13], 10, 64)
		n.space[6] = param{off, off}
		owLeaves = append(owLeaves, n)
	}
}

// Overworld はオーバーワールドのプリセットから新しい List を作る。
func Overworld() *List {
	owOnce.Do(loadOverworld)
	return &List{root: build(append([]*rnode(nil), owLeaves...))}
}

// Names はこの表の葉に現れるバイオーム名(namespace つき、重複なし、辞書順)。
func (l *List) Names() []string {
	seen := map[string]bool{}
	var out []string
	var walk func(n *rnode)
	walk = func(n *rnode) {
		if len(n.children) == 0 {
			if !seen[n.value] {
				seen[n.value] = true
				out = append(out, n.value)
			}
			return
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(l.root)
	sort.Strings(out)
	return out
}

// Find は findValue(target)。target は量子化済み [温度, 湿度, 大陸性, 侵食, 深さ, 奇妙さ]。
func (l *List) Find(t [6]int64) string {
	var a [dims]int64
	copy(a[:], t[:])
	l.mu.Lock()
	leaf := l.root.search(&a, l.last)
	l.last = leaf
	l.mu.Unlock()
	return leaf.value
}

// ResetHint は RTree の「直前の葉」を空にする(新しいスレッドで引き始めたのと同じ)。
func (l *List) ResetHint() {
	l.mu.Lock()
	l.last = nil
	l.mu.Unlock()
}

// Quantize は Climate.quantizeCoord。
func Quantize(f float32) int64 { return int64(f * 10000) }

// Climate は Climate.Sampler(ノイズルーターの 6 関数)。
type Climate struct {
	Temperature, Humidity, Continentalness, Erosion, Depth, Weirdness density.Sampler
}

// Sample は Climate.Sampler.sample(クォート座標)。
func (c *Climate) Sample(qx, qy, qz int32) [6]int64 {
	x, y, z := qx<<2, qy<<2, qz<<2
	return [6]int64{
		Quantize(c.Temperature.Sample(x, y, z)),
		Quantize(c.Humidity.Sample(x, y, z)),
		Quantize(c.Continentalness.Sample(x, y, z)),
		Quantize(c.Erosion.Sample(x, y, z)),
		Quantize(c.Depth.Sample(x, y, z)),
		Quantize(c.Weirdness.Sample(x, y, z)),
	}
}

// OverworldPossible は BiomeSource.possibleBiomes の順(パラメータ表に最初に出てきた順、重複なし)。
func OverworldPossible() []string {
	owOnce.Do(loadOverworld)
	seen := map[string]bool{}
	var out []string
	for _, n := range owLeaves {
		if !seen[n.value] {
			seen[n.value] = true
			out = append(out, n.value)
		}
	}
	return out
}
