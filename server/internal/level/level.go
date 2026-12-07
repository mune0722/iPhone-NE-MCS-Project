// Package level は無限ワールド。必要なチャンクを保存(Anvil)から読むか生成し、変更を保存する。
package level

import (
	"runtime"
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

	workers chan *genWorker // 使い回す生成器
	pending map[[2]int]bool // 裏で読み込み・生成中
	jobs    chan [2]int     // 裏の作業の待ち行列
	jobOnce sync.Once

	spawnOnce      sync.Once
	spawnX, spawnZ int

	decoOnce sync.Once
	deco     *decorator

	fresh []Fresh // 新しくメモリへ入ったチャンク(サーバーがモブを読み込む・生成時スポーンをするため)
}

// Fresh は新しくメモリに入ったチャンク。Generated は今生成したもの(false なら保存から読んだ)。
type Fresh struct {
	CX, CZ    int
	Generated bool
}

// TakeFresh は新しく入ったチャンクの一覧を渡して空にする。
func (l *Level) TakeFresh() []Fresh {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.fresh
	l.fresh = nil
	return out
}

func New(dir string, seed int64) *Level {
	return &Level{Dir: dir, Seed: seed, cols: map[[2]int]*chunk.Column{}, dirty: map[SecKey]bool{},
		workers: make(chan *genWorker, 8), pending: map[[2]int]bool{}}
}

// GenWorkers は裏で生成する goroutine の数(iPhone は性能コア 2 つ)。
var GenWorkers = max(1, min(runtime.NumCPU()-1, 4))

// Request はチャンクを裏で用意する(読み込み or 生成)。もうあるか用意中なら何もしない。
// 用意できたものは Peek で取れる。
func (l *Level) Request(cx, cz int) {
	l.jobOnce.Do(func() {
		l.jobs = make(chan [2]int, 4096)
		for i := 0; i < GenWorkers; i++ {
			go l.jobLoop()
		}
	})
	k := [2]int{cx, cz}
	l.mu.Lock()
	if l.cols[k] != nil || l.pending[k] {
		l.mu.Unlock()
		return
	}
	l.pending[k] = true
	l.mu.Unlock()
	select {
	case l.jobs <- k:
	default:
		l.mu.Lock()
		delete(l.pending, k)
		l.mu.Unlock()
	}
}

func (l *Level) jobLoop() {
	for k := range l.jobs {
		c, loaded := l.load(k[0], k[1])
		if c == nil {
			c = l.generate(k[0], k[1])
			ComputeLight(c)
			c.Dirty = true
		}
		l.mu.Lock()
		delete(l.pending, k)
		if l.cols[k] == nil {
			l.cols[k] = c
			if loaded {
				l.Loaded++
			} else {
				l.Generated++
			}
			l.markChunkDirty(k[0], k[1])
			l.fresh = append(l.fresh, Fresh{k[0], k[1], !loaded})
		}
		l.mu.Unlock()
	}
}

// Pending は裏で用意中のチャンク数。
func (l *Level) Pending() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.pending)
}

// load は保存からチャンクを読む(なければ nil)。ロックの外で呼ぶ。
func (l *Level) load(cx, cz int) (*chunk.Column, bool) {
	if l.Dir == "" {
		return nil, false
	}
	root, err := anvil.ReadChunkNBT(l.Dir, cx, cz)
	if err != nil || root == nil {
		return nil, false
	}
	if st, _ := root["Status"].(string); st != "minecraft:full" {
		return nil, false
	}
	col, err := anvil.ToColumn(cx, cz, root)
	if err != nil {
		return nil, false
	}
	return col, true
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
	generated := false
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
		generated = true
	}
	l.cols[k] = c
	l.fresh = append(l.fresh, Fresh{cx, cz, generated})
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

// Columns はメモリにあるチャンクの一覧(その時点の写し)。
func (l *Level) Columns() []*chunk.Column {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]*chunk.Column, 0, len(l.cols))
	for _, c := range l.cols {
		out = append(out, c)
	}
	return out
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
	stLava      = mustID("minecraft:lava")
)

func mustID(name string) uint16 {
	id, ok := blockstate.ID(name, nil)
	if !ok {
		panic(name)
	}
	return uint16(id)
}

const SeaLevel = 62

// Height は (x, z) の一番上の空気でないブロックの y(なければ最下層-1)。チャンクがなければ読み込み・生成する。
func (l *Level) Height(x, z int) int {
	c := l.Column(x>>4, z>>4)
	for y := chunk.MinY + chunk.Height - 1; y >= chunk.MinY; y-- {
		if v := c.Get(x&15, y, z&15); !blockstate.States[v].Air {
			return y
		}
	}
	return chunk.MinY - 1
}

func (l *Level) generate(cx, cz int) *chunk.Column {
	w := l.worker()
	defer l.release(w)
	l.decoOnce.Do(func() { l.deco = newDecorator(l.Seed) })
	w.deco = l.deco
	w.gen.SetBeard(w.deco.beard) // 構造物の周りの地形の補正(Beardifier)
	return w.generate(cx, cz)
}

// genWorker は 1 つの goroutine 専用の生成器(内部にキャッシュを持つので並行には使わない)。
type genWorker struct {
	deco *decorator
	gen  *gen.Generator
}

func (l *Level) worker() *genWorker {
	select {
	case w := <-l.workers:
		return w
	default:
		return &genWorker{gen: gen.New(l.Seed)}
	}
}

func (l *Level) release(w *genWorker) {
	select {
	case l.workers <- w:
	default:
	}
}

// generate はバニラ準拠の noise 段階・地表・洞窟と峡谷の彫りとバイオームまで。地物・構造物はまだ。
func (w *genWorker) generate(cx, cz int) *chunk.Column {
	c := chunk.New(cx, cz)
	bs := w.gen.Biomes(cx, cz)
	for si := range bs {
		b := &[64]uint16{}
		for i, name := range bs[si] {
			b[i] = uint16(registry.BiomeID(name))
		}
		c.Biomes[si] = b
	}
	states, bes := w.deco.finish(w.gen, int32(cx), int32(cz)) // 地物まで
	c.Structures = w.deco.structs.ChunkNBT(int32(cx), int32(cz))
	for i, v := range states {
		if v == 0 {
			continue
		}
		x, z, y := i&15, (i>>4)&15, i>>8+chunk.MinY
		c.Set(x, y, z, v)
	}
	for k, d := range bes {
		c.SetBlockEntity(int(k[0]), int(k[1]), int(k[2]), d)
	}
	return c
}

// Spawn はワールドの出発点(バニラの getOrigin が選ぶチャンクの北西の角)。初回だけ計算する。
// TODO: 地表ができたら PlayerSpawnFinder.getSpawnPosInChunk でチャンク内の立てる場所を選ぶ。
func (l *Level) Spawn() (x, z int) {
	l.spawnOnce.Do(func() {
		ox, oz := gen.New(l.Seed).SpawnOrigin()
		l.spawnX, l.spawnZ = int(ox>>4)<<4, int(oz>>4)<<4
	})
	return l.spawnX, l.spawnZ
}

// LightAt は (x,y,z) の空の光と明かりの光(読み込まれていないチャンクは 0)。
func (l *Level) LightAt(x, y, z int) (sky, block int) {
	c := l.Peek(x>>4, z>>4)
	if c == nil || y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return 0, 0
	}
	si := (y - chunk.MinY) >> 4
	sec := c.Sections[si]
	if sec == nil {
		return 15, 0
	}
	a, b := sec.Light(x&15, y&15, z&15)
	return int(a), int(b)
}

var (
	biomeNamesOnce sync.Once
	biomeNames     map[uint16]string
)

// BiomeNameAt は (x,y,z) のバイオーム名(読み込まれていなければ ""。生成後の 4×4×4 の番号から引く)。
func (l *Level) BiomeNameAt(x, y, z int) string {
	c := l.Peek(x>>4, z>>4)
	if c == nil || y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return ""
	}
	b := c.Biomes[(y-chunk.MinY)>>4]
	if b == nil {
		return ""
	}
	biomeNamesOnce.Do(func() {
		biomeNames = map[uint16]string{}
		for n, id := range registry.Entries["minecraft:worldgen/biome"] {
			biomeNames[uint16(id)] = n
		}
	})
	return biomeNames[b[((y&15)>>2)<<4|((z&15)>>2)<<2|((x&15)>>2)]]
}

// MotionBlockingY は (x,z) の MOTION_BLOCKING の高さ(読み込まれていなければ MinY)。
func (l *Level) MotionBlockingY(x, z int) int {
	c := l.Peek(x>>4, z>>4)
	if c == nil {
		return chunk.MinY
	}
	return c.MotionBlockingY(x, z)
}
