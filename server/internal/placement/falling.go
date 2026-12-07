package placement

import "strings"

// 落下ブロック(FallingBlock・FallingBlockEntity.fall・着地・ConcretePowderBlock)の移植。

// Falling は FallingBlockEntity.fall で生まれる落下ブロック(位置は落ちはじめたブロックの位置、State は水を含む印を外した状態)。
type Falling struct {
	Pos   [3]int
	State uint16
}

// fallingIsFree は FallingBlock.isFree(state):空気・火・液体・置き換えられるブロック。
func fallingIsFree(s uint16) bool {
	return isAir(s) || tag("fire", bname(s)) || st(s).Liquid || st(s).Replaceable
}

// fall は FallingBlockEntity.fall(level, pos, state):ブロックを(水を含んでいたなら水に)置き換えて、落下ブロックを出す。
func (cx *ctx) fall(pos [3]int, s uint16) {
	f := s
	if hasProp(f, "waterlogged") {
		f = with(f, "waterlogged", "false")
	}
	cx.falling = append(cx.falling, Falling{pos, f})
	cx.setBlockAndUpdate(pos, LegacyBlock(s))
}

// powderConcrete はコンクリートパウダーのコンクリートの名前(違えば "")。
func powderConcrete(name string) string {
	if strings.HasSuffix(name, "_concrete_powder") {
		return strings.TrimSuffix(name, "_powder")
	}
	return ""
}

// concreteCanSolidify は ConcretePowderBlock.canSolidify(state) = 水の液体状態を持つ。
func concreteCanSolidify(s uint16) bool { return fluidIsWater(s) }

// concreteTouchesLiquid は ConcretePowderBlock.touchesLiquid:下以外の面が水に接している(接した側が面で支えていなければ)。
func (cx *ctx) concreteTouchesLiquid(pos [3]int) bool {
	here := cx.w.at(pos)
	for d := 0; d < 6; d++ {
		if d == Down && !concreteCanSolidify(here) {
			continue
		}
		n := cx.w.at(rel(pos, d))
		if concreteCanSolidify(n) && !sturdy(here, Opposite(d)) {
			return true
		}
	}
	return false
}

// concreteShouldSolidify は ConcretePowderBlock.shouldSolidify(level, pos, state)。
func (cx *ctx) concreteShouldSolidify(pos [3]int, s uint16) bool {
	return concreteCanSolidify(s) || cx.concreteTouchesLiquid(pos)
}

// FallingLanded は FallingBlockEntity.tick の着地の分岐:pos に落下ブロック s を置けるか試し、置けたら Fallable.onLand まで進める。
// 戻り値は置けたか(置けなければ呼び出し側がアイテムとして落とす)。convert は、コンクリートパウダーが水に触れて着地する場合。
func (o *Ops) FallingLanded(pos [3]int, s uint16, convert bool) bool {
	cx := o.cx
	cur := cx.w.at(pos)
	powder := powderConcrete(bname(s)) != ""
	canBeReplaced := st(cur).Replaceable
	isFree := fallingIsFree(cx.w.at(rel(pos, Down))) && (!powder || !convert)
	canSurvive := cx.canSurvive(s, pos) && !isFree
	if !canBeReplaced || !canSurvive {
		return false
	}
	if hasProp(s, "waterlogged") && isWaterSource(cur) {
		s = with(s, "waterlogged", "true")
	}
	if !cx.setBlockAndUpdate(pos, s) {
		return false
	}
	if powder && cx.concreteShouldSolidify(pos, cur) { // ConcretePowderBlock.onLand(level, pos, state, replaced)
		c, _ := defaultOf(powderConcrete(bname(s)))
		cx.setBlockAndUpdate(pos, c)
	}
	return true
}
