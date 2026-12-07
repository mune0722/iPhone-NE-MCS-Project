// Package chunk は無限ワールド用のチャンク(16×384×16)。全ブロック状態(35,723 種類)をそのまま持つ。
package chunk

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

const (
	MinY     = -64
	Sections = 24
	Height   = Sections * 16
)

// Section は 16×16×16 の区画。番号の並びは y<<8 | z<<4 | x。
type Section struct {
	States     [4096]uint16
	Sky, Block [2048]byte // 光(4bit ずつ、下位 4bit が偶数番目)
	NonAir     int
}

func idx(x, y, z int) int { return (y&15)<<8 | (z&15)<<4 | (x & 15) }

func (s *Section) Get(x, y, z int) uint16 { return s.States[idx(x, y, z)] }

func (s *Section) Set(x, y, z int, v uint16) {
	i := idx(x, y, z)
	old := s.States[i]
	if old == v {
		return
	}
	if blockstate.States[old].Air {
		s.NonAir++
	}
	if blockstate.States[v].Air {
		s.NonAir--
	}
	s.States[i] = v
}

func (s *Section) Light(x, y, z int) (sky, block byte) {
	i := idx(x, y, z)
	sh := uint((i & 1) * 4)
	return (s.Sky[i>>1] >> sh) & 15, (s.Block[i>>1] >> sh) & 15
}

func (s *Section) SetLight(x, y, z int, sky, block byte) {
	i := idx(x, y, z)
	sh := uint((i & 1) * 4)
	s.Sky[i>>1] = s.Sky[i>>1]&^(15<<sh) | (sky&15)<<sh
	s.Block[i>>1] = s.Block[i>>1]&^(15<<sh) | (block&15)<<sh
}

// Column は1チャンク(縦に 24 区画)。区画が nil なら全部空気で、空の光は 15。
type Column struct {
	X, Z     int
	Sections [Sections]*Section
	// Biomes は区画ごとの 4×4×4 のバイオーム番号(クライアント側のレジストリ番号、並びは y<<4|z<<2|x)。
	// nil の区画は Packet に渡した既定のバイオーム。
	Biomes [Sections]*[64]uint16
	Dirty  bool // 保存が必要
	// BlockEntities はブロックエンティティの保存データ(バニラの block_entities の 1 件。id・x・y・z を含む)。
	// キーはワールド座標。ブロックエンティティを持つブロックでもデータがなければ入っていない(送るときは空として扱う)。
	BlockEntities map[[3]int]map[string]any
	// Structures は保存する structures タグ({starts, References}。バニラの chunk NBT と同じ形)。nil なら空で保存する。
	Structures map[string]any
}

// BlockEntityIDs は block_entity_type レジストリ(名前 → 番号)。
var BlockEntityIDs = vanilla.Registries["minecraft:block_entity_type"]

// BlockEntity はその位置のデータ(なければ nil)。
func (c *Column) BlockEntity(x, y, z int) map[string]any {
	return c.BlockEntities[[3]int{x, y, z}]
}

// SetBlockEntity はデータを置き換える(nil で消す)。
func (c *Column) SetBlockEntity(x, y, z int, d map[string]any) {
	k := [3]int{x, y, z}
	if d == nil {
		delete(c.BlockEntities, k)
	} else {
		if c.BlockEntities == nil {
			c.BlockEntities = map[[3]int]map[string]any{}
		}
		c.BlockEntities[k] = d
	}
	c.Dirty = true
}

// BiomeBits はバイオームの直接表現のビット数(レジストリ 67 個 → 7)。
var BiomeBits = 7

func New(x, z int) *Column { return &Column{X: x, Z: z} }

// Get はチャンク内座標(x,z は 0〜15、y はワールドの高さ)の状態。
func (c *Column) Get(x, y, z int) uint16 {
	si := (y - MinY) >> 4
	if si < 0 || si >= Sections || c.Sections[si] == nil {
		return 0
	}
	return c.Sections[si].Get(x, y, z)
}

// EnsureSection は区画がなければ作る(全部空気、空の光 15)。
func (c *Column) EnsureSection(si int) *Section {
	if c.Sections[si] == nil {
		s := &Section{}
		for i := range s.Sky {
			s.Sky[i] = 0xFF
		}
		c.Sections[si] = s
	}
	return c.Sections[si]
}

func (c *Column) Set(x, y, z int, v uint16) {
	si := (y - MinY) >> 4
	if si < 0 || si >= Sections {
		return
	}
	if c.Sections[si] == nil {
		if blockstate.States[v].Air {
			return
		}
		s := &Section{}
		for i := range s.Sky {
			s.Sky[i] = 0xFF
		}
		c.Sections[si] = s
	}
	c.Sections[si].Set(x, y, z, v)
	c.Dirty = true
}

// --- 通信用(26.3 の形式) ---

func writePaletted(p *proto.W, vals []uint16, minBits, maxBits, directBits int) {
	index := map[uint16]int{}
	var pal []uint16
	for _, v := range vals {
		if _, ok := index[v]; !ok {
			index[v] = len(pal)
			pal = append(pal, v)
		}
	}
	if len(pal) == 1 {
		p.U8(0)
		p.VarInt(int32(pal[0]))
		return
	}
	bits := minBits
	for (1 << bits) < len(pal) {
		bits++
	}
	direct := bits > maxBits
	if direct {
		bits = directBits
	}
	p.U8(uint8(bits))
	if !direct {
		p.VarInt(int32(len(pal)))
		for _, v := range pal {
			p.VarInt(int32(v))
		}
	}
	per := 64 / bits
	for l := 0; l < (len(vals)+per-1)/per; l++ {
		var word uint64
		for k := 0; k < per; k++ {
			j := l*per + k
			if j >= len(vals) {
				break
			}
			v := uint64(vals[j])
			if !direct {
				v = uint64(index[vals[j]])
			}
			word |= v << uint(k*bits)
		}
		p.I64(int64(word))
	}
}

// 全状態数 35,723 を表すのに必要な bit 数
const stateBits = 16

func (c *Column) heightmaps(p *proto.W) {
	const bits, per = 9, 7
	var surf, motion, noLeaves [256]int
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			k := z*16 + x
			for y := MinY + Height - 1; y >= MinY; y-- {
				s := &blockstate.States[c.Get(x, y, z)]
				if s.Air {
					continue
				}
				h := y - MinY + 1
				if surf[k] == 0 {
					surf[k] = h
				}
				blocks := s.Fluid != nil || len(s.Collision) > 0
				if blocks && motion[k] == 0 {
					motion[k] = h
				}
				if blocks && !strings.HasSuffix(s.Block, "_leaves") {
					noLeaves[k] = h
					break
				}
			}
		}
	}
	p.VarInt(3)
	for _, hm := range []struct {
		t int32
		v *[256]int
	}{{1, &surf}, {5, &noLeaves}, {4, &motion}} { // WORLD_SURFACE, MOTION_BLOCKING_NO_LEAVES, MOTION_BLOCKING
		p.VarInt(hm.t)
		n := (256 + per - 1) / per
		p.VarInt(int32(n))
		for l := 0; l < n; l++ {
			var word uint64
			for k := 0; k < per; k++ {
				if j := l*per + k; j < 256 {
					word |= uint64(hm.v[j]) << uint(k*bits)
				}
			}
			p.I64(int64(word))
		}
	}
}

// WriteLight は光のデータ(マスク4つ + 配列)を書く。区画の上下に1つずつ余分な層がある。
func (c *Column) WriteLight(p *proto.W) {
	var skyMask, blockMask, emptySky, emptyBlock uint64
	var sky, block [][]byte
	full := make([]byte, 2048)
	for i := range full {
		full[i] = 0xFF
	}
	for l := -1; l <= Sections; l++ {
		bit := uint64(1) << uint(l+1)
		var s *Section
		if l >= 0 && l < Sections {
			s = c.Sections[l]
		}
		switch {
		case l == -1:
			emptySky |= bit
			emptyBlock |= bit
			continue
		case s == nil:
			skyMask |= bit
			sky = append(sky, full)
			emptyBlock |= bit
			continue
		}
		skyMask |= bit
		sky = append(sky, s.Sky[:])
		blockMask |= bit
		block = append(block, s.Block[:])
	}
	p.BitSet(skyMask)
	p.BitSet(blockMask)
	p.BitSet(emptySky)
	p.BitSet(emptyBlock)
	for _, arrs := range [][][]byte{sky, block} {
		p.VarInt(int32(len(arrs)))
		for _, a := range arrs {
			p.VarInt(int32(len(a)))
			p.Write(a)
		}
	}
}

// Packet は level_chunk_with_light パケット(枠付き)。biome は Biomes が無い区画のバイオーム番号。
func (c *Column) Packet(id int32, biome int32) []byte {
	data := &proto.W{}
	air := make([]uint16, 4096)
	for si, s := range c.Sections {
		vals := air
		nonAir, fluids := 0, 0
		if s != nil {
			vals = s.States[:]
			nonAir = s.NonAir
			for _, v := range vals {
				if blockstate.States[v].Fluid != nil {
					fluids++
				}
			}
		}
		data.I16(int16(nonAir))
		data.I16(int16(fluids))
		writePaletted(data, vals, 4, 8, stateBits)
		if b := c.Biomes[si]; b != nil {
			writePaletted(data, b[:], 1, 3, BiomeBits)
		} else {
			data.U8(0)
			data.VarInt(biome)
		}
	}
	p := proto.NewPacket(id)
	p.I32(int32(c.X))
	p.I32(int32(c.Z))
	c.heightmaps(p)
	p.VarInt(int32(data.Len()))
	p.Write(data.Bytes())
	c.writeBlockEntities(p)
	c.WriteLight(p)
	return p.Frame()
}

// hasBE はブロックエンティティを持つ状態か(状態番号ごとの表)。
var hasBE = func() []bool {
	t := make([]bool, len(blockstate.States))
	for i := range t {
		t[i] = blockstate.BlockEntityType(uint16(i)) != ""
	}
	return t
}()

// writeBlockEntities は ClientboundLevelChunkPacketData.BlockEntityInfo の列。
// クライアントはこれがないとチェストなどを描かない。中身は getUpdateTag(チェストなどは空、看板などは未対応で空)。
func (c *Column) writeBlockEntities(p *proto.W) {
	type info struct {
		xz   byte
		y    int16
		kind int32
	}
	var list []info
	for si, s := range c.Sections {
		if s == nil {
			continue
		}
		for i, v := range s.States {
			if v == 0 || !hasBE[v] {
				continue
			}
			id, ok := BlockEntityIDs[blockstate.BlockEntityType(v)]
			if !ok {
				continue
			}
			x, z, y := i&15, (i>>4)&15, MinY+si*16+(i>>8)
			list = append(list, info{byte(x<<4 | z), int16(y), id})
		}
	}
	p.VarInt(int32(len(list)))
	for _, e := range list {
		p.U8(e.xz)
		p.I16(e.y)
		p.VarInt(e.kind)
		p.U8(0) // 空のタグは Optional.empty → END(OPTIONAL_COMPOUND_TAG)
	}
}

// MotionBlockingY は Heightmap.Types.MOTION_BLOCKING の値(いちばん上の「動きを止める/液体のある」ブロックの y + 1。無ければ MinY)。
func (c *Column) MotionBlockingY(x, z int) int {
	for y := MinY + Height - 1; y >= MinY; y-- {
		s := &blockstate.States[c.Get(x&15, y, z&15)]
		if !s.Air && (s.Fluid != nil || len(s.Collision) > 0) {
			return y + 1
		}
	}
	return MinY
}

// BiomeData は ClientboundChunksBiomesPacket.ChunkBiomeData のバッファ(区画ごとのバイオームの PalettedContainer を並べたもの)。
// 区画に Biomes が無いときは biome 番号の単一値で書く。
func (c *Column) BiomeData(biome int32) []byte {
	data := &proto.W{}
	for si := range c.Sections {
		if b := c.Biomes[si]; b != nil {
			writePaletted(data, b[:], 1, 3, BiomeBits)
		} else {
			data.U8(0)
			data.VarInt(biome)
		}
	}
	return data.Bytes()
}
