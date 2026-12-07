package placement

import "math/rand/v2"

// Block.fallOn の各ブロックでの上書き(干し草・ハチミツ・粘液・耕地・鍾乳石・ウミガメの卵・粉雪・ベッドなど)。

// FallEntity は fallOn に渡す実体の性質。
type FallEntity struct {
	Living, Player bool
	Zombie         bool // ウミガメの卵を壊さない
	Turtle, Bat    bool // ウミガメの卵を壊せない
	SuppressBounce bool // Entity.isSuppressingBounce(isShiftKeyDown)
	BbW, BbH       float32
	MobGriefing    bool
	SpawnProtected bool // MinecraftServer.isUnderSpawnProtection(プレイヤーだけ)
}

// FallPlan は fallOn が実体に頼む処理。
type FallPlan struct {
	Cause       bool // Entity.causeFallDamage(Dist, Mult, DamageType) を呼ぶ
	Dist        float64
	Mult        float32
	DamageType  string // 既定は minecraft:fall
	PreSound    string // Entity.playSound(実体の位置)
	PreVol      float32
	PrePitch    float32
	EntityEvent int8 // broadcastEntityEvent(0 は無し)
	PostSound   string
	PostVol     float32
	PostPitch   float32 // causeFallDamage が true を返したときの Entity.playSound
	// 耕地が土に変わった(Block.pushEntitiesUp が足元を 1/16 持ち上げる)。
	Trampled bool
}

// fallDistanceReduction は BlockBehaviour.Properties.fallDistanceReduction(ベッド・棚キノコだけ 0.5)。
func fallDistanceReduction(name string) float32 {
	if name == "shelf_mushroom" || (len(name) > 4 && name[len(name)-4:] == "_bed") {
		return 0.5
	}
	return 0
}

// FallOn は BlockState.getBlock().fallOn(level, state, pos, entity, fallDistance)(pos の s が着地面)。
// 戻り値の計画を呼び出し側が実体に適用する(ブロックの変更はここで済む)。
func (o *Ops) FallOn(pos [3]int, s uint16, e FallEntity, dist float64) FallPlan {
	cx := o.cx
	name := bname(s)
	def := FallPlan{Cause: true, Dist: dist * float64(float32(1)-fallDistanceReduction(name)), Mult: 1}
	switch {
	case name == "hay_block":
		return FallPlan{Cause: true, Dist: dist, Mult: 0.2}
	case name == "honey_block":
		return FallPlan{Cause: true, Dist: dist, Mult: 0.2, PreSound: "minecraft:block.honey_block.slide", PreVol: 1, PrePitch: 1,
			EntityEvent: 54, PostSound: "minecraft:block.honey_block.fall", PostVol: 0.5, PostPitch: 0.75}
	case name == "slime_block":
		if e.SuppressBounce {
			return FallPlan{}
		}
		return FallPlan{Cause: true, Dist: dist, Mult: 0}
	case name == "pointed_dripstone":
		if prop(s, "vertical_direction") == "up" && prop(s, "thickness") == "tip" {
			return FallPlan{Cause: true, Dist: dist + 2.5, Mult: 2, DamageType: "minecraft:stalagmite"}
		}
		return def
	case name == "turtle_egg":
		if !e.Zombie {
			cx.turtleEggDestroy(pos, s, e, 3)
		}
		return def
	case name == "powder_snow":
		if dist >= 4.0 && e.Living {
			p := FallPlan{PreSound: "minecraft:entity.generic.small_fall", PreVol: 1, PrePitch: 1}
			if dist >= 7.0 {
				p.PreSound = "minecraft:entity.generic.big_fall"
			}
			return p
		}
		return FallPlan{}
	case name == "farmland":
		// FarmlandBlock.fallOn:乱数 < 距離 - 0.5、生き物で、プレイヤーは保護区の外・他は mobGriefing、箱の体積 > 0.512 なら土にする。
		var trampled bool
		if float64(rand.Float32()) < dist-0.5 {
			ok := e.Living
			if ok {
				if e.Player {
					ok = !e.SpawnProtected
				} else {
					ok = e.MobGriefing
				}
			}
			if ok && e.BbW*e.BbW*e.BbH > 0.512 {
				cx.setBlockAndUpdate(pos, s0("dirt")) // turnToBaseBlock
				trampled = true
			}
		}
		def.Trampled = trampled
		return def
	}
	return def
}

// turtleEggDestroy は TurtleEggBlock.destroyEgg(canDestroyEgg の後で 1/chance の確率で decreaseEggs)。
func (cx *ctx) turtleEggDestroy(pos [3]int, s uint16, e FallEntity, chance int) {
	if bname(s) != "turtle_egg" {
		return
	}
	if e.Turtle || e.Bat {
		return
	}
	switch {
	case e.Player:
		if e.SpawnProtected {
			return
		}
	case e.Living:
		if !e.MobGriefing {
			return
		}
	default:
		return
	}
	if rand.IntN(chance) != 0 {
		return
	}
	cx.playSound("minecraft:block.turtle_egg.break", pos, 0.7, 0.9+rand.Float32()*0.2)
	eggs := atoi(prop(s, "eggs"))
	if eggs <= 1 {
		cx.destroyBlock(pos, false)
		return
	}
	cx.setBlock(pos, with(s, "eggs", itoa(eggs-1)), 2, maxRecursion)
	cx.levelEvent(2001, pos, int32(s))
}
