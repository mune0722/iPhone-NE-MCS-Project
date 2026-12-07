package anvil

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
)

// DataVersion はバニラ 26.3 のワールドの版(version.json の world_version)。
const DataVersion = 5023

// FromColumn はチャンクをバニラ 26.3 の保存形式の NBT にする。
func FromColumn(c *chunk.Column, biome string) map[string]any {
	var sections []any
	for si, s := range c.Sections {
		y := int8(si + chunk.MinY/16)
		sec := map[string]any{
			"Y":      y,
			"biomes": biomesNBT(c.Biomes[si], biome),
		}
		if s == nil {
			sec["block_states"] = map[string]any{"palette": []any{"minecraft:air"}}
			sections = append(sections, sec)
			continue
		}
		// パレットと詰めたデータ
		index := map[uint16]int{}
		var pal []any
		for _, v := range s.States {
			if _, ok := index[v]; !ok {
				index[v] = len(pal)
				// 26.x の形: プロパティなしは名前の文字列、ありは {id, properties}
				st := &blockstate.States[v]
				if len(st.Props) == 0 {
					pal = append(pal, st.Block)
				} else {
					props := map[string]any{}
					for k, pv := range st.Props {
						props[k] = pv
					}
					pal = append(pal, map[string]any{"id": st.Block, "properties": props})
				}
			}
		}
		bs := map[string]any{"palette": nbt.Mixed(pal)}
		if len(pal) > 1 {
			bits := 4
			for (1 << bits) < len(pal) {
				bits++
			}
			per := 64 / bits
			data := make([]int64, (4096+per-1)/per)
			for i, v := range s.States {
				data[i/per] |= int64(uint64(index[v]) << uint((i%per)*bits))
			}
			bs["data"] = data
		}
		sec["block_states"] = bs
		sec["SkyLight"] = append([]byte(nil), s.Sky[:]...)
		sec["BlockLight"] = append([]byte(nil), s.Block[:]...)
		sections = append(sections, sec)
	}
	structures := map[string]any{"starts": map[string]any{}, "References": map[string]any{}}
	if c.Structures != nil {
		structures = c.Structures
	}
	return map[string]any{
		"DataVersion":    int32(DataVersion),
		"xPos":           int32(c.X),
		"zPos":           int32(c.Z),
		"yPos":           int32(chunk.MinY / 16),
		"Status":         "minecraft:full",
		"LastUpdate":     int64(0),
		"InhabitedTime":  int64(0),
		"isLightOn":      int8(1),
		"sections":       sections,
		"block_entities": blockEntitiesNBT(c),
		"block_ticks":    []any{},
		"fluid_ticks":    []any{},
		"PostProcessing": []any{},
		"structures":     structures,
	}
}

// WriteChunks はチャンクをリージョンファイルに書く。同じリージョンの他のチャンクはそのまま残す。
func WriteChunks(worldDir string, cols []*chunk.Column, biome string) error {
	byRegion := map[[2]int][]*chunk.Column{}
	for _, c := range cols {
		k := [2]int{c.X >> 5, c.Z >> 5}
		byRegion[k] = append(byRegion[k], c)
	}
	for rk, list := range byRegion {
		if err := writeRegion(worldDir, rk, list, biome); err != nil {
			return err
		}
	}
	return nil
}

func compressChunk(root map[string]any) ([]byte, error) {
	var raw bytes.Buffer
	if err := nbt.Write(&raw, root); err != nil {
		return nil, err
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(raw.Bytes())
	zw.Close()
	out := make([]byte, 5+z.Len())
	binary.BigEndian.PutUint32(out, uint32(z.Len()+1))
	out[4] = 2 // zlib
	copy(out[5:], z.Bytes())
	return out, nil
}

func writeRegion(worldDir string, rk [2]int, cols []*chunk.Column, biome string) error {
	path := RegionPath(worldDir, rk[0]<<5, rk[1]<<5)
	upd := map[int][]byte{}
	for _, c := range cols {
		b, err := compressChunk(FromColumn(c, biome))
		if err != nil {
			return fmt.Errorf("チャンク (%d,%d): %w", c.X, c.Z, err)
		}
		upd[(c.X&31)+(c.Z&31)*32] = b
	}
	return mergeRegion(path, upd)
}

// mergeRegion はリージョンファイルの既存のチャンクを生のまま残し、upd の分(圧縮済み)を入れ替えて書く。
func mergeRegion(path string, upd map[int][]byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// 既存のチャンクを生のまま集める
	entries := map[int][]byte{}
	if old, err := os.ReadFile(path); err == nil && len(old) >= 8192 {
		for i := 0; i < 1024; i++ {
			off := int(old[4*i])<<16 | int(old[4*i+1])<<8 | int(old[4*i+2])
			cnt := int(old[4*i+3])
			if off == 0 || (off+cnt)*4096 > len(old) {
				continue
			}
			n := int(binary.BigEndian.Uint32(old[off*4096:]))
			if n <= 0 || off*4096+4+n > len(old) {
				continue
			}
			entries[i] = append([]byte(nil), old[off*4096:off*4096+4+n]...)
		}
	}
	for i, b := range upd {
		entries[i] = b
	}
	idx := make([]int, 0, len(entries))
	for i := range entries {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	header := make([]byte, 8192)
	var body bytes.Buffer
	sector := 2
	for _, i := range idx {
		b := entries[i]
		n := (len(b) + 4095) / 4096
		if n > 255 {
			return fmt.Errorf("チャンクが大きすぎる(%d セクター)", n)
		}
		header[4*i] = byte(sector >> 16)
		header[4*i+1] = byte(sector >> 8)
		header[4*i+2] = byte(sector)
		header[4*i+3] = byte(n)
		body.Write(b)
		body.Write(make([]byte, n*4096-len(b)))
		sector += n
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(header, body.Bytes()...), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func blockEntitiesNBT(c *chunk.Column) []any {
	out := []any{}
	for _, d := range c.BlockEntities {
		out = append(out, d)
	}
	return out
}
