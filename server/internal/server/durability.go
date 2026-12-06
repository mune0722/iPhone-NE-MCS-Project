package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// hurtAndBreak は ItemStack.hurtAndBreak(耐久エンチャントは未対応)。壊れたら true。
func (s *Server) hurtAndBreak(p *Player, slot int, amount int32) bool {
	st := &p.inv[slot]
	max := item.MaxDamage(st.id)
	if st.empty() || max <= 0 || amount <= 0 || p.gamemode == 1 { // isDamageableItem・無限の素材
		return false
	}
	st.dmg += amount
	if st.dmg < max {
		return false
	}
	// 壊れた: 1 つ減らし、壊れる音と演出(entityEventForEquipmentBreak: 主手 47、もう片方の手 48)
	ev := proto.NewPacket(pEntityEvent)
	ev.I32(p.eid)
	if slot == 45 {
		ev.I8(48)
	} else {
		ev.I8(47)
	}
	s.broadcastJoined(ev.Frame())
	st.n--
	if st.n <= 0 {
		*st = stack{}
	} else {
		st.dmg = 0
	}
	return true
}

// mineBlock は Item.mineBlock(minecraft:tool:壊すのに時間のかかるブロックなら damage_per_block だけ減る)。
func (s *Server) mineBlock(p *Player, old uint16) {
	slot := 36 + p.held
	st := p.inv[slot]
	if st.empty() || blockstate.States[old].Hardness == 0 {
		return
	}
	if n := item.DamagePerBlock(st.id); n > 0 {
		s.hurtAndBreak(p, slot, n)
		p.sendInventory()
	}
}
