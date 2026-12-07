package server

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/loot"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var pInteract = vanilla.Packet("play", "serverbound", "interact")

// handleInteract は ServerGamePacketListenerImpl.handleInteract のうち、エンティティへの使用(モブの mobInteract)。
// 要確認: 名札・リード・染料・サドルなど Mob.interact の他の枝は未実装。
func (s *Server) handleInteract(p *Player, id int32, hand int) {
	if !p.joined || p.gamemode == 3 || p.sv.dead || hand < 0 || hand > 1 {
		return
	}
	e := s.mh.ents[id]
	if e == nil || e.m.Removed {
		return
	}
	eye := mob.Vec3{X: p.x, Y: p.y + p.eyeHeight(), Z: p.z}
	dist := math.Sqrt(boxDistSqr(e.m.Box(), eye))
	if dist > 3.0+3.0 { // 触れる距離 3.0 と許容 3.0(攻撃と同じ形)
		return
	}
	if e.m.MobInteract(mobInteractor{s, p}, hand) {
		p.sendInventory()
	}
}

func (it mobInteractor) slot(hand int) *stack {
	if hand == 1 {
		return &it.p.inv[45]
	}
	return &it.p.inv[36+it.p.held]
}

// mobInteractor は mob.Interactor(プレイヤー)。
type mobInteractor struct {
	s *Server
	p *Player
}

func (it mobInteractor) ID() int32 { return it.p.eid }
func (it mobInteractor) Held(hand int) string {
	st := it.slot(hand)
	if st.empty() {
		return ""
	}
	return itemNameOf(*st)
}

// UsePlayerItem は Animal.usePlayerItem(クリエイティブ以外は 1 個減らす)。
func (it mobInteractor) UsePlayerItem(hand int) {
	if it.p.gamemode == 1 {
		return
	}
	st := it.slot(hand)
	st.n--
	if st.n <= 0 {
		*st = stack{}
	}
}

// ReplaceHeld は ItemUtils.createFilledResult(クリエイティブは何も減らさずに持ち物へ入れるだけ)。
func (it mobInteractor) ReplaceHeld(hand int, filled string) {
	id, ok := vanilla.Registries["minecraft:item"][filled]
	if !ok {
		return
	}
	if it.p.gamemode == 1 {
		return
	}
	st := it.slot(hand)
	st.n--
	if st.n <= 0 {
		*st = stack{id: id, n: 1}
		return
	}
	if it.p.giveItems(id, item.MaxStack(id), 1) == 0 {
		it.s.dropFromPlayer(it.p, stack{id: id, n: 1}, false)
	}
}

// DamageHeld は ItemStack.hurtAndBreak(主手・副手)。
func (it mobInteractor) DamageHeld(hand int, n int) {
	slot := 36 + it.p.held
	if hand == 1 {
		slot = 45
	}
	it.s.hurtAndBreak(it.p, slot, int32(n))
}

// SpawnItem は mob.ItemSpawner(Entity.spawnAtLocation)。
func (w mobWorld) SpawnItem(x, y, z float64, name string, count int) {
	w.s.spawnItemAt(x, y, z, loot.Stack{Item: name, Count: count})
}

// SequenceNextInt は mob.RandomSequencer(名前付きの乱数列から nextInt)。
func (w mobWorld) SequenceNextInt(name string, bound int) int {
	return int(w.s.lootSeq.Get(name).NextIntN(int32(bound)))
}
