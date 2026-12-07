package feature

import (
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/surface"
)

const (
	MinY     = -64
	MaxY     = 319 // 最後の y
	Height   = 384
	Sections = 24
	SeaLevel = 63
)

// HeightmapType は Heightmap.Types。
type HeightmapType int

const (
	WorldSurfaceWG HeightmapType = iota
	WorldSurface
	OceanFloorWG
	OceanFloor
	MotionBlocking
	MotionBlockingNoLeaves
	numHeightmaps
)

// heightmapsAfterTerrain は status が terrain 以降のチャンクで setBlockState が更新する(なければ作る)高さ地図(FINAL_HEIGHTMAPS)。
var finalHeightmaps = [...]HeightmapType{WorldSurface, OceanFloor, MotionBlocking, MotionBlockingNoLeaves}

// Source はワールド生成の入口(gen.Generator が満たす)。地物は「彫りまで終えた」チャンクの上で動く。
type Source interface {
	Seed() int64
	// Terrain は彫りまで終えたチャンクのブロック状態([(y-MinY)*256 + z*16 + x] の状態番号)。呼び出し側が書き換えてよい複製を返す。
	Terrain(cx, cz int32) []uint16
	// Biomes はチャンクに保存されたバイオーム(区画ごと 4×4×4、並びは y<<4|z<<2|x)。
	Biomes(cx, cz int32) [Sections][64]string
	// NoiseBiome はクォート座標のノイズバイオーム(BiomeManager が引く先)。
	NoiseBiome(qx, qy, qz int32) string
}

// Chunk は地物の段階のチャンク(ProtoChunk 相当)。
type Chunk struct {
	CX, CZ int32
	States []uint16
	// 空のチャンクは依存の外側(距離 2 以上)の読み取り専用の空気。
	empty bool
	// hm は高さ地図(最初の空きの y)。nil なら未作成。
	hm [numHeightmaps]*[256]int32
	// nonAir は区画ごとの空気でないブロックの数(LevelChunkSection.hasOnlyAir)。
	nonAir [Sections]int32
	// Post は後処理に回す位置(ProtoChunk.markPosForPostProcessing。States の添字)。
	Post []int32
	// PostShape は構造物が置いた SHAPE_CHECK_BLOCKS(フェンス・松明など)の位置。完成時に隣に合わせて状態を更新する。
	PostShape []int32
}

var (
	airID, voidAirID uint16
	blocksMotionHM   []bool
	blocksMotionNoLv []bool
	notAirHM         []bool
	fluidHM          []bool
	hmPreds          [numHeightmaps][]bool
	hmInit           = initHM
)

func init() { initHM() }

func initHM() {
	a, _ := blockstate.ID("minecraft:air", nil)
	airID = uint16(a)
	v, _ := blockstate.ID("minecraft:void_air", nil)
	voidAirID = uint16(v)
	n := len(blockstate.States)
	bm := BlockTag("blocks_motion_in_heightmap")
	bmnl := BlockTag("blocks_motion_in_heightmap_no_leaves")
	var preds [numHeightmaps][]bool
	for i := range preds {
		preds[i] = make([]bool, n)
	}
	for id := 0; id < n; id++ {
		s := &blockstate.States[id]
		fluid := s.Fluid != nil
		notAir := !s.Air
		preds[WorldSurfaceWG][id] = notAir
		preds[WorldSurface][id] = notAir
		preds[OceanFloorWG][id] = bm[id]
		preds[OceanFloor][id] = bm[id]
		preds[MotionBlocking][id] = bm[id] || fluid
		preds[MotionBlockingNoLeaves][id] = bmnl[id] || fluid
	}
	hmPreds = preds
}

func idx(x, y, z int32) int { return int(y-MinY)*256 + int(z)*16 + int(x) }

// NewChunk は状態の並びからチャンクを作る。WG の 2 つの高さ地図は(バニラが彫りまでに更新したのと同じ)現在の状態で作る。
func NewChunk(cx, cz int32, states []uint16) *Chunk {
	c := &Chunk{CX: cx, CZ: cz, States: states}
	for i, st := range states {
		if !blockstate.States[st].Air {
			c.nonAir[i>>12]++
		}
	}
	c.prime(WorldSurfaceWG)
	c.prime(OceanFloorWG)
	return c
}

func emptyChunk(cx, cz int32) *Chunk {
	return &Chunk{CX: cx, CZ: cz, States: make([]uint16, Height*256), empty: true}
}

// State はチャンク内の位置(x,z は 0..15、y は MinY..MaxY)の状態。
func (c *Chunk) State(x, y, z int32) uint16 { return c.States[idx(x, y, z)] }

// prime は Heightmap.primeHeightmaps(1 種類)。
func (c *Chunk) prime(t HeightmapType) *[256]int32 {
	h := new([256]int32)
	pred := hmPreds[t]
	for z := int32(0); z < 16; z++ {
		for x := int32(0); x < 16; x++ {
			v := int32(MinY)
			for y := int32(MaxY); y >= MinY; y-- {
				if pred[c.States[idx(x, y, z)]] {
					v = y + 1
					break
				}
			}
			h[z*16+x] = v
		}
	}
	c.hm[t] = h
	return h
}

// firstAvailable は ChunkAccess.getHeight(type, x, z) + 1(高さ地図が無ければ作る)。
func (c *Chunk) firstAvailable(t HeightmapType, x, z int32) int32 {
	h := c.hm[t]
	if h == nil {
		h = c.prime(t)
	}
	return h[z*16+x]
}

// updateHM は Heightmap.update。
func (c *Chunk) updateHM(t HeightmapType, x, y, z int32, s uint16) {
	h := c.hm[t]
	first := h[z*16+x]
	if y <= first-2 {
		return
	}
	pred := hmPreds[t]
	if pred[s] {
		if y >= first {
			h[z*16+x] = y + 1
		}
		return
	}
	if first-1 == y {
		for i := y - 1; i >= MinY; i-- {
			if pred[c.States[idx(x, i, z)]] {
				h[z*16+x] = i + 1
				return
			}
		}
		h[z*16+x] = MinY
	}
}

// put は LevelChunkSection.setBlockState(空気でない数も保つ)。
func (c *Chunk) put(x, y, z int32, s uint16) {
	i := idx(x, y, z)
	sec := i >> 12
	old := c.States[i]
	if blockstate.States[old].Air {
		if !blockstate.States[s].Air {
			c.nonAir[sec]++
		}
	} else if blockstate.States[s].Air {
		c.nonAir[sec]--
	}
	c.States[i] = s
}

// setBlockState は ProtoChunk.setBlockState(status が terrain 以降): ブロックを置き、FINAL の高さ地図を更新し、無ければ作る。
func (c *Chunk) setBlockState(x, y, z int32, s uint16) {
	c.put(x, y, z, s)
	var missing [numHeightmaps]bool
	any := false
	for _, t := range finalHeightmaps {
		if c.hm[t] == nil {
			missing[t] = true
			any = true
		} else {
			c.updateHM(t, x, y, z, s)
		}
	}
	if any {
		for _, t := range finalHeightmaps {
			if missing[t] {
				c.prime(t)
			}
		}
	}
}

// World は装飾の対象のチャンク群。
type World struct {
	src    Source
	chunks map[[2]int32]*Chunk
	sea    int
	bes    map[[3]int32]map[string]any
}

func NewWorld(src Source) *World {
	return &World{src: src, chunks: map[[2]int32]*Chunk{}, sea: SeaLevel}
}

// Chunk は(彫りまで終えた)チャンクを返す。なければ Source から作る。
func (w *World) Chunk(cx, cz int32) *Chunk {
	k := [2]int32{cx, cz}
	c := w.chunks[k]
	if c == nil {
		c = NewChunk(cx, cz, w.src.Terrain(cx, cz))
		w.chunks[k] = c
	}
	return c
}

// Region は WorldGenRegion(中心チャンクと書き込み半径 1)。
type Region struct {
	w      *World
	CX, CZ int32
	seed   int64
	// 取り込んだ 3×3
	local [3][3]*Chunk
}

const writeRadius = 1

func (w *World) Region(cx, cz int32) *Region {
	r := &Region{w: w, CX: cx, CZ: cz, seed: w.src.Seed()}
	for dx := int32(-1); dx <= 1; dx++ {
		for dz := int32(-1); dz <= 1; dz++ {
			r.local[dx+1][dz+1] = w.Chunk(cx+dx, cz+dz)
		}
	}
	return r
}

func abs32(a int32) int32 {
	if a < 0 {
		return -a
	}
	return a
}

// chunkAt は WorldGenRegion.getChunk(cx, cz)(依存の外側は空のチャンク、さらに外はバニラが例外にする)。
func (r *Region) chunkAt(cx, cz int32) *Chunk {
	dx, dz := cx-r.CX, cz-r.CZ
	d := max(abs32(dx), abs32(dz))
	if d <= 1 {
		return r.local[dx+1][dz+1]
	}
	if d <= 8 {
		return emptyChunk(cx, cz)
	}
	panic("feature: 世代中に取れない距離のチャンクを要求した")
}

func isOutside(y int32) bool { return y < MinY || y > MaxY }

// State は WorldGenRegion.getBlockState。ビルド高さの外は void_air。
func (r *Region) State(x, y, z int32) uint16 {
	if isOutside(y) {
		return voidAirID
	}
	return r.chunkAt(x>>4, z>>4).State(x&15, y, z&15)
}

// CanWrite は WorldGenRegion.ensureCanWrite(書き込み半径の内側か)。
func (r *Region) CanWrite(x, z int32) bool {
	return abs32(r.CX-x>>4) <= writeRadius && abs32(r.CZ-z>>4) <= writeRadius
}

var (
	postOnce  sync.Once
	postAbove []bool // BlockBehaviour.Properties.postProcess(postProcessAbove): マグマ・ソウルサンド(上の水を後処理で泡の柱にする)
)

// SetBlock は WorldGenRegion.setBlock(フラグ 3 相当。書き込める範囲だけ。高さ地図を更新し、後処理の印を付ける)。
func (r *Region) SetBlock(x, y, z int32, s uint16) bool {
	return r.setBlock(x, y, z, s, true)
}

// SetBlockQuiet は WorldGenRegion.setBlock にフラグ 16 を付けた書き方(後処理の印を付けない。構造物のテンプレートが使う)。
func (r *Region) SetBlockQuiet(x, y, z int32, s uint16) bool {
	return r.setBlock(x, y, z, s, false)
}

func (r *Region) setBlock(x, y, z int32, s uint16, mark bool) bool {
	if !r.CanWrite(x, z) {
		return false
	}
	if isOutside(y) {
		return true // ProtoChunk.setBlockState は void_air を返すだけで何もしない(WorldGenRegion.setBlock は true)
	}
	c := r.chunkAt(x>>4, z>>4)
	if c.nonAir[idx(x&15, y, z&15)>>12] == 0 && blockstate.States[s].Block == "minecraft:air" {
		return true // 空気だけの区画に空気を置く(ProtoChunk.setBlockState の早期 return)
	}
	c.setBlockState(x&15, y, z&15, s)
	if mark {
		postOnce.Do(func() {
			postAbove = make([]bool, len(blockstate.States))
			for i := range blockstate.States {
				b := blockstate.States[i].Block
				postAbove[i] = b == "minecraft:magma_block" || b == "minecraft:soul_sand"
			}
		})
		if postAbove[s] && y+1 <= MaxY {
			// getPostProcessPos = 真上(その位置のチャンクに印を付ける)
			t := r.chunkAt(x>>4, z>>4)
			t.Post = append(t.Post, int32(idx(x&15, y+1, z&15)))
		}
	}
	return true
}

// SetBlockRaw は LevelChunkSection.setBlockState を直接呼ぶ書き方(OreFeature など)。高さ地図は更新されない。
func (r *Region) SetBlockRaw(x, y, z int32, s uint16) {
	r.chunkAt(x>>4, z>>4).put(x&15, y, z&15, s)
}

// Height は WorldGenRegion.getHeight(type, x, z)(最初の空きの y)。
func (r *Region) Height(t HeightmapType, x, z int32) int32 {
	return r.chunkAt(x>>4, z>>4).firstAvailable(t, x&15, z&15)
}

// Biome は BiomeManager.getBiome(x, y, z)(シード由来の揺らぎ付きのズーム)。
func (r *Region) Biome(x, y, z int32) string {
	qx, qy, qz := surface.ZoomQuart(r.seed, x, y, z)
	return r.w.noiseBiome(qx, qy, qz)
}

func (w *World) noiseBiome(qx, qy, qz int32) string {
	return w.src.NoiseBiome(qx, qy, qz)
}

func (r *Region) Seed() int64 { return r.seed }

// Heightmap は現在の高さ地図(最初の空きの y、z*16+x の並び)。まだ作られていなければ ok=false。
func (c *Chunk) Heightmap(t HeightmapType) (h [256]int32, ok bool) {
	if c.hm[t] == nil {
		return h, false
	}
	return *c.hm[t], true
}

// HeightmapName は Heightmap.Types の名前。
func (t HeightmapType) String() string {
	return [...]string{"WORLD_SURFACE_WG", "WORLD_SURFACE", "OCEAN_FLOOR_WG", "OCEAN_FLOOR", "MOTION_BLOCKING", "MOTION_BLOCKING_NO_LEAVES"}[t]
}

// NumHeightmaps は高さ地図の種類の数。
const NumHeightmaps = int(numHeightmaps)

// Has は(彫りまで終えた)チャンクを持っているか。
func (w *World) Has(cx, cz int32) bool { return w.chunks[[2]int32{cx, cz}] != nil }

// Provide は外で用意した彫りまで終えたチャンクを入れる(Source.Terrain を呼ばずに済むように)。既にあれば何もしない。
func (w *World) Provide(cx, cz int32, states []uint16) {
	k := [2]int32{cx, cz}
	if w.chunks[k] == nil {
		w.chunks[k] = NewChunk(cx, cz, states)
	}
}

// Drop はもう要らなくなったチャンクを捨てる。
func (w *World) Drop(cx, cz int32) { delete(w.chunks, [2]int32{cx, cz}) }

// SetBlockEntity は地物が置いたブロックエンティティ(スポナー・チェスト・蜂の巣など)の保存データ。
// d には id を入れる。x・y・z は World.BlockEntities が補う。
func (r *Region) SetBlockEntity(x, y, z int32, d map[string]any) {
	if !r.CanWrite(x, z) || isOutside(y) {
		return
	}
	if r.w.bes == nil {
		r.w.bes = map[[3]int32]map[string]any{}
	}
	r.w.bes[[3]int32{x, y, z}] = d
}

// BlockEntity は地物・構造物が置いたブロックエンティティの保存データ(なければ nil)。
func (r *Region) BlockEntity(x, y, z int32) map[string]any {
	return r.w.bes[[3]int32{x, y, z}]
}

// BlockEntities はチャンク (cx, cz) の地物が置いたブロックエンティティ(バニラの block_entities の 1 件ずつ。id・x・y・z を含む)。
// 置いた後でブロックが変わった位置は含めない。
func (w *World) BlockEntities(cx, cz int32) map[[3]int32]map[string]any {
	out := map[[3]int32]map[string]any{}
	c := w.chunks[[2]int32{cx, cz}]
	for k, d := range w.bes {
		if k[0]>>4 != cx || k[2]>>4 != cz {
			continue
		}
		delete(w.bes, k) // 取り出したら渡し済み(チャンクの確定後に 1 度だけ呼ぶ)
		if c != nil {
			s := c.State(k[0]&15, k[1], k[2]&15)
			if blockstate.BlockEntityType(s) == "" {
				continue
			}
		}
		m := map[string]any{"x": k[0], "y": k[1], "z": k[2]}
		for kk, v := range d {
			m[kk] = v
		}
		out[k] = m
	}
	return out
}
