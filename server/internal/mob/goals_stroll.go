package mob

// RandomStrollGoal は ai.goal.RandomStrollGoal。
type RandomStrollGoal struct {
	GoalBase
	m                         *Mob
	wantedX, wantedY, wantedZ float64
	speed                     float64
	interval                  int
	forceTrigger              bool
	checkNoActionTime         bool
	// getPosition は派生クラスが差し替える(WaterAvoiding など)。
	getPosition func() (Vec3, bool)
}

// NewRandomStrollGoal は RandomStrollGoal(mob, speed, 120, true)。
func NewRandomStrollGoal(m *Mob, speed float64) *RandomStrollGoal {
	g := &RandomStrollGoal{GoalBase: GoalBase{FlagMove}, m: m, speed: speed, interval: 120, checkNoActionTime: true}
	g.getPosition = g.basePosition
	return g
}

func (g *RandomStrollGoal) basePosition() (Vec3, bool) { return g.m.DefaultRandomPosGet(10, 7) }

func (g *RandomStrollGoal) CanUse() bool {
	if !g.forceTrigger {
		if g.checkNoActionTime && g.m.NoActionTime >= 100 {
			return false
		}
		if g.m.nextInt(reducedTickDelay(g.interval)) != 0 {
			return false
		}
	}
	p, ok := g.getPosition()
	if !ok {
		return false
	}
	g.wantedX, g.wantedY, g.wantedZ = p.X, p.Y, p.Z
	g.forceTrigger = false
	return true
}

func (g *RandomStrollGoal) CanContinueToUse() bool { return !g.m.Nav.IsDone() }
func (g *RandomStrollGoal) Start() {
	g.m.Nav.MoveToPos(g.wantedX, g.wantedY, g.wantedZ, g.speed)
}
func (g *RandomStrollGoal) Stop() { g.m.Nav.Stop() }

// Trigger は RandomStrollGoal.trigger。
func (g *RandomStrollGoal) Trigger()          { g.forceTrigger = true }
func (g *RandomStrollGoal) SetInterval(n int) { g.interval = n }

// reducedTickDelay は Goal.reducedTickDelay(positiveCeilDiv(n, 2))。
func reducedTickDelay(n int) int { return -floorDiv(-n, 2) }

// NewWaterAvoidingRandomStrollGoal は WaterAvoidingRandomStrollGoal(mob, speed, probability)。
func NewWaterAvoidingRandomStrollGoal(m *Mob, speed float64, probability float32) *RandomStrollGoal {
	g := NewRandomStrollGoal(m, speed)
	g.getPosition = func() (Vec3, bool) {
		if m.IsInWater() {
			if p, ok := m.LandRandomPosGet(15, 7); ok {
				return p, true
			}
			return g.basePosition()
		}
		if m.nextFloat() >= probability {
			return m.LandRandomPosGet(10, 7)
		}
		return g.basePosition()
	}
	return g
}

// PanicGoal は ai.goal.PanicGoal。
type PanicGoal struct {
	GoalBase
	m                *Mob
	speed            float64
	posX, posY, posZ float64
	isRunning        bool
}

func NewPanicGoal(m *Mob, speed float64) *PanicGoal {
	return &PanicGoal{GoalBase: GoalBase{FlagMove}, m: m, speed: speed}
}

// lastDamageSource は LivingEntity.getLastDamageSource()(40 tick 以内のものだけ)。
func (m *Mob) lastDamageSource() (string, bool) {
	if m.LastDamageSource == "" || m.W.GameTime()-m.LastDamageStamp > 40 {
		return "", false
	}
	return m.LastDamageSource, true
}

// shouldPanic は PanicGoal.shouldPanic(DamageTypeTags.PANIC_CAUSES)。
func (g *PanicGoal) shouldPanic() bool {
	t, ok := g.m.lastDamageSource()
	return ok && inTag("damage_type", "panic_causes", t)
}

func (g *PanicGoal) CanUse() bool {
	if !g.shouldPanic() {
		return false
	}
	// 要確認: モブに「燃えている」状態がまだないので isOnFire は常に偽(水探しは未実装)。
	p, ok := g.m.DefaultRandomPosGet(5, 4)
	if !ok {
		return false
	}
	g.posX, g.posY, g.posZ = p.X, p.Y, p.Z
	return true
}

func (g *PanicGoal) CanContinueToUse() bool { return !g.m.Nav.IsDone() }
func (g *PanicGoal) Start() {
	g.m.Nav.MoveToPos(g.posX, g.posY, g.posZ, g.speed)
	g.isRunning = true
}
func (g *PanicGoal) Stop()           { g.isRunning = false }
func (g *PanicGoal) IsRunning() bool { return g.isRunning }
