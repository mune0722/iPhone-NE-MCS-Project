package mob

// PlayerInfo はモブから見たプレイヤー(必要な所だけ)。
type PlayerInfo struct {
	ID         int32
	X, Y, Z    float64
	EyeY       float64
	Alive      bool
	Spectator  bool
	Creative   bool
	Visibility float64 // LivingEntity.getVisibilityPercent(動物には、しゃがみ・透明・防具の割合だけが効く)
	// Holding は主手・副手のアイテム名(空なら ""。TemptGoal・繁殖・毛刈りが見る)。
	Main, Off  string
	XRot, YRot float32
	Box        AABB // 当たり判定(姿勢ごと)
}

// PlayerSource は World が実装すると、モブがプレイヤーを探せる(ServerLevel.players)。参加順。
type PlayerSource interface {
	Players() []PlayerInfo
}

func (m *Mob) players() []PlayerInfo {
	if ps, ok := m.W.(PlayerSource); ok {
		return ps.Players()
	}
	return nil
}

// TargetingConditions は ai.targeting.TargetingConditions(非戦闘。26.3 の test を javap で読んで合わせた)。
type TargetingConditions struct {
	Range             float64 // 負なら距離を見ない
	CheckLineOfSight  bool
	TestInvisible     bool
	Combat            bool // TargetingConditions.forCombat(攻撃できない相手・創造のプレイヤーは対象外)
	NotRidingSelector bool // EntitySelector.notRiding(mob)(今は乗り物がないので常に通る)
	// Selector は TargetingConditions.selector(canBeSeenByAnyone の次に見る)。
	Selector func(PlayerInfo) bool
}

// ForNonCombat は TargetingConditions.forNonCombat(range -1、視線あり、透明テストあり)。
func ForNonCombat() *TargetingConditions {
	return &TargetingConditions{Range: -1, CheckLineOfSight: true, TestInvisible: true}
}

// TestPlayer は TargetingConditions.test(level, mob, player)。
func (c *TargetingConditions) TestPlayer(m *Mob, p PlayerInfo) bool {
	if p.Spectator || !p.Alive { // canBeSeenByAnyone
		return false
	}
	if c.Combat && p.Creative { // canAttack → canBeSeenAsEnemy(無敵のプレイヤー)
		return false
	}
	if c.Selector != nil && !c.Selector(p) {
		return false
	}
	if c.Range > 0 {
		d := 1.0
		if c.TestInvisible {
			d = p.Visibility
		}
		e := c.Range * d
		if e < 2.0 {
			e = 2.0
		}
		if m.DistanceToSqr(p.X, p.Y, p.Z) > e*e {
			return false
		}
	}
	if c.CheckLineOfSight && !m.Sensing.HasLineOfSight(p.ID, p.X, p.EyeY, p.Z) {
		return false
	}
	return true
}

// NearestPlayer は ServerLevel.getNearestPlayer(conditions, mob, x, y, z)(同じ距離なら先に参加した人)。
func (m *Mob) NearestPlayer(c *TargetingConditions, x, y, z float64) (PlayerInfo, bool) {
	best := -1.0
	var out PlayerInfo
	found := false
	for _, p := range m.players() {
		if !c.TestPlayer(m, p) {
			continue
		}
		dx, dy, dz := p.X-x, p.Y-y, p.Z-z
		d := dx*dx + dy*dy + dz*dz
		if best == -1.0 || d < best {
			best = d
			out = p
			found = true
		}
	}
	return out, found
}

// TestMob は TargetingConditions.test(level, mob, 相手のモブ)(非戦闘。透明・視線は動物では常に通る)。
func (c *TargetingConditions) TestMob(m, o *Mob) bool {
	if m == o || !o.IsAlive() {
		return false
	}
	if c.Range > 0 {
		e := c.Range
		if e < 2.0 {
			e = 2.0
		}
		if m.DistanceToSqr(o.X, o.Y, o.Z) > e*e {
			return false
		}
	}
	if c.CheckLineOfSight && !m.Sensing.HasLineOfSight(o.ID, o.X, o.EyeY(), o.Z) {
		return false
	}
	return true
}

// playerByID は今の位置のプレイヤー。
func (m *Mob) playerByID(id int32) (PlayerInfo, bool) {
	for _, p := range m.players() {
		if p.ID == id {
			return p, true
		}
	}
	return PlayerInfo{}, false
}
