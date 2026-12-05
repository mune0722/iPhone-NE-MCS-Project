// Package world はワールドの状態と、クライアントへ送るチャンクの組み立て。
//
// 計算対象(エンジンに渡す範囲)は x:0〜47, z:0〜47, y:0〜63 の 3×3 チャンク。
// その外側は平らな地面で、計算はしない(見た目用)。
package world

import (
	"math"
	"math/rand"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/engine"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/palette"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
)

const (
	SizeY, SizeZ, SizeX = 64, 48, 48
	RegionChunks        = 3
	RingRadius          = 2 // 計算範囲の外に何チャンク分の地面を置くか
	RingSurface         = 27
	MinY                = -64
	Sections            = 24
)

var Shape = engine.Shape{Y: SizeY, Z: SizeZ, X: SizeX}

type World struct {
	Block, Water, Crop                         []byte
	BlockLight, SkyLight, Redstone, Lamp, Path []byte
	sent                                       []int32
}

func New(seed int64) *World {
	n := Shape.N()
	w := &World{
		Block: make([]byte, n), Water: make([]byte, n), Crop: make([]byte, n),
		BlockLight: make([]byte, n), SkyLight: make([]byte, n), Redstone: make([]byte, n),
		Lamp: make([]byte, n), Path: make([]byte, n), sent: make([]int32, n),
	}
	w.generate(seed)
	return w
}

func Idx(x, y, z int) int { return (y*SizeZ+z)*SizeX + x }

func InRegion(x, y, z int) bool {
	return x >= 0 && x < SizeX && z >= 0 && z < SizeZ && y >= 0 && y < SizeY
}

func (w *World) set(x, y, z int, b byte) {
	if InRegion(x, y, z) {
		w.Block[Idx(x, y, z)] = b
	}
}

// Surface は (x,z) の一番上の固体ブロックの y。
func (w *World) Surface(x, z int) int {
	for y := SizeY - 1; y >= 0; y-- {
		if palette.Table[w.Block[Idx(x, y, z)]].Solid {
			return y
		}
	}
	return 0
}

func (w *World) generate(seed int64) {
	r := rand.New(rand.NewSource(seed))
	p1, p2 := r.Float64()*6, r.Float64()*6
	for z := 0; z < SizeZ; z++ {
		for x := 0; x < SizeX; x++ {
			h := int(float64(RingSurface) + 3*math.Sin(float64(z)/6+p1) + 3*math.Cos(float64(x)/7+p2))
			// 端は外側の平地と高さをそろえる
			edge := min(min(x, SizeX-1-x), min(z, SizeZ-1-z))
			if edge < 4 {
				h = RingSurface + (h-RingSurface)*edge/4
			}
			for y := 0; y <= h; y++ {
				b := byte(palette.Stone)
				if y >= h-2 {
					b = palette.Dirt
				}
				if y == h {
					b = palette.Grass
				}
				w.set(x, y, z, b)
			}
		}
	}
	// 洞窟とグロウストーン
	for k := 0; k < 4; k++ {
		cx, cy, cz := 8+r.Intn(32), 8+r.Intn(12), 8+r.Intn(32)
		rad := 3 + r.Intn(2)
		for y := cy - rad; y <= cy+rad; y++ {
			for z := cz - rad; z <= cz+rad; z++ {
				for x := cx - rad; x <= cx+rad; x++ {
					if (x-cx)*(x-cx)+(y-cy)*(y-cy)+(z-cz)*(z-cz) <= rad*rad {
						w.set(x, y, z, palette.Air)
					}
				}
			}
		}
		w.set(cx, cy+rad, cz, palette.Glowstone)
	}
	// 木
	for k := 0; k < 4; k++ {
		x, z := 6+r.Intn(36), 6+r.Intn(36)
		y := w.Surface(x, z)
		for dy := 1; dy <= 3; dy++ {
			w.set(x, y+dy, z, palette.Stone) // 幹の代わり
		}
		for dy := 3; dy <= 5; dy++ {
			for dz := -2; dz <= 2; dz++ {
				for dx := -2; dx <= 2; dx++ {
					if InRegion(x+dx, y+dy, z+dz) && w.Block[Idx(x+dx, y+dy, z+dz)] == palette.Air {
						w.set(x+dx, y+dy, z+dz, palette.Leaves)
					}
				}
			}
		}
	}
	// 中央に検証用の広場
	cy := RingSurface
	for z := 16; z < 32; z++ {
		for x := 16; x < 32; x++ {
			for y := cy + 1; y < SizeY; y++ {
				w.set(x, y, z, palette.Air)
			}
			for y := 0; y <= cy; y++ {
				if w.Block[Idx(x, y, z)] == palette.Air {
					w.set(x, y, z, palette.Stone)
				}
			}
			w.set(x, cy, z, palette.Grass)
		}
	}
	// レッドストーン: ブロック → ダスト → ランプ
	w.set(17, cy+1, 18, palette.RedstoneBlock)
	for x := 18; x <= 27; x++ {
		w.set(x, cy+1, 18, palette.RedstoneDust)
	}
	w.set(28, cy+1, 18, palette.RedstoneLamp)
	w.set(17, cy+1, 20, palette.RedstoneLamp) // 動力なし(消灯)
	// 畑と水源
	for z := 22; z <= 26; z++ {
		for x := 18; x <= 22; x++ {
			if x == 20 && z == 24 {
				w.set(x, cy, z, palette.WaterSource)
				continue
			}
			w.set(x, cy, z, palette.Farmland)
			w.set(x, cy+1, z, palette.Wheat)
		}
	}
	// 流れる水を見る用の水源(段差の上)
	for z := 26; z <= 30; z++ {
		for x := 26; x <= 30; x++ {
			w.set(x, cy+1, z, palette.Stone)
		}
	}
	w.set(28, cy+2, 28, palette.WaterSource)
	// 松明とガラス
	w.set(24, cy+1, 26, palette.Torch)
	for y := cy + 1; y <= cy+3; y++ {
		w.set(16, y, 28, palette.Glass)
		w.set(16, y, 29, palette.Glass)
	}
	for i, b := range w.Block {
		if b == palette.WaterSource {
			w.Water[i] = 8
		}
	}
}

// EngineInput はエンジンに渡す入力5面を作る。
func (w *World) EngineInput(rnd *rand.Rand, players []byte, buf []byte) []byte {
	n := Shape.N()
	if len(buf) != n*engine.NumIn {
		buf = make([]byte, n*engine.NumIn)
	}
	copy(buf[engine.InBlock*n:], w.Block)
	copy(buf[engine.InWater*n:], w.Water)
	copy(buf[engine.InCrop*n:], w.Crop)
	rb := buf[engine.InRand*n : (engine.InRand+1)*n]
	rnd.Read(rb)
	copy(buf[engine.InPlayers*n:], players)
	return buf
}

// ApplyOutput はエンジンの出力をワールドに反映する。applyWater=false なら水は進めない。
func (w *World) ApplyOutput(out []byte, applyWater bool) {
	n := Shape.N()
	pl := func(k int) []byte { return out[k*n : (k+1)*n] }
	copy(w.BlockLight, pl(engine.OutBlockLight))
	copy(w.SkyLight, pl(engine.OutSkyLight))
	copy(w.Redstone, pl(engine.OutRedstone))
	copy(w.Lamp, pl(engine.OutLampLit))
	copy(w.Crop, pl(engine.OutCrop))
	copy(w.Path, pl(engine.OutPath))
	if applyWater {
		copy(w.Water, pl(engine.OutWater))
	}
}

func (w *World) isDust(x, y, z int) bool {
	return InRegion(x, y, z) && w.Block[Idx(x, y, z)] == palette.RedstoneDust
}

func (w *World) connects(x, y, z int) bool {
	if !InRegion(x, y, z) {
		return false
	}
	b := w.Block[Idx(x, y, z)]
	return b == palette.RedstoneDust || b == palette.RedstoneBlock
}

// StateAt はクライアントに見せるブロック状態ID。
func (w *World) StateAt(x, y, z int) int32 {
	if !InRegion(x, y, z) {
		return ringState(y)
	}
	i := Idx(x, y, z)
	switch w.Block[i] {
	case palette.Air:
		if s := w.Water[i]; s > 0 {
			if s >= 8 {
				return WaterState(8)
			}
			return WaterState(int(8 - s))
		}
		return StAir
	case palette.Stone:
		return StStone
	case palette.Dirt:
		return StDirt
	case palette.Grass:
		return StGrass
	case palette.Glass:
		return StGlass
	case palette.Leaves:
		return StLeaves
	case palette.Torch:
		return StTorch
	case palette.Glowstone:
		return StGlowstone
	case palette.RedstoneBlock:
		return StRedstoneBlk
	case palette.RedstoneLamp:
		if w.Lamp[i] > 0 {
			return StLampLit
		}
		return StLampUnlit
	case palette.Wheat:
		return WheatState(min(int(w.Crop[i]), 7))
	case palette.Farmland:
		return StFarmland7
	case palette.WaterSource:
		return WaterState(0)
	case palette.RedstoneDust:
		const side, none = 1, 2
		c := func(dx, dz int) bool { return w.connects(x+dx, y, z+dz) }
		e, n, s, wst := c(1, 0), c(0, -1), c(0, 1), c(-1, 0)
		dir := func(b bool) int {
			if b {
				return side
			}
			return none
		}
		ew, ns := e || wst, n || s
		switch {
		case !ew && !ns: // 何もつながっていない → 十字
			return WireState(side, side, int(w.Redstone[i]), side, side)
		case ew && !ns: // 東西だけ → 直線
			return WireState(side, none, int(w.Redstone[i]), none, side)
		case ns && !ew:
			return WireState(none, side, int(w.Redstone[i]), side, none)
		}
		return WireState(dir(e), dir(n), int(w.Redstone[i]), dir(s), dir(wst))
	}
	return StStone
}

func ringState(y int) int32 {
	switch {
	case y == MinY:
		return StBedrock
	case y < RingSurface-3:
		return StStone
	case y < RingSurface:
		return StDirt
	case y == RingSurface:
		return StGrass
	}
	return StAir
}

func (w *World) lightAt(x, y, z int) (sky, block byte) {
	if InRegion(x, y, z) {
		i := Idx(x, y, z)
		return w.SkyLight[i], w.BlockLight[i]
	}
	if x >= 0 && x < SizeX && z >= 0 && z < SizeZ {
		if y >= SizeY {
			return 15, 0
		}
		return 0, 0
	}
	if y > RingSurface {
		return 15, 0
	}
	return 0, 0
}

// --- チャンクの組み立て ---

func writePaletted(p *proto.W, vals []int32, minBits int) {
	idx := map[int32]int{}
	var pal []int32
	for _, v := range vals {
		if _, ok := idx[v]; !ok {
			idx[v] = len(pal)
			pal = append(pal, v)
		}
	}
	if len(pal) == 1 {
		p.U8(0)
		p.VarInt(pal[0])
		return
	}
	bits := minBits
	for (1 << bits) < len(pal) {
		bits++
	}
	direct := bits > 8
	if direct {
		bits = 16 // 全状態数 35,723 を表せる幅
		p.U8(uint8(bits))
	} else {
		p.U8(uint8(bits))
		p.VarInt(int32(len(pal)))
		for _, v := range pal {
			p.VarInt(v)
		}
	}
	per := 64 / bits
	nLongs := (len(vals) + per - 1) / per
	for l := 0; l < nLongs; l++ {
		var word uint64
		for k := 0; k < per; k++ {
			j := l*per + k
			if j >= len(vals) {
				break
			}
			v := uint64(vals[j])
			if !direct {
				v = uint64(idx[vals[j]])
			}
			word |= v << (uint(k * bits))
		}
		p.I64(int64(word))
	}
}

type lightSet struct {
	skyMask, blockMask, emptySky, emptyBlock uint64
	sky, block                               [][]byte
}

func (w *World) chunkLight(cx, cz int) lightSet {
	var ls lightSet
	for s := -1; s <= Sections; s++ {
		bit := uint64(1) << uint(s+1)
		sky := make([]byte, 2048)
		blk := make([]byte, 2048)
		anySky, anyBlk := false, false
		if s >= 0 && s < Sections {
			baseY := MinY + s*16
			for ly := 0; ly < 16; ly++ {
				for lz := 0; lz < 16; lz++ {
					for lx := 0; lx < 16; lx++ {
						sv, bv := w.lightAt(cx*16+lx, baseY+ly, cz*16+lz)
						j := ly<<8 | lz<<4 | lx
						sh := uint((j & 1) * 4)
						sky[j>>1] |= sv << sh
						blk[j>>1] |= bv << sh
						anySky = anySky || sv > 0
						anyBlk = anyBlk || bv > 0
					}
				}
			}
		} else if s == Sections {
			for j := range sky {
				sky[j] = 0xFF
			}
			anySky = true
		}
		if anySky {
			ls.skyMask |= bit
			ls.sky = append(ls.sky, sky)
		} else {
			ls.emptySky |= bit
		}
		if anyBlk {
			ls.blockMask |= bit
			ls.block = append(ls.block, blk)
		} else {
			ls.emptyBlock |= bit
		}
	}
	return ls
}

func writeLight(p *proto.W, ls lightSet) {
	for _, m := range []uint64{ls.skyMask, ls.blockMask, ls.emptySky, ls.emptyBlock} {
		p.BitSet(m)
	}
	for _, arrs := range [][][]byte{ls.sky, ls.block} {
		p.VarInt(int32(len(arrs)))
		for _, a := range arrs {
			p.VarInt(int32(len(a)))
			p.Write(a)
		}
	}
}

// ChunkPacket は map_chunk パケット(枠付き)を作る。
func (w *World) ChunkPacket(cx, cz int) []byte {
	data := &proto.W{}
	vals := make([]int32, 4096)
	for s := 0; s < Sections; s++ {
		baseY := MinY + s*16
		count := 0
		for ly := 0; ly < 16; ly++ {
			for lz := 0; lz < 16; lz++ {
				for lx := 0; lx < 16; lx++ {
					v := w.StateAt(cx*16+lx, baseY+ly, cz*16+lz)
					vals[ly<<8|lz<<4|lx] = v
					if v != StAir {
						count++
					}
				}
			}
		}
		fluids := 0
		for _, v := range vals {
			if blockstate.States[v].Fluid != nil {
				fluids++
			}
		}
		data.I16(int16(count))
		data.I16(int16(fluids))
		writePaletted(data, vals, 4)
		// バイオームは全部 plains
		data.U8(0)
		data.VarInt(registry.PlainsIndex)
	}
	p := proto.NewPacket(proto.PMapChunk)
	p.I32(int32(cx))
	p.I32(int32(cz))
	w.writeHeightmaps(p, cx, cz)
	p.VarInt(int32(data.Len()))
	p.Write(data.Bytes())
	p.VarInt(0) // ブロックエンティティなし
	writeLight(p, w.chunkLight(cx, cz))
	return p.Frame()
}

// ハイトマップの種類(26.3 の Heightmap.Types の番号)
const (
	hmWorldSurface           = 1
	hmMotionBlocking         = 4
	hmMotionBlockingNoLeaves = 5
)

// writeHeightmaps は WORLD_SURFACE・MOTION_BLOCKING・MOTION_BLOCKING_NO_LEAVES を書く。
// 値は「一番上のブロックの y - 最低高度 + 1」(何もなければ 0)、9 bit ずつ 7 個 / long。
func (w *World) writeHeightmaps(p *proto.W, cx, cz int) {
	const bits, per = 9, 7
	var surf, motion, noLeaves [256]int
	for lz := 0; lz < 16; lz++ {
		for lx := 0; lx < 16; lx++ {
			k := lz*16 + lx
			for y := MinY + Sections*16 - 1; y >= MinY; y-- {
				s := &blockstate.States[w.StateAt(cx*16+lx, y, cz*16+lz)]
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
				if blocks && noLeaves[k] == 0 && !strings.HasSuffix(s.Block, "_leaves") {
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
	}{{hmWorldSurface, &surf}, {hmMotionBlockingNoLeaves, &noLeaves}, {hmMotionBlocking, &motion}} {
		p.VarInt(hm.t)
		n := (256 + per - 1) / per
		p.VarInt(int32(n))
		for l := 0; l < n; l++ {
			var word uint64
			for k := 0; k < per; k++ {
				j := l*per + k
				if j < 256 {
					word |= uint64(hm.v[j]) << uint(k*bits)
				}
			}
			p.I64(int64(word))
		}
	}
}

// LightPacket は update_light パケット。
func (w *World) LightPacket(cx, cz int) []byte {
	p := proto.NewPacket(proto.PUpdateLight)
	p.VarInt(int32(cx))
	p.VarInt(int32(cz))
	writeLight(p, w.chunkLight(cx, cz))
	return p.Frame()
}

// AllChunks は送るチャンクの一覧(計算範囲 + 周りの地面)。
func AllChunks() [][2]int {
	var cs [][2]int
	for cz := -RingRadius; cz < RegionChunks+RingRadius; cz++ {
		for cx := -RingRadius; cx < RegionChunks+RingRadius; cx++ {
			cs = append(cs, [2]int{cx, cz})
		}
	}
	return cs
}

// MarkAllSent は今の見た目を「送信済み」として記録する。
func (w *World) MarkAllSent() {
	for y := 0; y < SizeY; y++ {
		for z := 0; z < SizeZ; z++ {
			for x := 0; x < SizeX; x++ {
				w.sent[Idx(x, y, z)] = w.StateAt(x, y, z)
			}
		}
	}
}

// DiffPackets は前回から変わったブロックを multi_block_change にまとめる。変わったセル数も返す。
func (w *World) DiffPackets() ([][]byte, int) {
	type key struct{ cx, sy, cz int }
	groups := map[key][]int64{}
	changed := 0
	for y := 0; y < SizeY; y++ {
		for z := 0; z < SizeZ; z++ {
			for x := 0; x < SizeX; x++ {
				i := Idx(x, y, z)
				v := w.StateAt(x, y, z)
				if v == w.sent[i] {
					continue
				}
				w.sent[i] = v
				changed++
				k := key{x >> 4, (y - MinY) >> 4, z >> 4}
				rec := int64(v)<<12 | int64((x&15)<<8|(z&15)<<4|((y-MinY)&15))
				groups[k] = append(groups[k], rec)
			}
		}
	}
	var pkts [][]byte
	for k, recs := range groups {
		p := proto.NewPacket(proto.PMultiBlockChange)
		sy := k.sy + MinY/16
		v := (uint64(int64(k.cx))&0x3FFFFF)<<42 | (uint64(int64(k.cz))&0x3FFFFF)<<20 | (uint64(int64(sy)) & 0xFFFFF)
		p.I64(int64(v))
		p.VarInt(int32(len(recs)))
		for _, r := range recs {
			p.VarLong(r)
		}
		pkts = append(pkts, p.Frame())
	}
	return pkts, changed
}
