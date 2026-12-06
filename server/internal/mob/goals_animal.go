package mob

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// --- BreedGoal ---

// BreedGoal は ai.goal.BreedGoal(同じ種類の相手と繁殖する)。
type BreedGoal struct {
	GoalBase
	m       *Mob
	partner *Mob
	loveT   int
	speed   float64
	cond    *TargetingConditions
}

func NewBreedGoal(m *Mob, speed float64) *BreedGoal {
	c := ForNonCombat()
	c.Range = 8.0
	c.CheckLineOfSight = false // ignoreLineOfSight
	return &BreedGoal{GoalBase: GoalBase{FlagMove | FlagLook}, m: m, speed: speed, cond: c}
}

func (g *BreedGoal) CanUse() bool {
	if !g.m.IsInLove() {
		return false
	}
	g.partner = g.freePartner()
	return g.partner != nil
}

func (g *BreedGoal) CanContinueToUse() bool {
	p := g.partner
	return p.IsAlive() && p.IsInLove() && g.loveT < 60 && !p.IsPanicking()
}

func (g *BreedGoal) Stop() { g.partner = nil; g.loveT = 0 }

func (g *BreedGoal) Tick() {
	p := g.partner
	g.m.Look.SetLookAtSpeed(p.X, p.EyeY(), p.Z, 10.0, float32(g.m.MaxHeadXRot()))
	g.m.Nav.MoveToEntity(p.X, p.Y, p.Z, g.speed)
	g.loveT++
	if g.loveT >= adjustedTickDelay(g, 60) && g.m.DistanceToSqr(p.X, p.Y, p.Z) < 9.0 {
		g.m.SpawnChildFromBreeding(p)
	}
}

// freePartner は BreedGoal.getFreePartner(8 マス以内で一番近い、交配できる相手)。
func (g *BreedGoal) freePartner() *Mob {
	m := g.m
	var best *Mob
	bd := 1.7976931348623157e308
	for _, o := range m.mobsIn(m.Box().Inflate(8.0, 8.0, 8.0)) {
		if o.T != m.T || !g.cond.TestMob(m, o) {
			continue
		}
		if m.CanMate(o) && !o.IsPanicking() {
			if d := m.DistanceToSqr(o.X, o.Y, o.Z); d < bd {
				best, bd = o, d
			}
		}
	}
	return best
}

// --- FollowParentGoal ---

// FollowParentGoal は ai.goal.FollowParentGoal(子どもが親について行く)。
type FollowParentGoal struct {
	GoalBase
	m       *Mob
	parent  *Mob
	speed   float64
	recalcT int
}

func NewFollowParentGoal(m *Mob, speed float64) *FollowParentGoal {
	return &FollowParentGoal{m: m, speed: speed}
}

func (g *FollowParentGoal) CanUse() bool {
	m := g.m
	if m.Age >= 0 {
		return false
	}
	var best *Mob
	bd := 1.7976931348623157e308
	for _, o := range m.mobsIn(m.Box().Inflate(8.0, 4.0, 8.0)) {
		if o.T != m.T || o.Age < 0 {
			continue
		}
		d := m.DistanceToSqr(o.X, o.Y, o.Z)
		if d > bd {
			continue
		}
		bd = d
		best = o
	}
	if best == nil || bd < 9.0 {
		return false
	}
	g.parent = best
	return true
}

func (g *FollowParentGoal) CanContinueToUse() bool {
	if g.m.Age >= 0 || !g.parent.IsAlive() {
		return false
	}
	d := g.m.DistanceToSqr(g.parent.X, g.parent.Y, g.parent.Z)
	return !(d < 9.0 || d > 256.0)
}

func (g *FollowParentGoal) Start() { g.recalcT = 0 }
func (g *FollowParentGoal) Stop()  { g.parent = nil }
func (g *FollowParentGoal) Tick() {
	g.recalcT--
	if g.recalcT > 0 {
		return
	}
	g.recalcT = adjustedTickDelay(g, 10)
	g.m.Nav.MoveToEntity(g.parent.X, g.parent.Y, g.parent.Z, g.speed)
}

// --- TemptGoal ---

// TemptGoal は ai.goal.TemptGoal(餌を持ったプレイヤーについて行く)。
type TemptGoal struct {
	GoalBase
	m                        *Mob
	speed                    float64
	items                    func(item string) bool
	canScare                 bool
	stopDist                 float64
	cond                     *TargetingConditions
	player                   int32
	has                      bool
	calmDown                 int
	running                  bool
	px, py, pz, pRotX, pRotY float64
}

// NewTemptGoal は TemptGoal(mob, speed, items, canScare)(止まる距離 2.5)。
func NewTemptGoal(m *Mob, speed float64, items func(string) bool, canScare bool) *TemptGoal {
	g := &TemptGoal{GoalBase: GoalBase{FlagMove | FlagLook}, m: m, speed: speed, items: items, canScare: canScare, stopDist: 2.5}
	c := ForNonCombat()
	c.CheckLineOfSight = false // ignoreLineOfSight
	c.Selector = g.shouldFollow
	g.cond = c
	return g
}

func (g *TemptGoal) shouldFollow(p PlayerInfo) bool { return g.items(p.Main) || g.items(p.Off) }

// temptRange は TEMPT_RANGE(Animal の既定 10)。
func (m *Mob) temptRange() float64 { return 10.0 }

func (g *TemptGoal) cur() (PlayerInfo, bool) {
	if !g.has {
		return PlayerInfo{}, false
	}
	return g.m.playerByID(g.player)
}

func (g *TemptGoal) CanUse() bool {
	if g.calmDown > 0 {
		g.calmDown--
		return false
	}
	g.cond.Range = g.m.temptRange()
	p, ok := g.m.NearestPlayer(g.cond, g.m.X, g.m.Y, g.m.Z)
	g.has = ok
	if ok {
		g.player = p.ID
	}
	return ok
}

func (g *TemptGoal) CanContinueToUse() bool {
	if g.canScare {
		p, ok := g.cur()
		if ok && g.m.DistanceToSqr(p.X, p.Y, p.Z) < 36.0 {
			dx, dy, dz := p.X-g.px, p.Y-g.py, p.Z-g.pz
			if dx*dx+dy*dy+dz*dz > 0.010000000000000002 {
				return false
			}
			if abs64(float64(p.XRot)-g.pRotX) > 5.0 || abs64(float64(p.YRot)-g.pRotY) > 5.0 {
				return false
			}
		} else if ok {
			g.px, g.py, g.pz = p.X, p.Y, p.Z
		}
		if ok {
			g.pRotX, g.pRotY = float64(p.XRot), float64(p.YRot)
		}
	}
	return g.CanUse()
}

func abs64(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func (g *TemptGoal) Start() {
	if p, ok := g.cur(); ok {
		g.px, g.py, g.pz = p.X, p.Y, p.Z
	}
	g.running = true
}

func (g *TemptGoal) Stop() {
	g.has = false
	g.m.Nav.Stop()
	g.calmDown = reducedTickDelay(100)
	g.running = false
}

func (g *TemptGoal) Tick() {
	p, ok := g.cur()
	if !ok {
		return
	}
	g.m.Look.SetLookAtSpeed(p.X, p.EyeY, p.Z, float32(g.m.MaxHeadYRot()+20), float32(g.m.MaxHeadXRot()))
	if g.m.DistanceToSqr(p.X, p.Y, p.Z) < g.stopDist*g.stopDist {
		g.m.Nav.Stop()
	} else {
		g.m.Nav.MoveToEntity(p.X, p.Y, p.Z, g.speed)
	}
}

func (g *TemptGoal) IsRunning() bool { return g.running }

// itemIn はアイテム名がタグに入っているか(空は入らない)。
func itemIn(tag string) func(string) bool {
	return func(name string) bool {
		return name != "" && inTag("item", tag, strings.TrimPrefix(name, "minecraft:"))
	}
}

// --- EatBlockGoal ---

// EatBlockGoal は ai.goal.EatBlockGoal(羊が草・シダを食べる)。
type EatBlockGoal struct {
	GoalBase
	m       *Mob
	eatTick int
}

func NewEatBlockGoal(m *Mob) *EatBlockGoal {
	return &EatBlockGoal{GoalBase: GoalBase{FlagMove | FlagLook | FlagJump}, m: m}
}

func (g *EatBlockGoal) edibleHere() bool {
	x, y, z := g.m.BlockPos()
	return inTag("block", "edible_for_sheep", st(g.m.W, x, y, z).Block)
}

func (g *EatBlockGoal) CanUse() bool {
	n := 1000
	if g.m.IsBaby() {
		n = 50
	}
	if g.m.nextInt(adjustedTickDelay(g, n)) != 0 {
		return false
	}
	if g.edibleHere() {
		return true
	}
	x, y, z := g.m.BlockPos()
	return st(g.m.W, x, y-1, z).Block == "minecraft:grass_block"
}

func (g *EatBlockGoal) Start() {
	g.eatTick = adjustedTickDelay(g, 40)
	if g.m.S != nil {
		g.m.S.EntityEvent(g.m, 10)
	}
	g.m.Nav.Stop()
}
func (g *EatBlockGoal) Stop()                  { g.eatTick = 0 }
func (g *EatBlockGoal) CanContinueToUse() bool { return g.eatTick > 0 }

// EatAnimationTick は EatBlockGoal.getEatAnimationTick。
func (g *EatBlockGoal) EatAnimationTick() int { return g.eatTick }

func (g *EatBlockGoal) Tick() {
	g.eatTick = max(0, g.eatTick-1)
	if g.eatTick != adjustedTickDelay(g, 4) {
		return
	}
	m := g.m
	x, y, z := m.BlockPos()
	ed, _ := m.W.(BlockEditor)
	if g.edibleHere() {
		if m.gameRule("mob_griefing", true) && ed != nil {
			ed.DestroyBlock(x, y, z, false)
		}
		m.ate()
	} else if st(m.W, x, y-1, z).Block == "minecraft:grass_block" {
		if m.gameRule("mob_griefing", true) && ed != nil {
			ed.LevelEvent(2001, x, y-1, z, int32(grassBlockStateID))
			ed.SetBlockState(x, y-1, z, uint16(dirtStateID))
		}
		m.ate()
	}
}

var (
	grassBlockStateID, _ = blockstate.ID("minecraft:grass_block", nil)
	dirtStateID, _       = blockstate.ID("minecraft:dirt", nil)
)
