package fluid

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/ticks"
)

// World は液体が読み書きするワールド。Set は更新の通知をしない生の書き込み。
type World interface {
	Get(x, y, z int) uint16
	Set(x, y, z int, v uint16)
}

// Loaded を実装していれば、読み込まれていないチャンクの液体ティックは先送りする。
type Loaded interface {
	IsLoaded(cx, cz int) bool
}

// Rules はゲームルールと次元の設定。
type Rules struct {
	WaterSourceConversion bool // 既定 true: 水源が2つ以上の隣で増える
	LavaSourceConversion  bool // 既定 false
	FastLava              bool // ネザーの溶岩(10 tick ごと、dropOff 1、探索距離 4)
}

// DefaultRules はオーバーワールドの既定値。
func DefaultRules() Rules { return Rules{WaterSourceConversion: true} }

// Stats は動作の統計。
type Stats struct {
	Ticks      int64 // 処理した液体ティック
	Changes    int64 // ブロックの置き換え
	LastTicks  int   // 直近の Tick で処理した数
	LastChange int
}

// Engine は液体の計算。ワールドと、予約された液体ティックを持つ。
type Engine struct {
	W     World
	Rules Rules
	Now   int64 // ゲーム時間(Tick のたびに 1 進む)
	Stats Stats

	// OnSet は、ブロックが置き換わるたびに呼ばれる(クライアントへの送信などに使う)。
	OnSet func(x, y, z int, old, new uint16)
	// OnBlockTick は、形の更新でブロック自身のティックの予約が要るとき(葉の距離・サトウキビの崩れなど)に呼ばれる。
	OnBlockTick func(x, y, z, delay int)
	// MaxPerTick は 1 tick に処理する液体ティックの上限(バニラは 65536)。
	MaxPerTick int

	// Ticks は予約された液体ティック(LevelTicks<Fluid>)。Counter はブロックのティックの列と共有する通し番号。
	Ticks   *ticks.Queue[ftype]
	Counter *ticks.Counter

	// 近隣更新の列(バニラの CollectingNeighborUpdater と同じ、入れ子の更新は後回しにして深さ優先で進める)
	ucount int
	ustack []nupdate
	uadded []nupdate
}

// New はエンジンを作る。
func New(w World) *Engine {
	c := &ticks.Counter{}
	return &Engine{W: w, Rules: DefaultRules(), MaxPerTick: 65536, Counter: c, Ticks: ticks.New[ftype](c)}
}

// Pending は予約されている液体ティックの数。
func (e *Engine) Pending() int { return e.Ticks.Count() }

func inRange(y int) bool { return y >= chunk.MinY && y < chunk.MinY+chunk.Height }

// get は範囲外を void_air として返す(バニラと同じ)。
func (e *Engine) get(x, y, z int) uint16 {
	if !inRange(y) {
		return idVoidAir
	}
	return e.W.Get(x, y, z)
}

func (e *Engine) fluidAt(x, y, z int) FState { return fluidOf[e.get(x, y, z)] }

// tickDelay は液体ごとの予約までの間隔。
func (e *Engine) tickDelay(k Kind) int {
	if k == Lava {
		if e.Rules.FastLava {
			return 10
		}
		return 30
	}
	return 5
}

func (e *Engine) dropOff(k Kind) int {
	if k == Lava && !e.Rules.FastLava {
		return 2
	}
	return 1
}

func (e *Engine) slopeFindDistance(k Kind) int {
	if k == Lava && !e.Rules.FastLava {
		return 2
	}
	return 4
}

func (e *Engine) canConvertToSource(k Kind) bool {
	if k == Lava {
		return e.Rules.LavaSourceConversion
	}
	return e.Rules.WaterSourceConversion
}

// schedule は液体ティックを予約する。同じ位置・同じ種類がもう予約されていれば何もしない(バニラと同じ)。
func (e *Engine) schedule(x, y, z int, t ftype, delay int) {
	e.Ticks.Schedule(x, y, z, t, e.Now, delay, ticks.Normal)
}

// Tick は 1 tick 進めて、時刻の来た液体ティックを DRAIN_ORDER で処理する(LevelTicks.tick)。
func (e *Engine) Tick() {
	e.Now++
	ld, _ := e.W.(Loaded)
	var ok func(x, z int) bool
	if ld != nil {
		ok = func(x, z int) bool { return ld.IsLoaded(x>>4, z>>4) }
	}
	changes0 := e.Stats.Changes
	n := e.Ticks.Run(e.Now, e.MaxPerTick, ok, func(x, y, z int, t ftype) { e.tickFluid(x, y, z, t) })
	e.Stats.Ticks += int64(n)
	e.Stats.LastTicks = n
	e.Stats.LastChange = int(e.Stats.Changes - changes0)
}

// tickFluid は ServerLevel.tickFluid:その位置の液体の種類が予約と同じときだけ処理する。
func (e *Engine) tickFluid(x, y, z int, t ftype) {
	id := e.get(x, y, z)
	f := fluidOf[id]
	if f.Empty() || f.ftype() != t {
		return
	}
	e.flowTick(x, y, z, id, f)
}

// --- ブロックの置き換えと更新の通知 ---

const (
	flagNeighbors = 1 // 近隣更新(neighborChanged)を出す
	flagClients   = 2
	flagNoShape   = 16 // 形の更新(updateShape)を出さない
)

// SetBlock は Level.setBlock(flags=3) と同じ:置き換えて、隣のブロックに知らせる。プレイヤーの設置・破壊用。
func (e *Engine) SetBlock(x, y, z int, id uint16) bool {
	return e.setBlock(x, y, z, id, flagNeighbors|flagClients)
}

// SetBlockCommand は /setblock と同じ順番(flags=2 で置き、そのあと近隣更新)。答え合わせ用。
// BlockInput.place は置く前に Block.updateFromNeighbourShapes を通す。水を含むブロック
// (SimpleWaterloggedBlock)はその updateShape で液体ティックを予約するので、ここで同じ予約をする。
// 形そのもの(壁の柱・葉の距離など)の更新は placement の担当。
func (e *Engine) SetBlockCommand(x, y, z int, id uint16) bool {
	if f := fluidOf[id]; !isLiquid[id] && f.Kind != None && inRange(y) && e.W.Get(x, y, z) != id {
		e.schedule(x, y, z, f.ftype(), e.tickDelay(f.Kind))
	}
	if !e.setBlock(x, y, z, id, flagClients) {
		return false
	}
	e.updateNeighborsAt(x, y, z)
	return true
}

// Destroy はブロックを壊す:液体を含むブロックなら液体が残る(Level.destroyBlock)。
func (e *Engine) Destroy(x, y, z int) {
	f := e.fluidAt(x, y, z)
	e.setBlock(x, y, z, LegacyBlock(f), flagNeighbors|flagClients)
}

func (e *Engine) setBlock(x, y, z int, id uint16, flags int) bool {
	if !inRange(y) {
		return false
	}
	old := e.W.Get(x, y, z)
	if old == id {
		return false
	}
	e.W.Set(x, y, z, id)
	e.Stats.Changes++
	if e.OnSet != nil {
		e.OnSet(x, y, z, old, id)
	}
	e.onPlace(x, y, z, id)
	if e.W.Get(x, y, z) != id { // 置いたあとの処理でさらに置き換わった(溶岩の反応など)
		return true
	}
	if flags&flagNeighbors != 0 {
		e.updateNeighborsAt(x, y, z)
	}
	if flags&flagNoShape == 0 {
		e.updateShapes(x, y, z, id)
	}
	return true
}

// onPlace は LiquidBlock.onPlace:溶岩の反応が起きなければ、自分の液体ティックを予約する。
func (e *Engine) onPlace(x, y, z int, id uint16) {
	if !isLiquid[id] {
		return
	}
	if e.shouldSpreadLiquid(x, y, z) {
		f := fluidOf[id]
		e.schedule(x, y, z, f.ftype(), e.tickDelay(f.Kind))
	}
}

// 近隣更新の並び(バニラの NeighborUpdater.UPDATE_ORDER:西・東・下・上・北・南)
var neighborOrder = [6]int{West, East, Down, Up, North, South}

// 形の更新の並び(UPDATE_SHAPE_ORDER:西・東・北・南・下・上)
var shapeOrder = [6]int{West, East, North, South, Down, Up}

type nupdate interface {
	// runNext は1つ進める。まだ続きがあれば true。
	runNext(e *Engine) bool
}

type multiUpdate struct {
	x, y, z int
	i       int
}

func (m *multiUpdate) runNext(e *Engine) bool {
	if m.i >= len(neighborOrder) {
		return false
	}
	d := neighborOrder[m.i]
	m.i++
	nx, ny, nz := m.x+off[d][0], m.y+off[d][1], m.z+off[d][2]
	e.neighborChanged(nx, ny, nz)
	return m.i < len(neighborOrder)
}

type shapeUpdate struct {
	x, y, z int    // 受け取る側
	dir     int    // 受け取る側から見た、変わったブロックの向き
	nid     uint16 // 変わったブロック(の新しい状態)
}

func (s *shapeUpdate) runNext(e *Engine) bool {
	e.updateShapeAt(s.x, s.y, s.z, s.dir, s.nid)
	return false
}

func (e *Engine) addAndRun(u nupdate) {
	running := e.ucount > 0
	e.ucount++
	if running {
		e.uadded = append(e.uadded, u)
		return
	}
	e.ustack = append(e.ustack, u)
	e.runUpdates()
}

func (e *Engine) runUpdates() {
	for len(e.ustack) > 0 || len(e.uadded) > 0 {
		for i := len(e.uadded) - 1; i >= 0; i-- {
			e.ustack = append(e.ustack, e.uadded[i])
		}
		e.uadded = e.uadded[:0]
		top := e.ustack[len(e.ustack)-1]
		for len(e.uadded) == 0 {
			if !top.runNext(e) {
				e.ustack = e.ustack[:len(e.ustack)-1]
				break
			}
		}
	}
	e.ucount = 0
}

func (e *Engine) updateNeighborsAt(x, y, z int) {
	e.addAndRun(&multiUpdate{x: x, y: y, z: z})
}

func (e *Engine) updateShapes(x, y, z int, id uint16) {
	for _, d := range shapeOrder {
		e.addAndRun(&shapeUpdate{x + off[d][0], y + off[d][1], z + off[d][2], d ^ 1, id})
	}
}

// neighborChanged は隣のブロックが変わったとき、(x,y,z) のブロックが受ける通知。液体ブロックだけが反応する。
func (e *Engine) neighborChanged(x, y, z int) {
	if !inRange(y) {
		return
	}
	id := e.W.Get(x, y, z)
	if !isLiquid[id] {
		return
	}
	if e.shouldSpreadLiquid(x, y, z) {
		f := fluidOf[id]
		e.schedule(x, y, z, f.ftype(), e.tickDelay(f.Kind))
	}
}

// updateShapeAt は、(x,y,z) のブロックが、dir の向きの隣(変わったブロック nid)から受ける形の更新(Block.updateShape)。
// 液体ブロックは、自分か相手が水源なら液体ティックを予約する。それ以外は placement の updateShape に任せる
// (つながり・支えを失って壊れる・水張りの液体ティックの予約など)。形が変われば置き換え、さらにそのまわりに知らせる。
func (e *Engine) updateShapeAt(x, y, z, dir int, nid uint16) {
	if !inRange(y) {
		return
	}
	id := e.W.Get(x, y, z)
	f := fluidOf[id]
	if isLiquid[id] {
		if f.Source || fluidOf[nid].Source {
			e.schedule(x, y, z, f.ftype(), e.tickDelay(f.Kind))
		}
		return
	}
	r := placement.UpdateShape(e.W, [3]int{x, y, z}, dir)
	if r.FluidTick {
		e.schedule(x, y, z, mkType(Water, true), e.tickDelay(Water))
	}
	if r.BlockTick > 0 && e.OnBlockTick != nil {
		e.OnBlockTick(x, y, z, r.BlockTick)
	}
	if r.State != id {
		e.setBlock(x, y, z, r.State, flagNeighbors|flagClients)
	}
}

// shouldSpreadLiquid は LiquidBlock.shouldSpreadLiquid:溶岩が水(または青氷+ソウルソイル)に触れると固まる。
// 固まったら false(その場でブロックを置き換えている)。
func (e *Engine) shouldSpreadLiquid(x, y, z int) bool {
	id := e.W.Get(x, y, z)
	if fluidOf[id].Kind != Lava {
		return true
	}
	soulSoil := e.get(x, y-1, z) == idSoulSoil
	// バニラは DOWN, SOUTH, NORTH, EAST, WEST の反対側を見る(つまり上・北・南・西・東。真下の水では固まらない)
	for _, d := range [5]int{Up, North, South, West, East} {
		nx, ny, nz := x+off[d][0], y+off[d][1], z+off[d][2]
		if e.fluidAt(nx, ny, nz).Kind == Water {
			to := idCobble
			if fluidOf[e.W.Get(x, y, z)].Source {
				to = idObsidian
			}
			e.setBlock(x, y, z, to, flagNeighbors|flagClients)
			return false
		}
		if soulSoil && e.get(nx, ny, nz) == idBlueIce {
			e.setBlock(x, y, z, idBasalt, flagNeighbors|flagClients)
			return false
		}
	}
	return true
}

// FillCommand は /fill と同じ順番:範囲を x→y→z の順に flags=2 で置き換え、そのあと置き換えたところの近隣更新を出す。答え合わせ用。
func (e *Engine) FillCommand(x1, y1, z1, x2, y2, z2 int, id uint16) {
	var changed [][3]int
	for z := z1; z <= z2; z++ {
		for y := y1; y <= y2; y++ {
			for x := x1; x <= x2; x++ {
				if e.setBlock(x, y, z, id, flagClients) {
					changed = append(changed, [3]int{x, y, z})
				}
			}
		}
	}
	for _, p := range changed {
		e.updateNeighborsAt(p[0], p[1], p[2])
	}
}
