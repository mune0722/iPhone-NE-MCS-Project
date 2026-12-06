package placement

// ブロックを使う(useWithoutItem):レバー・ボタン・ドア・トラップドア・フェンスゲート。

// Use は player が pos のブロックを(アイテムなしの右クリックで)使った結果を ops に積む。
// 使えるブロックなら true(SUCCESS か CONSUME)。playerDir はプレイヤーの水平の向き(Player.getDirection)。
func (o *Ops) Use(pos [3]int, playerDir int) bool {
	cx := o.cx
	s := cx.w.at(pos)
	name := bname(s)
	switch {
	case isA(name, "LeverBlock"):
		// LeverBlock.pull
		t := with(s, "powered", boolStr(prop(s, "powered") != "true"))
		cx.setBlockAndUpdate(pos, t)
		cx.leverUpdateNeighbours(pos, t)
		return true
	case isA(name, "ButtonBlock"):
		if prop(s, "powered") == "true" {
			return true // CONSUME
		}
		// ButtonBlock.press
		t := with(s, "powered", "true")
		cx.setBlockAndUpdate(pos, t)
		cx.leverUpdateNeighbours(pos, t)
		cx.scheduleTick(pos, buttonStay(name), 0)
		return true
	case isA(name, "ComparatorBlock"):
		// ComparatorBlock.useWithoutItem(mayBuild は呼び出し側で確かめる)
		t := with(s, "mode", map[string]string{"compare": "subtract", "subtract": "compare"}[prop(s, "mode")])
		cx.setBlock(pos, t, flagUpdateClients, maxRecursion)
		if bname(cx.w.at(pos)) == "comparator" {
			cx.comparatorRefresh(pos, t)
		}
		return true
	case isA(name, "DoorBlock"):
		if !canOpenByHand(name) {
			return false
		}
		cx.setBlock(pos, with(s, "open", boolStr(prop(s, "open") != "true")), flagUpdateClients|8, maxRecursion)
		return true
	case isA(name, "TrapDoorBlock"):
		if !canOpenByHand(name) {
			return false
		}
		t := with(s, "open", boolStr(prop(s, "open") != "true"))
		cx.setBlock(pos, t, flagUpdateClients, maxRecursion)
		if prop(t, "waterlogged") == "true" {
			cx.fluidTicks = append(cx.fluidTicks, pos)
		}
		return true
	case isA(name, "FenceGateBlock"):
		if prop(s, "open") == "true" {
			cx.setBlock(pos, with(s, "open", "false"), flagUpdateClients|8, maxRecursion)
			return true
		}
		if playerDir == Opposite(dirOf(prop(s, "facing"))) {
			s = withDir(s, "facing", playerDir)
		}
		cx.setBlock(pos, with(s, "open", "true"), flagUpdateClients|8, maxRecursion)
		return true
	}
	return false
}

// BlockSetType.canOpenByHand:鉄のドア・鉄のトラップドアは手で開かない。
func canOpenByHand(name string) bool { return name != "iron_door" && name != "iron_trapdoor" }
