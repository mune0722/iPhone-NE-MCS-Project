package fluid

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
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
	// OnBroken は、ティックなどで destroyBlock(drop=true) されたブロック(壊す前の状態)。ドロップを出すのに使う。
	OnBroken func(x, y, z int, old uint16)
	// OnFalling は、ブロックが落下するエンティティになるべき位置(FallingBlockEntity.fall)。
	OnFalling func(x, y, z int, state uint16)
	// OnBlockEvent は、ブロックイベント(ピストンの伸び縮みなど)が成功したときに呼ばれる(クライアントへ ClientboundBlockEventPacket を送るのに使う)。
	OnBlockEvent func(x, y, z int, block string, typ, data int)
	// OnMoving は、動くピストンのブロックエンティティができたときに呼ばれる(クライアントへ送るのに使う)。
	OnMoving func(m *placement.MovingPiston)
	// RandomTickSpeed は gamerule random_tick_speed。RandomChunks はランダムティックを受けるチャンク(プレイヤーの近くで読み込まれているもの)。
	// Light は (x,y,z) の空の光と明かりの光。SkyDarken は Level.getSkyDarken(夜や雨で暗くなる分)。無ければ光は 0。
	Light               func(x, y, z int) (sky, block int)
	SkyDarken           func() int
	RainingAt           func(x, y, z int) bool
	Raining             func() bool
	Difficulty          func() int
	TntExplodes         func() bool
	CanSpreadFireAround func(x, y, z int) bool
	// OnPrimeTnt は火で TNT が点いた位置(ブロックはもう置き換わっている)。
	OnPrimeTnt func(x, y, z int)
	// OnLevelEvent は Level.levelEvent(type, pos, data)(クライアントへ送る音や粒子)。
	OnLevelEvent func(typ int32, x, y, z int, data int32)
	// OnSound は Level.playSound(null, pos, event, BLOCKS, volume, pitch)。ClockTicks は overworld の時計の ticks。
	OnSound    func(name string, x, y, z int, volume, pitch float32)
	ClockTicks func() int64
	// OnDispense は DispenserBlock.dispenseFrom(ディスペンサー・ドロッパー)。
	OnDispense func(x, y, z int)
	// OnGrowTree は SaplingBlock.advanceTree の TreeGrower.growTree(木を置く。失敗したら苗木のまま)。
	OnGrowTree      func(x, y, z int, state uint16)
	RandomTickSpeed int
	RandomChunks    func() [][2]int
	randValue       int32 // Level.randValue(getBlockRandomPos の LCG)
	// MaxPerTick は 1 tick に処理する液体ティックの上限(バニラは 65536)。
	MaxPerTick int

	// Ticks は予約された液体ティック(LevelTicks<Fluid>)。Counter はブロックのティックの列と共有する通し番号。
	Ticks   *ticks.Queue[ftype]
	Blocks  *ticks.Queue[string] // 予約されたブロックティック(LevelTicks<Block>)。キーはブロック名
	Counter *ticks.Counter
	Level   placement.LevelState // トーチの履歴など、レベルごとの状態
	cmp     map[[3]int]int       // コンパレーターのブロックエンティティの出力
	events  []placement.BlockEvent
	evset   map[placement.BlockEvent]bool
}

// New はエンジンを作る。
func New(w World) *Engine {
	c := &ticks.Counter{}
	return &Engine{W: w, Rules: DefaultRules(), MaxPerTick: 65536, cmp: map[[3]int]int{}, evset: map[placement.BlockEvent]bool{}, Counter: c, Ticks: ticks.New[ftype](c), Blocks: ticks.New[string](c)}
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

// Tick は 1 tick 進めて、時刻の来たブロックティック、そのあと液体ティックを DRAIN_ORDER で処理する(ServerLevel.tick)。
func (e *Engine) Tick() {
	e.Now++
	e.Level.Now = e.Now
	ld, _ := e.W.(Loaded)
	var ok func(x, z int) bool
	if ld != nil {
		ok = func(x, z int) bool { return ld.IsLoaded(x>>4, z>>4) }
	}
	changes0 := e.Stats.Changes
	e.Level.Handling = true
	e.Blocks.Run(e.Now, e.MaxPerTick, ok, func(x, y, z int, b string) { e.tickBlock(x, y, z, b) })
	n := e.Ticks.Run(e.Now, e.MaxPerTick, ok, func(x, y, z int, t ftype) { e.tickFluid(x, y, z, t) })
	e.Stats.Ticks += int64(n)
	e.Stats.LastTicks = n
	e.randomTicks()
	e.runBlockEvents(ok)
	e.Level.Handling = false
	e.tickMoving()
	e.Stats.LastChange = int(e.Stats.Changes - changes0)
}

// randomTicks は ServerChunkCache.tickChunks → ServerLevel.tickChunk のランダムティック:
// チャンクの各セクションで randomTickSpeed 回、LCG で選んだ位置のブロックに randomTick。
func (e *Engine) randomTicks() {
	if e.RandomTickSpeed <= 0 || e.RandomChunks == nil {
		return
	}
	for _, c := range e.RandomChunks() {
		for sy := chunk.MinY; sy < chunk.MinY+chunk.Height; sy += 16 {
			for i := 0; i < e.RandomTickSpeed; i++ {
				// Level.getBlockRandomPos(x, y, z, 15)
				e.randValue = e.randValue*3 + 1013904223
				r := e.randValue >> 2
				x, z, y := c[0]*16+int(r&15), c[1]*16+int((r>>8)&15), sy+int((r>>16)&15)
				if !blockstate.States[e.W.Get(x, y, z)].RandomTick {
					continue
				}
				o := e.ops()
				o.RandomTick([3]int{x, y, z})
				e.apply(o.Result())
			}
		}
	}
}

// runBlockEvents は ServerLevel.runBlockEvents:積まれた順に処理する(処理中に積まれたものも同じ回で)。読み込まれていないチャンクのものは残す。
func (e *Engine) runBlockEvents(ok func(x, z int) bool) {
	var keep []placement.BlockEvent
	for len(e.events) > 0 {
		ev := e.events[0]
		e.events = e.events[1:]
		delete(e.evset, ev)
		if ok != nil && !ok(ev.Pos[0]>>4, ev.Pos[2]>>4) {
			keep = append(keep, ev)
			continue
		}
		o := e.ops()
		success := o.TriggerEvent(ev)
		e.apply(o.Result())
		if success && e.OnBlockEvent != nil {
			e.OnBlockEvent(ev.Pos[0], ev.Pos[1], ev.Pos[2], ev.Block, ev.Type, ev.Data)
		}
	}
	for _, ev := range keep {
		e.addEvent(ev)
	}
}

func (e *Engine) addEvent(ev placement.BlockEvent) {
	if !e.evset[ev] {
		e.evset[ev] = true
		e.events = append(e.events, ev)
	}
}

// tickMoving は、動くピストンのブロックエンティティのティック(登録順。このティックのうちに作られたものは次から)。
func (e *Engine) tickMoving() {
	list := append([]*placement.MovingPiston(nil), e.Level.Order...)
	for _, m := range list {
		if m.Removed() {
			continue
		}
		o := e.ops()
		o.TickMoving(m)
		e.apply(o.Result())
	}
	out := e.Level.Order[:0]
	for _, m := range e.Level.Order {
		if !m.Removed() {
			out = append(out, m)
		}
	}
	e.Level.Order = out
}

// tickBlock は ServerLevel.tickBlock:その位置のブロックが予約と同じときだけ処理する。
func (e *Engine) tickBlock(x, y, z int, block string) {
	o := e.ops()
	o.Tick([3]int{x, y, z}, block)
	e.apply(o.Result())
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
	old := e.get(x, y, z)
	e.setBlock(x, y, z, LegacyBlock(f), flagNeighbors|flagClients)
	o := e.ops()
	o.Destroyed([3]int{x, y, z}, old) // Block.destroy(動くピストンの根元のピストンを消す)
	e.apply(o.Result())
}

// view は placement に見せるワールド(予約済みのブロックティックも教える)。
type view struct{ e *Engine }

func (v view) Get(x, y, z int) uint16 { return v.e.get(x, y, z) }

// RawBrightness は LevelReader.getRawBrightness(pos, amount) = max(明かりの光, 空の光 − amount)。
func (v view) RawBrightness(x, y, z, amount int) int {
	if v.e.Light == nil {
		return 0
	}
	sky, blk := v.e.Light(x, y, z)
	return max(blk, sky-amount)
}

// BlockBrightness は Level.getBrightness(LightLayer.BLOCK, pos)。
func (v view) BlockBrightness(x, y, z int) int {
	if v.e.Light == nil {
		return 0
	}
	_, b := v.e.Light(x, y, z)
	return b
}

// Raining は Level.isRaining。
func (v view) Raining() bool { return v.e.Raining != nil && v.e.Raining() }

// TntExplodes はゲームルール tnt_explodes(なければ真)。
func (v view) TntExplodes() bool { return v.e.TntExplodes == nil || v.e.TntExplodes() }

// Difficulty は Level.getDifficulty().getId()。
func (v view) Difficulty() int {
	if v.e.Difficulty == nil {
		return 0
	}
	return v.e.Difficulty()
}

// CanSpreadFireAround は ServerLevel.canSpreadFireAround。
func (v view) CanSpreadFireAround(x, y, z int) bool {
	return v.e.CanSpreadFireAround == nil || v.e.CanSpreadFireAround(x, y, z)
}

// RainingAt は Level.isRainingAt。
func (v view) RainingAt(x, y, z int) bool { return v.e.RainingAt != nil && v.e.RainingAt(x, y, z) }

// ClockTicks は overworld の時計の ticks。
func (v view) ClockTicks() int64 {
	if v.e.ClockTicks == nil {
		return 0
	}
	return v.e.ClockTicks()
}

// SkyDarken は Level.getSkyDarken。
func (v view) SkyDarken() int {
	if v.e.SkyDarken == nil {
		return 0
	}
	return v.e.SkyDarken()
}

// LevelState は placement がピストンのブロックエンティティなどを引くための、レベルごとの状態。
func (v view) LevelState() *placement.LevelState { return &v.e.Level }
func (v view) HasBlockTick(x, y, z int, block string) bool {
	return v.e.Blocks.Has(x, y, z, block)
}
func (v view) WillTickThisTick(x, y, z int, block string) bool {
	return v.e.Blocks.WillTickThisTick(x, y, z, block)
}

// ComparatorOutput は ComparatorBlockEntity.outputSignal。
func (v view) ComparatorOutput(x, y, z int) int { return v.e.cmp[[3]int{x, y, z}] }

// AnalogOutput・ItemFrameAnalog:ブロックエンティティやエンティティの中身から決まるアナログ出力(World が実装していればそちらへ)。
func (v view) AnalogOutput(x, y, z int, block string) int {
	if bw, ok := v.e.W.(placement.BlockEntityWorld); ok {
		return bw.AnalogOutput(x, y, z, block)
	}
	return 0
}
func (v view) ItemFrameAnalog(x, y, z, dir int) (int, bool) {
	if bw, ok := v.e.W.(placement.BlockEntityWorld); ok {
		return bw.ItemFrameAnalog(x, y, z, dir)
	}
	return 0, false
}

// PlateSignal・ArrowOnButton:エンティティの問い合わせ(World が EntityWorld を実装していればそちらへ)。
func (v view) PlateSignal(x, y, z int, block string) int {
	if ew, ok := v.e.W.(placement.EntityWorld); ok {
		return ew.PlateSignal(x, y, z, block)
	}
	return 0
}
func (v view) ArrowOnButton(x, y, z int) bool {
	if ew, ok := v.e.W.(placement.EntityWorld); ok {
		return ew.ArrowOnButton(x, y, z)
	}
	return false
}

// View は placement に渡すワールド(予約済みのブロックティックも教える)。
func (e *Engine) View() placement.World { return view{e} }

// UpdateNeighbourForOutputSignal は、容器の中身が変わったときなどに、隣のコンパレーターに知らせる。
func (e *Engine) UpdateNeighbourForOutputSignal(x, y, z int) {
	o := e.ops()
	o.UpdateNeighbourForOutputSignal([3]int{x, y, z})
	e.apply(o.Result())
}

// Use は pos のブロックを(アイテムなしで)使う。使えるブロックなら true で、結果を反映する。
func (e *Engine) Use(x, y, z, playerDir int) bool {
	o := e.ops()
	if !o.Use([3]int{x, y, z}, playerDir) {
		return false
	}
	e.apply(o.Result())
	return true
}

func (e *Engine) ops() *placement.Ops { return placement.NewOps(view{e}, &e.Level) }

// apply は Ops の結果をワールドに書き、予約を列に積む。
func (e *Engine) apply(r placement.Result) bool {
	changed := false
	for _, c := range r.Changes {
		if !inRange(c.Y) {
			continue
		}
		old := e.W.Get(c.X, c.Y, c.Z)
		if old == c.State {
			continue
		}
		e.W.Set(c.X, c.Y, c.Z, c.State)
		if bn := placement.BlockName(old); bn == "comparator" && placement.BlockName(c.State) != bn {
			delete(e.cmp, [3]int{c.X, c.Y, c.Z}) // ブロックエンティティも消える
		}
		e.Stats.Changes++
		changed = true
		if e.OnSet != nil {
			e.OnSet(c.X, c.Y, c.Z, old, c.State)
		}
	}
	for _, c := range r.Comparators {
		if placement.BlockName(e.W.Get(c.Pos[0], c.Pos[1], c.Pos[2])) == "comparator" {
			e.cmp[c.Pos] = c.Value
		}
	}
	for _, p := range r.FluidTicks { // 水を含むブロックの水(水源)
		e.schedule(p[0], p[1], p[2], mkType(Water, true), e.tickDelay(Water))
	}
	for _, t := range r.LiquidTicks {
		k := Water
		if t.Lava {
			k = Lava
		}
		e.schedule(t.Pos[0], t.Pos[1], t.Pos[2], mkType(k, t.Source), e.tickDelay(k))
	}
	for _, t := range r.BlockTicks {
		e.Blocks.Schedule(t.X, t.Y, t.Z, t.Block, e.Now, t.Delay, ticks.Priority(t.Priority))
	}
	for _, b := range r.Broken {
		if e.OnBroken != nil {
			e.OnBroken(b.Pos[0], b.Pos[1], b.Pos[2], b.State)
		}
	}
	for _, ev := range r.BlockEvents {
		e.addEvent(ev)
	}
	for _, m := range r.NewMoving {
		if e.OnMoving != nil && !m.Removed() {
			e.OnMoving(m)
		}
	}
	for _, p := range r.PrimedTnt {
		if e.OnPrimeTnt != nil {
			e.OnPrimeTnt(p[0], p[1], p[2])
		}
	}
	for _, g := range r.TreeGrows {
		if e.OnGrowTree != nil {
			e.OnGrowTree(g.Pos[0], g.Pos[1], g.Pos[2], g.State)
		}
	}
	for _, p := range r.Dispenses {
		if e.OnDispense != nil {
			e.OnDispense(p[0], p[1], p[2])
		}
	}
	for _, le := range r.LevelEvents {
		if e.OnLevelEvent != nil {
			e.OnLevelEvent(le.Type, le.Pos[0], le.Pos[1], le.Pos[2], le.Data)
		}
	}
	for _, so := range r.Sounds {
		if e.OnSound != nil {
			e.OnSound(so.Name, so.Pos[0], so.Pos[1], so.Pos[2], so.Volume, so.Pitch)
		}
	}
	for _, p := range r.Falling {
		if e.OnFalling != nil {
			e.OnFalling(p.Pos[0], p.Pos[1], p.Pos[2], p.State)
		}
	}
	return changed
}

// ApplyResult は placement.PlaceResult などの結果をそのまま反映する(近隣更新の連鎖は結果に含まれているので、もう一度は流さない)。
func (e *Engine) ApplyResult(r placement.Result) bool { return e.apply(r) }

func (e *Engine) setBlock(x, y, z int, id uint16, flags int) bool {
	if !inRange(y) {
		return false
	}
	if e.W.Get(x, y, z) == id {
		return false
	}
	o := e.ops()
	o.SetBlock([3]int{x, y, z}, id, flags)
	e.apply(o.Result())
	return true
}

// updateNeighborsAt は Level.updateNeighborsAt(pos, そこのブロック)。
func (e *Engine) updateNeighborsAt(x, y, z int) {
	o := e.ops()
	o.UpdateNeighborsAt([3]int{x, y, z})
	e.apply(o.Result())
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

// FallingLanded は落下ブロックの着地(FallingBlockEntity.tick):置けたら true(結果は反映済み)。
func (e *Engine) FallingLanded(x, y, z int, state uint16, convert bool) bool {
	o := e.ops()
	ok := o.FallingLanded([3]int{x, y, z}, state, convert)
	e.apply(o.Result())
	return ok
}

// FallOn は Block.fallOn(着地面 (x,y,z) の状態 s):ブロックへの作用(耕地・ウミガメの卵)は反映済みで、実体への作用を返す。
func (e *Engine) FallOn(x, y, z int, s uint16, ent placement.FallEntity, dist float64) placement.FallPlan {
	o := e.ops()
	plan := o.FallOn([3]int{x, y, z}, s, ent, dist)
	e.apply(o.Result())
	return plan
}

// ScheduleWaterTick は LevelAccessor.scheduleTick(pos, Fluids.WATER, 間隔):水を含むブロックにしたあとの水の予約(バケツなど)。
func (e *Engine) ScheduleWaterTick(x, y, z int) {
	e.schedule(x, y, z, mkType(Water, true), e.tickDelay(Water))
}

// FireStateAt は BaseFireBlock.getState(level, pos)。
func (e *Engine) FireStateAt(x, y, z int) uint16 { return e.ops().FireState([3]int{x, y, z}) }

// CanSurviveAt は BlockState.canSurvive(level, pos)。
func (e *Engine) CanSurviveAt(x, y, z int, id uint16) bool {
	return e.ops().CanSurvive([3]int{x, y, z}, id)
}
