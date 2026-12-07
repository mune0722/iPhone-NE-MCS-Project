// Package anvil はバニラのワールド保存形式(Anvil、.mca のリージョンファイル)の読み込み。
// 26.x では world/dimensions/minecraft/overworld/region/r.X.Z.mca に保存される。
package anvil

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
)

// RegionPath はチャンク座標を含むリージョンファイルのパス。
func RegionPath(worldDir string, cx, cz int) string { return regionPathIn(worldDir, "region", cx, cz) }

// EntitiesPath は entities フォルダの側のパス(26.x の world/dimensions/minecraft/overworld/entities/)。
func EntitiesPath(worldDir string, cx, cz int) string {
	return regionPathIn(worldDir, "entities", cx, cz)
}

func regionPathIn(worldDir, dir string, cx, cz int) string {
	return filepath.Join(worldDir, "dimensions", "minecraft", "overworld", dir,
		fmt.Sprintf("r.%d.%d.mca", cx>>5, cz>>5))
}

// ReadChunkNBT はリージョンファイルから1チャンク分の NBT を読む。無ければ nil。
func ReadChunkNBT(worldDir string, cx, cz int) (map[string]any, error) {
	return readChunkAt(RegionPath(worldDir, cx, cz), cx, cz)
}

func readChunkAt(path string, cx, cz int) (map[string]any, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var loc [4]byte
	if _, err := f.ReadAt(loc[:], int64(4*((cx&31)+(cz&31)*32))); err != nil {
		return nil, err
	}
	off := int64(loc[0])<<16 | int64(loc[1])<<8 | int64(loc[2])
	if off == 0 {
		return nil, nil
	}
	var hdr [5]byte
	if _, err := f.ReadAt(hdr[:], off*4096); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint32(hdr[:4])) - 1
	if n <= 0 || n > 16<<20 {
		return nil, fmt.Errorf("チャンク (%d,%d) の長さがおかしい: %d", cx, cz, n)
	}
	data := make([]byte, n)
	if _, err := f.ReadAt(data, off*4096+5); err != nil {
		return nil, err
	}
	var r io.Reader
	switch hdr[4] {
	case 1:
		r, err = gzip.NewReader(bytes.NewReader(data))
	case 2:
		r, err = zlib.NewReader(bytes.NewReader(data))
	case 3:
		r = bytes.NewReader(data)
	default:
		return nil, fmt.Errorf("対応していない圧縮形式 %d", hdr[4])
	}
	if err != nil {
		return nil, err
	}
	return nbt.Read(r)
}

// ToColumn はチャンクの NBT をこちらのチャンクに変換する。光もバニラの保存値を使う。
func ToColumn(cx, cz int, root map[string]any) (*chunk.Column, error) {
	c := chunk.New(cx, cz)
	secs, _ := root["sections"].([]any)
	for _, sv := range secs {
		sm, _ := sv.(map[string]any)
		y, _ := sm["Y"].(int8)
		si := int(y) - chunk.MinY/16
		if si < 0 || si >= chunk.Sections {
			continue
		}
		if b := readBiomes(sm["biomes"]); b != nil {
			c.Biomes[si] = b
		}
		bs, _ := sm["block_states"].(map[string]any)
		palList, _ := bs["palette"].([]any)
		if len(palList) == 0 {
			continue
		}
		pal := make([]uint16, len(palList))
		for i, pv := range palList {
			// 26.x: プロパティなしは名前だけ({"": 名前} に包まれる)、ありは {id, properties}。
			// 古い形式 {Name, Properties} も読む。
			pm, _ := pv.(map[string]any)
			name, _ := pv.(string) // 全部プロパティなしなら文字列のリスト
			if name == "" {
				name, _ = pm[""].(string)
			}
			if name == "" {
				name, _ = pm["id"].(string)
			}
			if name == "" {
				name, _ = pm["Name"].(string)
			}
			props := map[string]string{}
			pp, ok := pm["properties"].(map[string]any)
			if !ok {
				pp, _ = pm["Properties"].(map[string]any)
			}
			for k, v := range pp {
				props[k], _ = v.(string)
			}
			id, ok := blockstate.ID(name, props)
			if !ok {
				return nil, fmt.Errorf("知らないブロック状態: %s %v", name, props)
			}
			pal[i] = uint16(id)
		}
		data, _ := bs["data"].([]int64)
		bits := 4
		for (1 << bits) < len(pal) {
			bits++
		}
		per := 64 / bits
		baseY := chunk.MinY + si*16
		for i := 0; i < 4096; i++ {
			v := pal[0]
			if len(pal) > 1 {
				word := uint64(data[i/per])
				v = pal[(word>>uint((i%per)*bits))&(1<<bits-1)]
			}
			if v != 0 {
				c.Set(i&15, baseY+(i>>8), (i>>4)&15, v)
			}
		}
		if s := c.Sections[si]; s != nil {
			if sky, ok := sm["SkyLight"].([]byte); ok && len(sky) == 2048 {
				copy(s.Sky[:], sky)
			}
			if bl, ok := sm["BlockLight"].([]byte); ok && len(bl) == 2048 {
				copy(s.Block[:], bl)
			}
		}
	}
	if bes, ok := root["block_entities"].([]any); ok {
		for _, v := range bes {
			m, _ := v.(map[string]any)
			x, _ := m["x"].(int32)
			y, _ := m["y"].(int32)
			z, _ := m["z"].(int32)
			if m != nil {
				c.SetBlockEntity(int(x), int(y), int(z), m)
			}
		}
	}
	if st, ok := root["structures"].(map[string]any); ok {
		c.Structures = st // 読み込んだ構造物の保存データはそのまま持ち回る
	}
	c.Dirty = false
	return c, nil
}

// ListChunks はワールドに保存されているチャンクの座標を全部返す。
func ListChunks(worldDir string) ([][2]int, error) {
	dir := filepath.Join(worldDir, "dimensions", "minecraft", "overworld", "region")
	files, err := filepath.Glob(filepath.Join(dir, "r.*.*.mca"))
	if err != nil {
		return nil, err
	}
	var out [][2]int
	for _, fn := range files {
		var rx, rz int
		if _, err := fmt.Sscanf(filepath.Base(fn), "r.%d.%d.mca", &rx, &rz); err != nil {
			continue
		}
		b, err := os.ReadFile(fn)
		if err != nil || len(b) < 4096 {
			continue
		}
		for i := 0; i < 1024; i++ {
			if b[4*i] != 0 || b[4*i+1] != 0 || b[4*i+2] != 0 {
				out = append(out, [2]int{rx*32 + i%32, rz*32 + i/32})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0]*100000+out[i][1] < out[j][0]*100000+out[j][1] })
	return out, nil
}
