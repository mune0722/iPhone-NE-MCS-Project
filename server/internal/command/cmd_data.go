package command

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"unicode/utf16"
)

// /data(DataCommands・DataAccessor を javap で確認して移植)。
// 対象は entity(プレイヤーなど EntityNBT を実装する実体)・block(ブロックエンティティ)・storage(コマンドストレージ)。
// modify ... compute は cmd_compute.go(一部の提供元のみ)。

// EntityNBT は NBT を持つ実体(Entity.saveWithoutId 相当)。
type EntityNBT interface {
	EntityNBT() map[string]any
}

// EntityNBTSetter は NBT を書き換えられる実体(プレイヤー以外)。
type EntityNBTSetter interface {
	SetEntityNBT(m map[string]any) error
}

// StorageAccess はコマンドストレージ(id は "minecraft:foo"、無ければ空のコンパウンド)。
type StorageAccess interface {
	Storage(id string) map[string]any
	SetStorage(id string, m map[string]any)
}

// BlockEntityAccess はブロックエンティティの NBT。ok=false ならブロックエンティティではない。
type BlockEntityAccess interface {
	BlockEntityNBT(x, y, z int) (map[string]any, bool)
	SetBlockEntityNBT(x, y, z int, m map[string]any)
}

type dataAcc struct {
	get      func() map[string]any
	set      func(map[string]any) error
	modified func() Msg
	query    func(tag any) Msg
	getMsg   func(path string, scale float64, v int) Msg
}

var (
	fallbackStorageMu sync.Mutex
	fallbackStorage   = map[string]map[string]any{}
)

func scaleText(f float64) string { return fmt.Sprintf("%.2f", f) }

// dataAccess は ArgProvider.access(kind: block / entity / storage、arg: 引数の名前)。
func dataAccess(c *Ctx, kind, arg string) (*dataAcc, error) {
	switch kind {
	case "entity":
		e, err := c.Entity(arg)
		if err != nil {
			return nil, err
		}
		n, ok := e.(EntityNBT)
		if !ok {
			return nil, fail("commands.data.entity.invalid")
		}
		return &dataAcc{
			get: func() map[string]any { return deepCopyMap(n.EntityNBT()) },
			set: func(m map[string]any) error {
				if e.AsPlayer() != nil {
					return fail("commands.data.entity.invalid")
				}
				s, ok := e.(EntityNBTSetter)
				if !ok {
					return fail("commands.data.entity.invalid")
				}
				return s.SetEntityNBT(m)
			},
			modified: func() Msg { return translate("commands.data.entity.modified", e.DisplayName()) },
			query:    func(t any) Msg { return translate("commands.data.entity.query", e.DisplayName(), prettyNBT(t)) },
			getMsg: func(path string, scale float64, v int) Msg {
				return translate("commands.data.entity.get", path, e.DisplayName(), scaleText(scale), v)
			},
		}, nil
	case "storage":
		id := c.Str(arg)
		if !strings.Contains(id, ":") {
			id = "minecraft:" + id
		}
		w := c.Src.Env.World()
		sa, ok := w.(StorageAccess)
		return &dataAcc{
			get: func() map[string]any {
				if ok {
					return deepCopyMap(sa.Storage(id))
				}
				fallbackStorageMu.Lock()
				defer fallbackStorageMu.Unlock()
				return deepCopyMap(fallbackStorage[id])
			},
			set: func(m map[string]any) error {
				if ok {
					sa.SetStorage(id, m)
					return nil
				}
				fallbackStorageMu.Lock()
				fallbackStorage[id] = m
				fallbackStorageMu.Unlock()
				return nil
			},
			modified: func() Msg { return translate("commands.data.storage.modified", text(id)) },
			query:    func(t any) Msg { return translate("commands.data.storage.query", text(id), prettyNBT(t)) },
			getMsg: func(path string, scale float64, v int) Msg {
				return translate("commands.data.storage.get", path, text(id), scaleText(scale), v)
			},
		}, nil
	}
	// block
	p := c.BlockPos(arg)
	w := c.Src.Env.World()
	if !w.Loaded(p[0], p[2]) {
		return nil, fail("argument.pos.unloaded")
	}
	if !w.InWorld(p[0], p[1], p[2]) {
		return nil, fail("argument.pos.outofworld")
	}
	ba, ok := w.(BlockEntityAccess)
	if !ok {
		return nil, fail("commands.data.block.invalid")
	}
	if _, ok := ba.BlockEntityNBT(p[0], p[1], p[2]); !ok {
		return nil, fail("commands.data.block.invalid")
	}
	x, y, z := p[0], p[1], p[2]
	return &dataAcc{
		get: func() map[string]any {
			m, _ := ba.BlockEntityNBT(x, y, z)
			return deepCopyMap(m)
		},
		set: func(m map[string]any) error {
			ba.SetBlockEntityNBT(x, y, z, m)
			return nil
		},
		modified: func() Msg { return translate("commands.data.block.modified", x, y, z) },
		query:    func(t any) Msg { return translate("commands.data.block.query", x, y, z, prettyNBT(t)) },
		getMsg: func(path string, scale float64, v int) Msg {
			return translate("commands.data.block.get", path, x, y, z, scaleText(scale), v)
		},
	}, nil
}

func deepCopyMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return toNode(m).copy().value().(map[string]any)
}

func nbtPathArg(c *Ctx, name string) *NbtPath { return c.Arg(name).(*NbtPath) }

// singleTag は DataCommands.getSingleTag。
func singleTag(p *NbtPath, a *dataAcc) (*nbtNode, error) {
	tags, err := p.Get(toNode(a.get()))
	if err != nil {
		return nil, err
	}
	if len(tags) > 1 {
		return nil, fail("commands.data.get.multiple")
	}
	return tags[0], nil
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

func nbtDouble(n *nbtNode) (float64, bool) {
	if n.kind != nkScalar {
		return 0, false
	}
	switch v := n.val.(type) {
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case float32:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

func mthFloor(d float64) int {
	f := math.Floor(d)
	if f != f {
		return 0
	}
	if f >= 2147483647 {
		return 2147483647
	}
	if f <= -2147483648 {
		return -2147483648
	}
	return int(f)
}

func init() {
	kinds := []string{"block", "entity", "storage"}
	for _, k := range kinds {
		k := k
		// get
		register("data get "+k+" <target>", func(c *Ctx) (int, error) {
			a, err := dataAccess(c, k, "target")
			if err != nil {
				return 0, err
			}
			c.Src.SendSuccess(a.query(a.get()), false)
			return 1, nil
		})
		get := func(c *Ctx) (int, error) {
			a, err := dataAccess(c, k, "target")
			if err != nil {
				return 0, err
			}
			p := nbtPathArg(c, "path")
			t, err := singleTag(p, a)
			if err != nil {
				return 0, err
			}
			if _, ok := c.args["scale"]; ok {
				d, ok := nbtDouble(t)
				if !ok {
					return 0, fail("commands.data.get.invalid", p.Raw)
				}
				scale := c.Double("scale")
				v := mthFloor(d * scale)
				c.Src.SendSuccess(a.getMsg(p.Raw, scale, v), false)
				return v, nil
			}
			var v int
			switch {
			case t.kind == nkScalar && func() bool { _, ok := nbtDouble(t); return ok }():
				d, _ := nbtDouble(t)
				v = mthFloor(d)
			case t.isCollection():
				v = t.size()
			case t.kind == nkCompound:
				v = len(t.m)
			case t.kind == nkScalar:
				if s, ok := t.val.(string); ok {
					v = utf16Len(s)
				}
			}
			c.Src.SendSuccess(a.query(t.value()), false)
			return v, nil
		}
		register("data get "+k+" <target> <path>", get)
		register("data get "+k+" <target> <path> <scale>", get)

		// merge
		register("data merge "+k+" <target> <nbt>", func(c *Ctx) (int, error) {
			a, err := dataAccess(c, k, "target")
			if err != nil {
				return 0, err
			}
			nbt := c.Arg("nbt").(map[string]any)
			src := toNode(nbt)
			if nbtTooDeep(src, 0) {
				return 0, fail("arguments.nbtpath.too_deep")
			}
			cur := a.get()
			merged := toNode(cur).copy()
			nbtMerge(merged, src)
			if nbtEqual(cur, merged.value()) {
				return 0, fail("commands.data.merge.failed")
			}
			if err := a.set(merged.value().(map[string]any)); err != nil {
				return 0, err
			}
			c.Src.SendSuccess(a.modified(), true)
			return 1, nil
		})

		// remove
		register("data remove "+k+" <target> <path>", func(c *Ctx) (int, error) {
			a, err := dataAccess(c, k, "target")
			if err != nil {
				return 0, err
			}
			root := toNode(a.get())
			n := nbtPathArg(c, "path").Remove(root)
			if n == 0 {
				return 0, fail("commands.data.merge.failed")
			}
			if err := a.set(root.value().(map[string]any)); err != nil {
				return 0, err
			}
			c.Src.SendSuccess(a.modified(), true)
			return n, nil
		})

		// modify
		type manip func(c *Ctx, root *nbtNode, p *NbtPath, src []*nbtNode) (int, error)
		ops := []struct {
			path string
			f    manip
		}{
			{"set", func(c *Ctx, root *nbtNode, p *NbtPath, src []*nbtNode) (int, error) {
				return p.Set(root, src[len(src)-1])
			}},
			{"merge", func(c *Ctx, root *nbtNode, p *NbtPath, src []*nbtNode) (int, error) {
				merged := &nbtNode{kind: nkCompound, m: map[string]*nbtNode{}}
				for _, t := range src {
					if nbtTooDeep(t, 0) {
						return 0, fail("arguments.nbtpath.too_deep")
					}
					if t.kind != nkCompound {
						return 0, fail("commands.data.modify.expected_object", snbtString(t.value()))
					}
					nbtMerge(merged, t)
				}
				targets, err := p.GetOrCreate(root, func() *nbtNode { return &nbtNode{kind: nkCompound, m: map[string]*nbtNode{}} })
				if err != nil {
					return 0, err
				}
				n := 0
				for _, t := range targets {
					if t.kind != nkCompound {
						return 0, fail("commands.data.modify.expected_object", snbtString(t.value()))
					}
					before := t.copy()
					nbtMerge(t, merged)
					if !before.equal(t) {
						n++
					}
				}
				return n, nil
			}},
			{"insert <index>", func(c *Ctx, root *nbtNode, p *NbtPath, src []*nbtNode) (int, error) {
				return p.Insert(c.Int("index"), root, src)
			}},
			{"prepend", func(c *Ctx, root *nbtNode, p *NbtPath, src []*nbtNode) (int, error) { return p.Insert(0, root, src) }},
			{"append", func(c *Ctx, root *nbtNode, p *NbtPath, src []*nbtNode) (int, error) { return p.Insert(-1, root, src) }},
		}
		for _, op := range ops {
			op := op
			base := "data modify " + k + " <target> <targetPath> " + op.path + " "
			run := func(c *Ctx, src []*nbtNode) (int, error) {
				a, err := dataAccess(c, k, "target")
				if err != nil {
					return 0, err
				}
				p := nbtPathArg(c, "targetPath")
				root := toNode(a.get())
				n, err := op.f(c, root, p, src)
				if err != nil {
					return 0, err
				}
				if n == 0 {
					return 0, fail("commands.data.merge.failed")
				}
				if err := a.set(root.value().(map[string]any)); err != nil {
					return 0, err
				}
				c.Src.SendSuccess(a.modified(), true)
				return n, nil
			}
			for _, csrc := range []string{"default", "block <computePos>", "entity <computeTarget>"} {
				for _, ty := range []string{"float", "integer"} {
					ty := ty
					register(base+"compute "+csrc+" "+ty+" <provider>", func(c *Ctx) (int, error) {
						t, err := computeTag(c, ty)
						if err != nil {
							return 0, err
						}
						return run(c, []*nbtNode{t})
					})
				}
			}
			register(base+"value <value>", func(c *Ctx) (int, error) {
				return run(c, []*nbtNode{toNode(c.Arg("value"))})
			})
			for _, sk := range kinds {
				sk := sk
				// from
				from := func(c *Ctx) (int, error) {
					src, err := sourceTags(c, sk)
					if err != nil {
						return 0, err
					}
					return run(c, src)
				}
				register(base+"from "+sk+" <source>", from)
				register(base+"from "+sk+" <source> <sourcePath>", from)
				// string
				str := func(c *Ctx) (int, error) {
					src, err := sourceTags(c, sk)
					if err != nil {
						return 0, err
					}
					out := make([]*nbtNode, 0, len(src))
					for _, t := range src {
						s, err := tagAsText(t)
						if err != nil {
							return 0, err
						}
						if _, ok := c.args["start"]; ok {
							if _, ok := c.args["end"]; ok {
								s, err = substring2(s, c.Int("start"), c.Int("end"))
							} else {
								s, err = substring1(s, c.Int("start"))
							}
							if err != nil {
								return 0, err
							}
						}
						out = append(out, &nbtNode{val: s})
					}
					return run(c, out)
				}
				register(base+"string "+sk+" <source>", str)
				register(base+"string "+sk+" <source> <sourcePath>", str)
				register(base+"string "+sk+" <source> <sourcePath> <start>", str)
				register(base+"string "+sk+" <source> <sourcePath> <start> <end>", str)
			}
		}
	}
}

// sourceTags は from / string の元(sourcePath があれば path.get、なければデータ全体)。
func sourceTags(c *Ctx, kind string) ([]*nbtNode, error) {
	a, err := dataAccess(c, kind, "source")
	if err != nil {
		return nil, err
	}
	root := toNode(a.get())
	if _, ok := c.args["sourcePath"]; !ok {
		return []*nbtNode{root}, nil
	}
	return nbtPathArg(c, "sourcePath").Get(root)
}

// tagAsText は DataCommands.getAsText(文字列はそのまま、数は SNBT、それ以外は expected_value)。
func tagAsText(t *nbtNode) (string, error) {
	if t.kind == nkScalar {
		if s, ok := t.val.(string); ok {
			return s, nil
		}
		return snbtString(t.val), nil
	}
	return "", fail("commands.data.modify.expected_value", snbtString(t.value()))
}

func javaOffset(off, length int) int {
	if off >= 0 {
		return off
	}
	return length + off
}

func validatedSubstring(s string, start, end int) (string, error) {
	u := utf16.Encode([]rune(s))
	if start < 0 || end > len(u) || start > end {
		return "", fail("commands.data.modify.invalid_substring", start, end)
	}
	return string(utf16.Decode(u[start:end])), nil
}

func substring2(s string, start, end int) (string, error) {
	n := utf16Len(s)
	return validatedSubstring(s, javaOffset(start, n), javaOffset(end, n))
}

func substring1(s string, start int) (string, error) {
	n := utf16Len(s)
	return validatedSubstring(s, javaOffset(start, n), n)
}
