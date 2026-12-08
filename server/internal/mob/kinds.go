package mob

// initKind は種類ごとの初期化(Animal のコンストラクタの通りにくさと、registerGoals)。
func (m *Mob) initKind() {
	if m.T.Cat == CatMonster {
		m.initHostile()
		return
	}
	if id, sid, vs, ss, ok := m.variantData(); ok {
		m.Data.Define(id, vs, idxOf(variantNames, "temperate"))
		def := int32(0) // 牛・鶏の既定の音の変種は classic(0)
		if m.T == Pig {
			def = idxOf(soundVariantNames["pig"], "classic")
		}
		m.Data.Define(sid, ss, def)
	}
	// Animal(Animal コンストラクタ)
	m.SetPathfindingMalus(PathFireInNeighbor, 16.0)
	m.SetPathfindingMalus(PathFire, -1.0)
	g := m.Goals
	switch m.T {
	case Pig:
		m.Data.Define(dataPigBoostTime, SerInt, int32(0))
		g.Add(0, NewFloatGoal(m))
		g.Add(1, NewPanicGoal(m, 1.25))
		g.Add(3, NewBreedGoal(m, 1.0))
		g.Add(4, NewTemptGoal(m, 1.2, func(s string) bool { return s == "minecraft:carrot_on_a_stick" }, false))
		g.Add(4, NewTemptGoal(m, 1.2, itemIn("pig_food"), false))
		g.Add(5, NewFollowParentGoal(m, 1.1))
		g.Add(6, NewWaterAvoidingRandomStrollGoal(m, 1.0, 0.001))
		g.Add(7, NewLookAtPlayerGoal(m, 6.0))
		g.Add(8, NewRandomLookAroundGoal(m))
	case Cow:
		g.Add(0, NewFloatGoal(m))
		g.Add(1, NewPanicGoal(m, 2.0))
		g.Add(2, NewBreedGoal(m, 1.0))
		g.Add(3, NewTemptGoal(m, 1.25, itemIn("cow_food"), false))
		g.Add(4, NewFollowParentGoal(m, 1.25))
		g.Add(5, NewWaterAvoidingRandomStrollGoal(m, 1.0, 0.001))
		g.Add(6, NewLookAtPlayerGoal(m, 6.0))
		g.Add(7, NewRandomLookAroundGoal(m))
	case Sheep:
		eat := NewEatBlockGoal(m) // コンストラクタの中で最初に作る
		m.Kind = &SheepData{Color: "white", Eat: eat}
		m.Data.Define(DataSheepWool, SerByte, int8(0))
		g.Add(0, NewFloatGoal(m))
		g.Add(1, NewPanicGoal(m, 1.25))
		g.Add(2, NewBreedGoal(m, 1.0))
		g.Add(3, NewTemptGoal(m, 1.1, itemIn("sheep_food"), false))
		g.Add(4, NewFollowParentGoal(m, 1.1))
		g.Add(5, eat)
		g.Add(6, NewWaterAvoidingRandomStrollGoal(m, 1.0, 0.001))
		g.Add(7, NewLookAtPlayerGoal(m, 6.0))
		g.Add(8, NewRandomLookAroundGoal(m))
	case Chicken:
		m.Kind = &ChickenData{EggTime: m.nextInt(6000) + 6000, Variant: "temperate"}
		m.SetPathfindingMalus(PathWater, 0)
		g.Add(0, NewFloatGoal(m))
		g.Add(1, NewPanicGoal(m, 1.4))
		g.Add(2, NewBreedGoal(m, 1.0))
		g.Add(3, NewTemptGoal(m, 1.0, itemIn("chicken_food"), false))
		g.Add(4, NewFollowParentGoal(m, 1.1))
		g.Add(5, NewWaterAvoidingRandomStrollGoal(m, 1.0, 0.001))
		g.Add(6, NewLookAtPlayerGoal(m, 6.0))
		g.Add(7, NewRandomLookAroundGoal(m))
	}
}

// SetPathfindingMalus は Mob.setPathfindingMalus。
func (m *Mob) SetPathfindingMalus(t PathType, v float32) {
	if m.PathfindingMalus == nil {
		m.PathfindingMalus = map[PathType]float32{}
	}
	m.PathfindingMalus[t] = v
}

// customServerAiStep は Animal.customServerAiStep(年齢があれば恋は消える)。種類ごとの分は後で足す。
func (m *Mob) customServerAiStep() {
	if m.Age != 0 {
		m.LoveTime = 0
	}
}
func (m *Mob) resetLove() { m.ResetLove() }
func (m *Mob) hurtSound() string {
	if m.T == Sheep {
		return "minecraft:entity.sheep.hurt"
	}
	s, _ := m.sounds()
	return s.Hurt
}

func (m *Mob) deathSound() string {
	if m.T == Sheep {
		return "minecraft:entity.sheep.death"
	}
	s, _ := m.sounds()
	return s.Death
}

// soundPitch は LivingEntity.getVoicePitch。
func (m *Mob) soundPitch() float32 { return m.voicePitch() }

// SheepData は羊の状態(色は DyeColor の名前、毛を刈られたか)。
type SheepData struct {
	Color   string
	Sheared bool
	Eat     *EatBlockGoal
}

// SheepState は羊の色と毛を刈られたか。
func SheepState(m *Mob) (string, bool) {
	if s, ok := m.Kind.(*SheepData); ok {
		return s.Color, s.Sheared
	}
	return "white", false
}

// ate は Mob.ate(羊は毛が生え、子どもは 60 秒分育つ)。
func (m *Mob) ate() {
	if s, ok := m.Kind.(*SheepData); ok {
		s.Sheared = false
		if m.CanAgeUp() {
			m.AgeUp(60, false)
		}
	}
}
