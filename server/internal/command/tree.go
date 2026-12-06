package command

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
)

// 引数の型の番号(minecraft:command_argument_type の protocol_id。バニラ 26.3)。
const (
	ArgBool           = 0
	ArgFloat          = 1
	ArgDouble         = 2
	ArgInteger        = 3
	ArgLong           = 4
	ArgString         = 5
	ArgEntity         = 6
	ArgGameProfile    = 7
	ArgBlockPos       = 8
	ArgColumnPos      = 9
	ArgVec3           = 10
	ArgVec2           = 11
	ArgBlockState     = 12
	ArgBlockPredicate = 13
	ArgItemStack      = 14
	ArgItemPredicate  = 15
	ArgColor          = 16
	ArgHexColor       = 17
	ArgComponent      = 18
	ArgStyle          = 19
	ArgMessage        = 20
	ArgNbtCompound    = 21
	ArgNbtTag         = 22
	ArgNbtPath        = 23
	ArgObjective      = 24
	ArgCriteria       = 25
	ArgOperation      = 26
	ArgParticle       = 27
	ArgAngle          = 28
	ArgRotation       = 29
	ArgScoreboardSlot = 30
	ArgScoreHolder    = 31
	ArgSwizzle        = 32
	ArgTeam           = 33
	ArgItemSlot       = 34
	ArgItemSlots      = 35
	ArgResourceLoc    = 36
	ArgFunction       = 37
	ArgEntityAnchor   = 38
	ArgIntRange       = 39
	ArgFloatRange     = 40
	ArgDimension      = 41
	ArgGameMode       = 42
	ArgTime           = 43
	ArgResourceOrTag  = 44
	ArgResourceOrTagK = 45
	ArgResource       = 46
	ArgResourceKey    = 47
	ArgResourceSel    = 48
	ArgMirror         = 49
	ArgRotationT      = 50
	ArgHeightmap      = 51
	ArgLootTable      = 52
	ArgLootPredicate  = 53
	ArgLootModifier   = 54
	ArgCtxFloat       = 55
	ArgCtxInt         = 56
	ArgSlotSource     = 57
	ArgDialog         = 58
	ArgFeature        = 59
	ArgSwing          = 60
	ArgUUID           = 61
)

// Node は commands パケットの木の 1 つの節(Brigadier の CommandNode に当たる)。
type Node struct {
	Index      int
	Kind       int // 0 root, 1 literal, 2 argument
	Name       string
	Executable bool
	Children   []*Node
	Redirect   *Node
	Parser     int
	// 引数の型の性質。
	Flags    byte    // entity: 1 単体 2 プレイヤーのみ / score_holder: 1 複数 / 数値: 1 min 2 max
	Min, Max float64 // 数値の範囲
	StrKind  int     // string: 0 word 1 quotable 2 greedy
	Registry string  // resource 系の登録簿
	Path     string  // 先頭の語から節の名前を ' ' でつないだもの(引数は <名前>)。木の中で一意
	Key      string  // 実行関数を引くための名前(普通は Path。gamerule のルール名は <rule> にする)
	Level    int     // 必要な権限レベル(木をレベルごとに比べて求める)
	parent   *Node
}

// Tree は木(根)。
type Tree struct {
	Root  *Node
	Nodes []*Node
}

type rd struct {
	b   []byte
	err error
}

func (r *rd) u8() byte {
	if len(r.b) < 1 {
		r.err = fmt.Errorf("short")
		return 0
	}
	v := r.b[0]
	r.b = r.b[1:]
	return v
}

func (r *rd) varint() int {
	v, n := binary.Uvarint(r.b)
	if n <= 0 {
		r.err = fmt.Errorf("varint")
		return 0
	}
	r.b = r.b[n:]
	return int(v)
}

func (r *rd) str() string {
	n := r.varint()
	if r.err != nil || n > len(r.b) {
		r.err = fmt.Errorf("str")
		return ""
	}
	s := string(r.b[:n])
	r.b = r.b[n:]
	return s
}

func (r *rd) take(n int) []byte {
	if n > len(r.b) {
		r.err = fmt.Errorf("short")
		return make([]byte, n)
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}

// decodeTree は commands パケット(番号込み)を木にする。
func decodeTree(body []byte) (*Tree, error) {
	r := &rd{b: body}
	r.varint() // パケット番号
	n := r.varint()
	t := &Tree{Nodes: make([]*Node, n)}
	children := make([][]int, n)
	redirects := make([]int, n)
	for i := 0; i < n && r.err == nil; i++ {
		nd := &Node{Index: i}
		flags := r.u8()
		nd.Kind = int(flags & 3)
		nd.Executable = flags&4 != 0
		cn := r.varint()
		for j := 0; j < cn; j++ {
			children[i] = append(children[i], r.varint())
		}
		redirects[i] = -1
		if flags&8 != 0 {
			redirects[i] = r.varint()
		}
		if nd.Kind != 0 {
			nd.Name = r.str()
		}
		if nd.Kind == 2 {
			nd.Parser = r.varint()
			readProps(r, nd)
			if flags&0x10 != 0 {
				r.str()
			}
		}
		t.Nodes[i] = nd
	}
	root := r.varint()
	if r.err != nil {
		return nil, r.err
	}
	for i, nd := range t.Nodes {
		for _, c := range children[i] {
			nd.Children = append(nd.Children, t.Nodes[c])
			t.Nodes[c].parent = nd
		}
		if redirects[i] >= 0 {
			nd.Redirect = t.Nodes[redirects[i]]
		}
	}
	t.Root = t.Nodes[root]
	return t, nil
}

func readProps(r *rd, nd *Node) {
	switch nd.Parser {
	case ArgFloat, ArgDouble, ArgInteger, ArgLong:
		f := r.u8()
		nd.Flags = f
		nd.Min, nd.Max = math.Inf(-1), math.Inf(1)
		rdv := func() float64 {
			switch nd.Parser {
			case ArgFloat:
				return float64(math.Float32frombits(binary.BigEndian.Uint32(r.take(4))))
			case ArgDouble:
				return math.Float64frombits(binary.BigEndian.Uint64(r.take(8)))
			case ArgInteger:
				return float64(int32(binary.BigEndian.Uint32(r.take(4))))
			}
			return float64(int64(binary.BigEndian.Uint64(r.take(8))))
		}
		if f&1 != 0 {
			nd.Min = rdv()
		}
		if f&2 != 0 {
			nd.Max = rdv()
		}
	case ArgString:
		nd.StrKind = r.varint()
	case ArgEntity, ArgScoreHolder:
		nd.Flags = r.u8()
	case ArgTime:
		nd.Min = float64(int32(binary.BigEndian.Uint32(r.take(4))))
	case ArgResourceOrTag, ArgResourceOrTagK, ArgResource, ArgResourceKey, ArgResourceSel:
		nd.Registry = r.str()
	case ArgLootTable, ArgLootPredicate, ArgLootModifier, ArgDialog, ArgFeature, ArgCtxFloat, ArgCtxInt, ArgSlotSource:
		// 性質なし
	}
}

// Walk は木を深さ優先でたどる(redirect は追わない)。
func (t *Tree) walk(n *Node, prefix string, f func(*Node)) {
	for _, c := range n.Children {
		nm := c.Name
		if c.Kind == 2 {
			nm = "<" + c.Name + ">"
		}
		c.Path = strings.TrimSpace(prefix + " " + nm)
		f(c)
		t.walk(c, c.Path, f)
	}
}

var fullTree = buildFullTree()

func buildFullTree() *Tree {
	var levels [5]*Tree
	for lv := 0; lv <= 4; lv++ {
		t, err := decodeTree(registry.CommandsBody(lv))
		if err != nil {
			panic("commands の木が読めない: " + err.Error())
		}
		levels[lv] = t
	}
	// 各節の必要レベル: その節が現れる最小のレベルの木(Path で突き合わせる)。
	seen := map[string]int{}
	for lv := 4; lv >= 0; lv-- {
		t := levels[lv]
		t.walk(t.Root, "", func(n *Node) { seen[n.Path] = lv })
	}
	fullTree := levels[4]
	fullTree.walk(fullTree.Root, "", func(n *Node) { n.Level = seen[n.Path]; n.Key = n.Path })
	// gamerule は、ルール名のリテラルごとに同じ形が並ぶので <rule> にまとめる
	for _, c := range fullTree.Root.Children {
		if c.Name == "gamerule" {
			for _, r := range c.Children {
				r.Key = "gamerule <rule>"
				for _, v := range r.Children {
					v.Key = "gamerule <rule> <value>"
				}
			}
		}
	}
	// 自作の /ne(計算エンジンの切り替え)を足す
	args := &Node{Index: len(fullTree.Nodes) + 1, Kind: 2, Name: "args", Executable: true, Parser: ArgString, StrKind: 2, Level: 2,
		Path: "ne <args>", Key: "ne <args>"}
	ne := &Node{Index: len(fullTree.Nodes), Kind: 1, Name: "ne", Executable: true, Level: 2, Path: "ne", Key: "ne", Children: []*Node{args}}
	fullTree.Root.Children = append(fullTree.Root.Children, ne)
	return fullTree
}
