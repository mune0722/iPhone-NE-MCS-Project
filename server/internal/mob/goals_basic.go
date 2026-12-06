package mob

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// adjustedTickDelay は Goal.adjustedTickDelay(毎 tick 動かない Goal は 1 tick おきなので、待ち時間を半分に切り上げる)。
func adjustedTickDelay(g Goal, n int) int {
	if g.RequiresUpdateEveryTick() {
		return n
	}
	return -floorDiv(-n, 2)
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// --- FloatGoal ---

// FloatGoal は ai.goal.FloatGoal(水に浮く)。
type FloatGoal struct {
	GoalBase
	m *Mob
}

func NewFloatGoal(m *Mob) *FloatGoal {
	m.Nav.SetCanFloat(true)
	return &FloatGoal{GoalBase{FlagJump}, m}
}

// isInFluidDeeperThan は Entity.isInFluidDeeperThan(height, 水)。
func (m *Mob) isInFluidDeeperThan(h float64) bool { return m.FluidHeightWater > h }

func (g *FloatGoal) CanUse() bool {
	return g.m.isInFluidDeeperThan(g.m.fluidJumpThreshold()) || g.m.IsInLava()
}
func (g *FloatGoal) CanContinueToUse() bool        { return g.CanUse() }
func (g *FloatGoal) RequiresUpdateEveryTick() bool { return true }
func (g *FloatGoal) Tick() {
	if g.m.nextFloat() < 0.8 {
		g.m.Jump.Jump()
	}
}

// --- RandomLookAroundGoal ---

// RandomLookAroundGoal は ai.goal.RandomLookAroundGoal。
type RandomLookAroundGoal struct {
	GoalBase
	m        *Mob
	relX     float64
	relZ     float64
	lookTime int
}

func NewRandomLookAroundGoal(m *Mob) *RandomLookAroundGoal {
	return &RandomLookAroundGoal{GoalBase: GoalBase{FlagMove | FlagLook}, m: m}
}

func (g *RandomLookAroundGoal) CanUse() bool                  { return g.m.nextFloat() < 0.02 }
func (g *RandomLookAroundGoal) CanContinueToUse() bool        { return g.lookTime >= 0 }
func (g *RandomLookAroundGoal) RequiresUpdateEveryTick() bool { return true }
func (g *RandomLookAroundGoal) Start() {
	d := 6.283185307179586 * g.m.R.NextDouble()
	g.relX = rng.StrictCos(d)
	g.relZ = rng.StrictSin(d)
	g.lookTime = 20 + g.m.nextInt(20)
}
func (g *RandomLookAroundGoal) Tick() {
	g.lookTime--
	g.m.Look.SetLookAt(g.m.X+g.relX, g.m.EyeY(), g.m.Z+g.relZ)
}

// --- LookAtPlayerGoal ---

// LookAtPlayerGoal は ai.goal.LookAtPlayerGoal(相手がプレイヤーのとき)。
type LookAtPlayerGoal struct {
	GoalBase
	m              *Mob
	lookAt         *PlayerInfo
	lookDistance   float32
	probability    float32
	onlyHorizontal bool
	lookTime       int
	cond           *TargetingConditions
}

// NewLookAtPlayerGoal は LookAtPlayerGoal(mob, Player.class, distance)(確率 0.02)。
func NewLookAtPlayerGoal(m *Mob, dist float32) *LookAtPlayerGoal {
	c := ForNonCombat()
	c.Range = float64(dist)
	c.NotRidingSelector = true
	return &LookAtPlayerGoal{GoalBase: GoalBase{FlagLook}, m: m, lookDistance: dist, probability: 0.02, cond: c}
}

func (g *LookAtPlayerGoal) CanUse() bool {
	if !(g.m.nextFloat() < g.probability) {
		return false
	}
	// 標的があっても、相手がプレイヤー型なら getNearestPlayer の結果(なければ null)で上書きされる
	if p, ok := g.m.NearestPlayer(g.cond, g.m.X, g.m.EyeY(), g.m.Z); ok {
		g.lookAt = &p
	} else {
		g.lookAt = nil
	}
	return g.lookAt != nil
}

func (g *LookAtPlayerGoal) CanContinueToUse() bool {
	if g.lookAt == nil || !g.lookAt.Alive {
		return false
	}
	if g.m.DistanceToSqr(g.lookAt.X, g.lookAt.Y, g.lookAt.Z) > float64(g.lookDistance*g.lookDistance) {
		return false
	}
	return g.lookTime > 0
}

func (g *LookAtPlayerGoal) Start() { g.lookTime = adjustedTickDelay(g, 40+g.m.nextInt(40)) }
func (g *LookAtPlayerGoal) Stop()  { g.lookAt = nil }
func (g *LookAtPlayerGoal) Tick() {
	if !g.lookAt.Alive {
		return
	}
	// プレイヤーの位置は取得時のもの。毎 tick 更新するため、サーバーが最新を渡す(下の Refresh)
	if p, ok := g.refresh(); ok {
		g.lookAt = &p
	}
	y := g.lookAt.EyeY
	if g.onlyHorizontal {
		y = g.m.EyeY()
	}
	g.m.Look.SetLookAt(g.lookAt.X, y, g.lookAt.Z)
	g.lookTime--
}

// refresh は同じ実体番号のプレイヤーの最新の情報(Entity は参照なので、位置が変われば追従する)。
func (g *LookAtPlayerGoal) refresh() (PlayerInfo, bool) {
	for _, p := range g.m.players() {
		if p.ID == g.lookAt.ID {
			return p, true
		}
	}
	return PlayerInfo{}, false
}
