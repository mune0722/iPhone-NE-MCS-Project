package placement

// Ops は、1 回の操作(setBlock・近隣更新)を、ワールドを書き換えずに実行して、結果(Result)を得るための入口。
// 液体やティックの処理が Level.setBlock と同じ連鎖(onPlace・neighborChanged・updateShape)を使うためのもの。

const (
	FlagNeighbors = flagUpdateNeighbors
	FlagClients   = flagUpdateClients
	FlagNoShape   = flagKnownShape
)

type Ops struct{ cx *ctx }

// Level はこの操作が使うレベルごとの状態(ブロックイベントの処理やピストンのブロックエンティティ用)。
func (o *Ops) Level() *LevelState { return o.cx.lvl() }

// NewOps は w の上で操作する Ops を作る。ls はティック処理でトーチの履歴などを使うときの、レベルの状態(無ければ nil)。
func NewOps(w World, ls *LevelState) *Ops {
	return &Ops{cx: &ctx{w: newOverlay(w), ls: ls}}
}

// Get はこれまでの操作を反映した状態。
func (o *Ops) Get(x, y, z int) uint16 { return o.cx.w.Get(x, y, z) }

// SetBlock は Level.setBlock(pos, s, flags)。変わらなければ false。
func (o *Ops) SetBlock(pos [3]int, s uint16, flags int) bool {
	return o.cx.setBlock(pos, s, flags, maxRecursion)
}

// UpdateNeighborsAt は Level.updateNeighborsAt(pos, block = pos のブロック)。
func (o *Ops) UpdateNeighborsAt(pos [3]int) {
	o.cx.updateNeighborsAt(pos, bname(o.cx.w.at(pos)))
}

// Tick は ServerLevel.tickBlock(pos, block)。
func (o *Ops) Tick(pos [3]int, block string) {
	s := o.cx.w.at(pos)
	if bname(s) != block {
		return
	}
	o.cx.blockTick(pos, s)
}

// Result はここまでの操作の結果。
func (o *Ops) Result() Result { return o.cx.result() }

// UpdateNeighbourForOutputSignal は Level.updateNeighbourForOutputSignal(pos, そこのブロック):
// 容器の中身が変わったときなど、隣のコンパレーターに知らせる。
func (o *Ops) UpdateNeighbourForOutputSignal(pos [3]int) {
	o.cx.updateNeighbourForOutputSignal(pos, bname(o.cx.w.at(pos)))
}

// FireState は BaseFireBlock.getState(level, pos)(土台が soul_fire_base_blocks なら魂の火、それ以外は FireBlock.getStateForPlacement)。
func (o *Ops) FireState(pos [3]int) uint16 { return o.cx.fireStateWithAge(pos, 0) }

// CanSurvive は BlockState.canSurvive(level, pos)。
func (o *Ops) CanSurvive(pos [3]int, s uint16) bool { return o.cx.canSurvive(s, pos) }
