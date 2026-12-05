// Package level は無限ワールド。必要なチャンクを保存(Anvil)から読むか生成し、変更を保存する。
package level

import (
	"math"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/anvil"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
)

const Biome = "minecraft:plains"

type Level struct {
	Dir  string
	Seed int64

	mu    sync.Mutex
	cols  map[[2]int]*chunk.Column
	dirty map[SecKey]bool // 光を計算し直す区画

	Loaded, Generated int64 // 統計

	genOnce sync.Once
	gen     *gen.Generator
}

// Gen はバニラ準拠の生成器(初回にノイズ等を組み立てる)。
func (l *Level) Gen() *gen.Generator {
	l.genOnce.Do(func() { l.gen = gen.New(l.Seed) })
	return l.gen
}

func New(dir string, seed int64) *Level {
	return &Level{Dir: dir, Seed: seed, cols: map[[2]int]*chunk.Column{}, dirty: map[SecKey]bool{}}
}

// Column はチャンクを返す。メモリになければ保存から読み、なければ生成する。
func (l *Level) Column(cx, cz int) *chunk.Column {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.column(cx, cz)
}

func (l *Level) column(cx, cz int) *chunk.Column {
	k := [2]int{cx, cz}
	if c := l.cols[k]; c != nil {
		return c
	}
	var c *chunk.Column
	if l.Dir != "" {
		if root, err := anvil.ReadChunkNBT(l.Dir, cx, cz); err == nil && root != nil {
			if st, _ := root["Status"].(string); st == "minecraft:full" {
				if col, err := anvil.ToColumn(cx, cz, root); err == nil {
					c = col
					l.Loaded++
				}
			}
		}
	}
	if c == nil {
		c = l.generate(cx, cz)
		ComputeLight(c)
		c.Dirty = true
		l.Generated++
	}
	l.cols[k] = c
	l.markChunkDirty(cx, cz) // 境目の光を隣とつなぐ
	return c
}

// Adopt は作ってあるチャンクをそのまま入れる(答え合わせ用)。光は ComputeLight の値から計算し直す。
func (l *Level) Adopt(c *chunk.Column) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ComputeLight(c)
	l.cols[[2]int{c.X, c.Z}] = c
	l.markChunkDirty(c.X, c.Z)
}

// Peek はメモリにあるチャンクだけ返す(読み込み・生成はしない)。
func (l *Level) Peek(cx, cz int) *chunk.Column {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cols[[2]int{cx, cz}]
}

func (l *Level) Get(x, y, z int) uint16 {
	return l.Column(x>>4, z>>4).Get(x&15, y, z&15)
}

// Set はブロックを置き換え、周りの光を計算し直す印を付ける(光の計算は LightStep で)。
func (l *Level) Set(x, y, z int, v uint16) *chunk.Column {
	c := l.Column(x>>4, z>>4)
	l.mu.Lock()
	defer l.mu.Unlock()
	c.Set(x&15, y, z&15, v)
	l.resetLight(x, y, z)
	return c
}

// Count はメモリにあるチャンクの数。
func (l *Level) Count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.cols)
}

// Unload は keep が false のチャンクを保存してメモリから外す。
func (l *Level) Unload(keep func(cx, cz int) bool) error {
	l.mu.Lock()
	var drop []*chunk.Column
	for k, c := range l.cols {
		if !keep(k[0], k[1]) {
			drop = append(drop, c)
			delete(l.cols, k)
		}
	}
	l.mu.Unlock()
	return l.save(drop)
}

// SaveAll は変更のあるチャンクを全部保存する。
func (l *Level) SaveAll() (int, error) {
	l.mu.Lock()
	var list []*chunk.Column
	for _, c := range l.cols {
		if c.Dirty {
			list = append(list, c)
		}
	}
	l.mu.Unlock()
	return len(list), l.save(list)
}

func (l *Level) save(list []*chunk.Column) error {
	if l.Dir == "" {
		return nil
	}
	var dirty []*chunk.Column
	for _, c := range list {
		if c.Dirty {
			dirty = append(dirty, c)
		}
	}
	if len(dirty) == 0 {
		return nil
	}
	if err := anvil.WriteChunks(l.Dir, dirty, Biome); err != nil {
		return err
	}
	for _, c := range dirty {
		c.Dirty = false
	}
	return nil
}

// --- 暫定の地形生成(M2 でバニラ準拠に置き換える) ---

var (
	stBedrock   = mustID("minecraft:bedrock")
	stDeepslate = mustID("minecraft:deepslate")
	stStone     = mustID("minecraft:stone")
	stDirt      = mustID("minecraft:dirt")
	stGrass     = mustID("minecraft:grass_block")
	stSand      = mustID("minecraft:sand")
	stWater     = mustID("minecraft:water")
)

func mustID(name string) uint16 {
	id, ok := blockstate.ID(name, nil)
	if !ok {
		panic(name)
	}
	return uint16(id)
}

const SeaLevel = 62

func hash(seed int64, x, z int) float64 {
	h := uint64(seed) ^ uint64(x)*0x9E3779B97F4A7C15 ^ uint64(z)*0xC2B2AE3D27D4EB4F
	h ^= h >> 31
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 29
	return float64(h&0xFFFFFF) / float64(0xFFFFFF)
}

func valueNoise(seed int64, x, z float64) float64 {
	x0, z0 := math.Floor(x), math.Floor(z)
	fx, fz := x-x0, z-z0
	sx, sz := fx*fx*(3-2*fx), fz*fz*(3-2*fz)
	ix, iz := int(x0), int(z0)
	a := hash(seed, ix, iz)
	b := hash(seed, ix+1, iz)
	c := hash(seed, ix, iz+1)
	d := hash(seed, ix+1, iz+1)
	return (a*(1-sx)+b*sx)*(1-sz) + (c*(1-sx)+d*sx)*sz
}

// Height は (x,z) の地表の高さ。
func (l *Level) Height(x, z int) int {
	fx, fz := float64(x), float64(z)
	h := 0.0
	amp, freq := 1.0, 1.0/96
	for o := 0; o < 4; o++ {
		h += amp * (valueNoise(l.Seed+int64(o), fx*freq, fz*freq)*2 - 1)
		amp /= 2
		freq *= 2
	}
	return 64 + int(h*14)
}

func (l *Level) generate(cx, cz int) *chunk.Column {
	c := chunk.New(cx, cz)
	// バイオームはバニラと同じ(地形はまだ仮)
	bs := l.Gen().Biomes(cx, cz)
	for si := range bs {
		b := &[64]uint16{}
		for i, name := range bs[si] {
			b[i] = uint16(registry.BiomeID(name))
		}
		c.Biomes[si] = b
	}
	for lz := 0; lz < 16; lz++ {
		for lx := 0; lx < 16; lx++ {
			x, z := cx*16+lx, cz*16+lz
			h := l.Height(x, z)
			for y := chunk.MinY; y <= h; y++ {
				var v uint16
				switch {
				case y == chunk.MinY:
					v = stBedrock
				case y < 0:
					v = stDeepslate
				case y < h-3:
					v = stStone
				case h <= SeaLevel+1:
					v = stSand
				case y < h:
					v = stDirt
				default:
					v = stGrass
				}
				c.Set(lx, y, lz, v)
			}
			for y := h + 1; y <= SeaLevel; y++ {
				c.Set(lx, y, lz, stWater)
			}
		}
	}
	return c
}
