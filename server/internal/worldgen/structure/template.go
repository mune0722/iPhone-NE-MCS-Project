package structure

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
)

//go:embed templates.zip
var templatesZip []byte

// TemplateBlock はテンプレートの 1 ブロック。
type TemplateBlock struct {
	Pos   [3]int32
	State int32          // blockstate の状態番号
	NBT   map[string]any // ブロックエンティティ(なければ nil)
}

// TemplateEntity はテンプレートのエンティティ。
type TemplateEntity struct {
	Pos      [3]float64
	BlockPos [3]int32
	NBT      map[string]any
}

// Template は StructureTemplate(jar の data/minecraft/structure/*.nbt)。
// Palettes は複数あるとき(難破船など)パレットごとのブロック列。
type Template struct {
	Name     string
	Size     [3]int32
	Palettes [][]TemplateBlock
	Entities []TemplateEntity
}

var (
	tplOnce sync.Once
	tplZip  map[string]*zip.File
	tplMu   sync.Mutex
	tplMap  = map[string]*Template{}
)

// LoadTemplate は "village/plains/town_centers/plains_fountain_01"(minecraft: 付きでもよい)のテンプレートを読む。なければ nil。
func LoadTemplate(name string) (*Template, error) {
	if len(name) > 10 && name[:10] == "minecraft:" {
		name = name[10:]
	}
	tplOnce.Do(func() {
		zr, err := zip.NewReader(bytes.NewReader(templatesZip), int64(len(templatesZip)))
		if err != nil {
			panic(err)
		}
		tplZip = map[string]*zip.File{}
		for _, f := range zr.File {
			tplZip[f.Name] = f
		}
	})
	tplMu.Lock()
	defer tplMu.Unlock()
	if t, ok := tplMap[name]; ok {
		return t, nil
	}
	f, ok := tplZip[name]
	if !ok {
		return nil, nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	root, err := nbt.Read(gz)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	t, err := parseTemplate(name, root)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	tplMap[name] = t
	return t, nil
}

func ints3(v any) ([3]int32, bool) {
	l, ok := v.([]any)
	if !ok || len(l) != 3 {
		return [3]int32{}, false
	}
	var r [3]int32
	for i := range l {
		n, ok := l[i].(int32)
		if !ok {
			return r, false
		}
		r[i] = n
	}
	return r, true
}

func parseTemplate(name string, root map[string]any) (*Template, error) {
	t := &Template{Name: name}
	var ok bool
	if t.Size, ok = ints3(root["size"]); !ok {
		return nil, fmt.Errorf("size が読めない")
	}
	var palettes [][]any
	if p, ok := root["palettes"].([]any); ok {
		for _, x := range p {
			palettes = append(palettes, x.([]any))
		}
	} else if p, ok := root["palette"].([]any); ok {
		palettes = [][]any{p}
	} else {
		return nil, fmt.Errorf("palette がない")
	}
	blocks, _ := root["blocks"].([]any)
	for _, pal := range palettes {
		ids := make([]int32, len(pal))
		for i, e := range pal {
			m := e.(map[string]any)
			props := map[string]string{}
			if pr, ok := m["properties"].(map[string]any); ok {
				for k, v := range pr {
					props[k] = v.(string)
				}
			}
			id, ok := blockstate.ID(m["id"].(string), props)
			if !ok {
				return nil, fmt.Errorf("知らないブロック状態 %v %v", m["id"], props)
			}
			ids[i] = id
		}
		out := make([]TemplateBlock, 0, len(blocks))
		for _, b := range blocks {
			m := b.(map[string]any)
			pos, ok := ints3(m["pos"])
			if !ok {
				return nil, fmt.Errorf("pos が読めない")
			}
			tb := TemplateBlock{Pos: pos, State: ids[m["state"].(int32)]}
			if n, ok := m["nbt"].(map[string]any); ok {
				tb.NBT = n
			}
			out = append(out, tb)
		}
		t.Palettes = append(t.Palettes, out)
	}
	return t, nil
}
