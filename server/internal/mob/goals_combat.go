package mob

import "math"

// 敵対モブの目標・行動(MeleeAttackGoal・HurtByTargetGoal・NearestAttackableTargetGoal など)。26.3 の javap の通り。
// 標的はプレイヤーだけ(村人・鉄のゴーレム・カメの卵はまだない)。

// defaultAttackReach は Mob.DEFAULT_ATTACK_REACH(Math.sqrt(2.04F) - 0.6F)。
var defaultAttackReach = math.Sqrt(float64(float32(2.04))) - 0.6000000238418579

// TargetInfo は今の標的のプレイヤー。
func (m *Mob) TargetInfo() (PlayerInfo, bool) {
	if m.TargetPlayer == 0 {
		return PlayerInfo{}, false
	}
	return m.playerByID(m.TargetPlayer)
}

// HasTarget は Mob.getTarget() != null。
func (m *Mob) HasTarget() bool { return m.TargetPlayer != 0 }

// SetTarget は Mob.setTarget(プレイヤー)。
func (m *Mob) SetTarget(id int32) { m.TargetPlayer = id }

// SetAggressive は Mob.setAggressive(mob flags の 4)。
func (m *Mob) SetAggressive(v bool) { m.Aggressive = v }

// IsAggressive は Mob.isAggressive。
func (m *Mob) IsAggressive() bool { return m.Aggressive }

// FollowRangeValue は minecraft:follow_range の値(基準 + 生成時の増減)。
func (m *Mob) FollowRangeValue() float64 {
	b := m.T.FollowRange
	if b == 0 {
		b = 16
	}
	return b * (1 + m.FollowRangeBonus) * (1 + m.FollowRangeTotal)
}

// canAttackTarget は LivingEntity.canAttack(プレイヤー): 死んでおらず、観戦者・創造でない。
func canAttackPlayer(p PlayerInfo) bool { return p.Alive && !p.Spectator && !p.Creative }

// isWithinMeleeAttackRange は Mob.isWithinMeleeAttackRange(攻撃の箱が相手の当たり判定に重なる)。
func (m *Mob) isWithinMeleeAttackRange(p PlayerInfo) bool {
	r := defaultAttackReach
	return m.box.Inflate(r, 0, r).Intersects(p.Box)
}

// --- MeleeAttackGoal ---

// MeleeAttackGoal は ai.goal.MeleeAttackGoal(26.3)。Spider などが派生して差し替える。
type MeleeAttackGoal struct {
	GoalBase
	m                       *Mob
	speed                   float64
	followEvenIfNotSeen     bool
	pathedX, pathedY        float64
	pathedZ                 float64
	ticksUntilRecalc        int
	ticksUntilNextAttack    int
	attackInterval          int
	lastCanUseCheck         int64
	path                    *Path
	extraCanUse             func() bool
	extraContinue           func() bool
	onStart, onStop, onTick func()
	attackReachSqr          func(p PlayerInfo) float64 // nil なら isWithinMeleeAttackRange
}

// NewMeleeAttackGoal は MeleeAttackGoal(mob, speed, followingTargetEvenIfNotSeen)(攻撃間隔 20)。
func NewMeleeAttackGoal(m *Mob, speed float64, follow bool) *MeleeAttackGoal {
	return &MeleeAttackGoal{GoalBase: GoalBase{FlagMove | FlagLook}, m: m, speed: speed, followEvenIfNotSeen: follow, attackInterval: 20}
}

func (g *MeleeAttackGoal) RequiresUpdateEveryTick() bool { return true }

func (g *MeleeAttackGoal) CanUse() bool {
	now := g.m.W.GameTime()
	if now-g.lastCanUseCheck < 20 {
		return false
	}
	g.lastCanUseCheck = now
	t, ok := g.m.TargetInfo()
	if !ok || !t.Alive {
		return false
	}
	if g.extraCanUse != nil && !g.extraCanUse() {
		return false
	}
	g.path = g.m.Nav.CreatePathToEntity(Floor(t.X), Floor(t.Y), Floor(t.Z), 0)
	if g.path != nil {
		return true
	}
	return g.withinRange(t)
}

func (g *MeleeAttackGoal) withinRange(t PlayerInfo) bool {
	if g.attackReachSqr != nil {
		return g.m.DistanceToSqr(t.X, t.Y, t.Z) <= g.attackReachSqr(t)
	}
	return g.m.isWithinMeleeAttackRange(t)
}

func (g *MeleeAttackGoal) CanContinueToUse() bool {
	t, ok := g.m.TargetInfo()
	if !ok || !t.Alive {
		return false
	}
	if g.extraContinue != nil && !g.extraContinue() {
		return false
	}
	if !g.followEvenIfNotSeen {
		return !g.m.Nav.IsDone()
	}
	if !g.m.isWithinHome(containing(t.X, t.Y, t.Z)) {
		return false
	}
	return !(t.Spectator || t.Creative)
}

func (g *MeleeAttackGoal) Start() {
	g.m.Nav.MoveToPath(g.path, g.speed)
	g.m.SetAggressive(true)
	g.ticksUntilRecalc = 0
	g.ticksUntilNextAttack = 0
	if g.onStart != nil {
		g.onStart()
	}
}

func (g *MeleeAttackGoal) Stop() {
	if t, ok := g.m.TargetInfo(); ok && (t.Spectator || t.Creative) { // NO_CREATIVE_OR_SPECTATOR を通らなければ標的を外す
		g.m.SetTarget(0)
	} else if !ok {
		g.m.SetTarget(0)
	}
	g.m.SetAggressive(false)
	g.m.Nav.Stop()
	if g.onStop != nil {
		g.onStop()
	}
}

func (g *MeleeAttackGoal) Tick() {
	t, ok := g.m.TargetInfo()
	if !ok {
		return
	}
	g.m.Look.SetLookAtSpeed(t.X, t.EyeY, t.Z, 30, 30)
	if g.ticksUntilRecalc > 0 {
		g.ticksUntilRecalc--
	}
	if g.followEvenIfNotSeen || g.m.Sensing.HasLineOfSight(t.ID, t.X, t.EyeY, t.Z) {
		if g.ticksUntilRecalc <= 0 {
			if (g.pathedX == 0 && g.pathedY == 0 && g.pathedZ == 0) ||
				distSqr(t.X, t.Y, t.Z, g.pathedX, g.pathedY, g.pathedZ) >= 1.0 || g.m.nextFloat() < 0.05 {
				g.pathedX, g.pathedY, g.pathedZ = t.X, t.Y, t.Z
				g.ticksUntilRecalc = 4 + g.m.nextInt(7)
				d := g.m.DistanceToSqr(t.X, t.Y, t.Z)
				if d > 1024.0 {
					g.ticksUntilRecalc += 10
				} else if d > 256.0 {
					g.ticksUntilRecalc += 5
				}
				if !g.m.Nav.MoveToEntity(t.X, t.Y, t.Z, g.speed) {
					g.ticksUntilRecalc += 15
				}
				g.ticksUntilRecalc = adjustedTickDelay(g, g.ticksUntilRecalc)
			}
		}
	}
	if g.ticksUntilNextAttack > 0 {
		g.ticksUntilNextAttack--
	}
	g.checkAndPerformAttack(t)
	if g.onTick != nil {
		g.onTick()
	}
}

func distSqr(ax, ay, az, bx, by, bz float64) float64 {
	dx, dy, dz := ax-bx, ay-by, az-bz
	return dx*dx + dy*dy + dz*dz
}

// TicksUntilNextAttack・AttackInterval は ZombieAttackGoal が見る。
func (g *MeleeAttackGoal) TicksUntilNextAttack() int { return g.ticksUntilNextAttack }
func (g *MeleeAttackGoal) AttackInterval() int       { return g.attackInterval }

func (g *MeleeAttackGoal) checkAndPerformAttack(t PlayerInfo) {
	if g.ticksUntilNextAttack <= 0 && g.withinRange(t) && g.m.Sensing.HasLineOfSight(t.ID, t.X, t.EyeY, t.Z) {
		g.ticksUntilNextAttack = adjustedTickDelay(g, 20) // resetAttackCooldown
		g.m.SwingArm()
		g.m.doHurtTargetPlayer(t)
	}
}

// --- NearestAttackableTargetGoal(プレイヤー) ---

// NearestAttackableTargetGoal は NearestAttackableTargetGoal(mob, Player.class, mustSee)。
type NearestAttackableTargetGoal struct {
	GoalBase
	m              *Mob
	mustSee        bool
	randomInterval int
	cond           *TargetingConditions
	target         PlayerInfo
	has            bool
	unseenTicks    int
	extraCanUse    func() bool
}

func NewNearestAttackablePlayerGoal(m *Mob, mustSee bool) *NearestAttackableTargetGoal {
	c := &TargetingConditions{Range: m.FollowRangeValue(), CheckLineOfSight: true, TestInvisible: true, Combat: true}
	return &NearestAttackableTargetGoal{GoalBase: GoalBase{FlagTarget}, m: m, mustSee: mustSee, randomInterval: reducedTickDelay(10), cond: c}
}

func (g *NearestAttackableTargetGoal) CanUse() bool {
	if g.extraCanUse != nil && !g.extraCanUse() {
		return false
	}
	if g.randomInterval > 0 && g.m.nextInt(g.randomInterval) != 0 {
		return false
	}
	p, ok := g.m.NearestPlayer(g.cond, g.m.X, g.m.EyeY(), g.m.Z)
	g.target, g.has = p, ok
	return ok
}

func (g *NearestAttackableTargetGoal) Start() {
	g.m.SetTarget(g.target.ID)
	g.unseenTicks = 0
}

func (g *NearestAttackableTargetGoal) CanContinueToUse() bool {
	return targetCanContinue(g.m, g.mustSee, &g.unseenTicks, 60)
}

func (g *NearestAttackableTargetGoal) Stop() { g.m.SetTarget(0); g.has = false }

// targetCanContinue は TargetGoal.canContinueToUse。
func targetCanContinue(m *Mob, mustSee bool, unseen *int, memory int) bool {
	t, ok := m.TargetInfo()
	if !ok {
		return false
	}
	if !canAttackPlayer(t) {
		return false
	}
	fd := m.FollowRangeValue()
	if m.DistanceToSqr(t.X, t.Y, t.Z) > fd*fd {
		return false
	}
	if mustSee {
		if m.Sensing.HasLineOfSight(t.ID, t.X, t.EyeY, t.Z) {
			*unseen = 0
		} else {
			*unseen++
			if *unseen > reducedTickDelay(memory) {
				return false
			}
		}
	}
	m.SetTarget(t.ID)
	return true
}

// --- HurtByTargetGoal ---

// HurtByTargetGoal は HurtByTargetGoal(mob)(alert なら setAlertOthers: 同じ種類の仲間も標的にする)。
type HurtByTargetGoal struct {
	GoalBase
	m             *Mob
	alert         bool
	lastTimestamp int
	targetID      int32
	unseenTicks   int
	memory        int
}

func NewHurtByTargetGoal(m *Mob, alert bool) *HurtByTargetGoal {
	return &HurtByTargetGoal{GoalBase: GoalBase{FlagTarget}, m: m, alert: alert, memory: 60}
}

func (g *HurtByTargetGoal) CanUse() bool {
	ts := g.m.LastHurtByMobTimestamp
	if g.m.LastHurtByMobID == 0 || ts == g.lastTimestamp || g.m.TickCount-ts > 100 {
		return false
	}
	p, ok := g.m.playerByID(g.m.LastHurtByMobID)
	if !ok { // 標的になれるのはプレイヤーだけ
		return false
	}
	if !canAttackPlayer(p) {
		return false
	}
	g.targetID = p.ID
	return true
}

func (g *HurtByTargetGoal) Start() {
	g.m.SetTarget(g.targetID)
	g.lastTimestamp = g.m.LastHurtByMobTimestamp
	g.memory = 300
	g.unseenTicks = 0
	if g.alert {
		g.alertOthers()
	}
}

func (g *HurtByTargetGoal) CanContinueToUse() bool {
	return targetCanContinue(g.m, false, &g.unseenTicks, g.memory)
}
func (g *HurtByTargetGoal) Stop() { g.m.SetTarget(0) }

// alertOthers は HurtByTargetGoal.alertOthers(同じ種類で標的のない仲間に、同じ標的を持たせる)。
func (g *HurtByTargetGoal) alertOthers() {
	d := g.m.FollowRangeValue()
	b := AABB{g.m.X, g.m.Y, g.m.Z, g.m.X + 1, g.m.Y + 1, g.m.Z + 1}.Inflate(d, 10, d)
	for _, o := range g.m.mobsIn(b) {
		if o == g.m || o.T != g.m.T || o.HasTarget() {
			continue
		}
		o.SetTarget(g.targetID)
	}
}

// --- 日光を避ける(スケルトン) ---

// RestrictSunGoal は RestrictSunGoal(明るい間は日の当たる経路を避ける)。
type RestrictSunGoal struct {
	GoalBase
	m *Mob
}

func NewRestrictSunGoal(m *Mob) *RestrictSunGoal { return &RestrictSunGoal{m: m} }

func (g *RestrictSunGoal) CanUse() bool {
	e := g.m.env()
	return e != nil && e.IsBrightOutside() && g.m.Equip[5] == ""
}
func (g *RestrictSunGoal) CanContinueToUse() bool { return g.CanUse() }
func (g *RestrictSunGoal) Start()                 { g.m.Nav.SetAvoidSun(true) }
func (g *RestrictSunGoal) Stop()                  { g.m.Nav.SetAvoidSun(false) }

// FleeSunGoal は FleeSunGoal(燃えていて日の当たる所にいるとき、日陰へ逃げる)。
type FleeSunGoal struct {
	GoalBase
	m      *Mob
	speed  float64
	wx, wy float64
	wz     float64
}

func NewFleeSunGoal(m *Mob, speed float64) *FleeSunGoal {
	return &FleeSunGoal{GoalBase: GoalBase{FlagMove}, m: m, speed: speed}
}

func (g *FleeSunGoal) CanUse() bool {
	e := g.m.env()
	if g.m.HasTarget() || e == nil || !e.IsBrightOutside() || !g.m.IsOnFire() {
		return false
	}
	x, y, z := g.m.BlockPos()
	if !e.CanSeeSky(x, y, z) {
		return false
	}
	return g.m.Equip[5] == "" && g.setWantedPos()
}

func (g *FleeSunGoal) setWantedPos() bool {
	e := g.m.env()
	px, py, pz := g.m.BlockPos()
	for i := 0; i < 10; i++ {
		x, y, z := px+g.m.nextInt(20)-10, py+g.m.nextInt(6)-3, pz+g.m.nextInt(20)-10
		if !e.CanSeeSky(x, y, z) && g.m.WalkTargetValue(Pos3{x, y, z}) < 0 {
			g.wx, g.wy, g.wz = float64(x)+0.5, float64(y), float64(z)+0.5
			return true
		}
	}
	return false
}

func (g *FleeSunGoal) CanContinueToUse() bool { return !g.m.Nav.IsDone() }
func (g *FleeSunGoal) Start()                 { g.m.Nav.MoveToPos(g.wx, g.wy, g.wz, g.speed) }

// --- LeapAtTargetGoal(クモの飛びつき) ---

// LeapAtTargetGoal は LeapAtTargetGoal(mob, yd)。
type LeapAtTargetGoal struct {
	GoalBase
	m  *Mob
	yd float64
}

func NewLeapAtTargetGoal(m *Mob, yd float32) *LeapAtTargetGoal {
	return &LeapAtTargetGoal{GoalBase: GoalBase{FlagJump | FlagMove}, m: m, yd: float64(yd)}
}

func (g *LeapAtTargetGoal) CanUse() bool {
	t, ok := g.m.TargetInfo()
	if !ok {
		return false
	}
	d := g.m.DistanceToSqr(t.X, t.Y, t.Z)
	if d < 4.0 || d > 16.0 || !g.m.OnGround {
		return false
	}
	return g.m.nextInt(reducedTickDelay(5)) == 0
}
func (g *LeapAtTargetGoal) CanContinueToUse() bool { return !g.m.OnGround }
func (g *LeapAtTargetGoal) Start() {
	t, ok := g.m.TargetInfo()
	if !ok {
		return
	}
	d := Vec3{t.X - g.m.X, 0, t.Z - g.m.Z}
	if d.LengthSqr() > 1.0e-7 {
		d = d.Normalize().Scale(0.4).Add(Vec3{g.m.VX, g.m.VY, g.m.VZ}.Scale(0.2))
	}
	g.m.VX, g.m.VY, g.m.VZ = d.X, g.yd, d.Z
}

// --- SwellGoal(クリーパー) ---

// SwellGoal は Creeper の SwellGoal。
type SwellGoal struct {
	GoalBase
	m *Mob
}

func NewSwellGoal(m *Mob) *SwellGoal { return &SwellGoal{GoalBase: GoalBase{FlagMove}, m: m} }

func (g *SwellGoal) k() *CreeperData { return g.m.Kind.(*CreeperData) }

func (g *SwellGoal) CanUse() bool {
	t, ok := g.m.TargetInfo()
	return g.k().Dir > 0 || (ok && g.m.DistanceToSqr(t.X, t.Y, t.Z) < 9.0)
}
func (g *SwellGoal) CanContinueToUse() bool        { return g.CanUse() }
func (g *SwellGoal) Start()                        { g.m.Nav.Stop() }
func (g *SwellGoal) Stop()                         { g.k().Dir = -1 }
func (g *SwellGoal) RequiresUpdateEveryTick() bool { return true }
func (g *SwellGoal) Tick() {
	t, ok := g.m.TargetInfo()
	k := g.k()
	switch {
	case !ok:
		k.Dir = -1
	case g.m.DistanceToSqr(t.X, t.Y, t.Z) > 49.0:
		k.Dir = -1
	case !g.m.Sensing.HasLineOfSight(t.ID, t.X, t.EyeY, t.Z):
		k.Dir = -1
	default:
		k.Dir = 1
	}
}

// --- RangedBowAttackGoal(スケルトン) ---

// RangedBowAttackGoal は RangedBowAttackGoal(mob, speed, attackIntervalMin, attackRadius)。
type RangedBowAttackGoal struct {
	GoalBase
	m                 *Mob
	speed             float64
	attackIntervalMin int
	attackRadiusSqr   float32
	attackTime        int
	seeTime           int
	strafingClockwise bool
	strafingBackwards bool
	strafingTime      int
}

func NewRangedBowAttackGoal(m *Mob, speed float64, interval int, radius float32) *RangedBowAttackGoal {
	return &RangedBowAttackGoal{GoalBase: GoalBase{FlagMove | FlagLook}, m: m, speed: speed, attackIntervalMin: interval,
		attackRadiusSqr: radius * radius, attackTime: -1, strafingTime: -1}
}

func (g *RangedBowAttackGoal) holdingBow() bool { return g.m.Equip[0] == "minecraft:bow" }

func (g *RangedBowAttackGoal) CanUse() bool {
	if !g.m.HasTarget() {
		return false
	}
	return g.holdingBow()
}
func (g *RangedBowAttackGoal) CanContinueToUse() bool {
	return (g.CanUse() || !g.m.Nav.IsDone()) && g.holdingBow()
}
func (g *RangedBowAttackGoal) RequiresUpdateEveryTick() bool { return true }
func (g *RangedBowAttackGoal) Start()                        { g.m.SetAggressive(true) }
func (g *RangedBowAttackGoal) Stop() {
	g.m.SetAggressive(false)
	g.seeTime = 0
	g.attackTime = -1
	g.m.UsingItem, g.m.TicksUsingItem = false, 0
}

// bowPowerForTime は BowItem.getPowerForTime。
func bowPowerForTime(i int) float32 {
	f := float32(i) / 20.0
	f = (f*f + f*2.0) / 3.0
	if f > 1 {
		f = 1
	}
	return f
}

func (g *RangedBowAttackGoal) Tick() {
	t, ok := g.m.TargetInfo()
	if !ok {
		return
	}
	d := g.m.DistanceToSqr(t.X, t.Y, t.Z)
	canSee := g.m.Sensing.HasLineOfSight(t.ID, t.X, t.EyeY, t.Z)
	if canSee != (g.seeTime > 0) {
		g.seeTime = 0
	}
	if canSee {
		g.seeTime++
	} else {
		g.seeTime--
	}
	if d <= float64(g.attackRadiusSqr) && g.seeTime >= 20 {
		g.m.Nav.Stop()
		g.strafingTime++
	} else {
		g.m.Nav.MoveToEntity(t.X, t.Y, t.Z, g.speed)
		g.strafingTime = -1
	}
	if g.strafingTime >= 20 {
		if g.m.nextFloat() < 0.3 {
			g.strafingClockwise = !g.strafingClockwise
		}
		if g.m.nextFloat() < 0.3 {
			g.strafingBackwards = !g.strafingBackwards
		}
		g.strafingTime = 0
	}
	if g.strafingTime > -1 {
		if d > float64(g.attackRadiusSqr*0.75) {
			g.strafingBackwards = false
		} else if d < float64(g.attackRadiusSqr*0.25) {
			g.strafingBackwards = true
		}
		fwd, right := float32(0.5), float32(-0.5)
		if g.strafingBackwards {
			fwd = -0.5
		}
		if g.strafingClockwise {
			right = 0.5
		}
		g.m.Move.Strafe(fwd, right)
		g.m.LookAtEntity(t.X, t.EyeY, t.Z, 30, 30) // Mob.lookAt(entity, 30, 30)
	} else {
		g.m.Look.SetLookAtSpeed(t.X, t.EyeY, t.Z, 30, 30)
	}
	if g.m.UsingItem {
		if !canSee && g.seeTime < -60 {
			g.m.UsingItem, g.m.TicksUsingItem = false, 0
		} else if canSee {
			i := g.m.TicksUsingItem
			if i >= 20 {
				g.m.UsingItem, g.m.TicksUsingItem = false, 0
				if c := g.m.combat(); c != nil {
					c.ShootArrow(g.m, t, bowPowerForTime(i))
				}
				g.attackTime = g.attackIntervalMin
			}
		}
	} else {
		g.attackTime--
		if g.attackTime <= 0 && g.seeTime >= -60 {
			g.m.UsingItem, g.m.TicksUsingItem = true, 0
		}
	}
}

// LookAtEntity は Mob.lookAt(entity, xRotSpeed, yRotSpeed)(体ごと向く)。
func (m *Mob) LookAtEntity(x, eyeY, z float64, xSpeed, ySpeed float32) {
	dx, dz := x-m.X, z-m.Z
	dy := eyeY - m.EyeY()
	d := math.Sqrt(dx*dx + dz*dz)
	m.Pitch = m.Move.rotlerp(m.Pitch, float32(-(Atan2(dy, d) * 57.2957763671875)), xSpeed)
	m.Yaw = m.Move.rotlerp(m.Yaw, float32(Atan2(dz, dx)*57.2957763671875)-90.0, ySpeed)
}
