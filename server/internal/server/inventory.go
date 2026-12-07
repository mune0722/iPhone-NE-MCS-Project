package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// stack は 1 つのスロットの中身(id 0 か n 0 なら空)。
type stack struct {
	id  int32
	n   int32
	dmg int32 // minecraft:damage(耐久値の減り。0 なら部品なし)
	// ench は minecraft:enchantments。"id=level" を id の昇順に "," でつないだもの(空なら部品なし)。
	ench string
	// comp は上の 2 つ以外の部品(minecraft:custom_name など)を NBT のバイト列にしたもの(空なら部品なし)。
	// 通信には載せない(クライアントには damage と enchantments だけ送る)。持ち物・コンテナの保存と /data・/item で使う。
	comp string
	// chg は minecraft:charged_projectiles(弩の装填。"minecraft:arrow,minecraft:arrow" のように名前をコンマでつなぐ。空なら部品なし)。
	chg string
}

// sameItem は ItemStack.isSameItemSameComponents。
func sameItem(a, b stack) bool {
	return a.id == b.id && a.dmg == b.dmg && a.ench == b.ench && a.comp == b.comp && a.chg == b.chg
}

func (s stack) empty() bool { return s.id == 0 || s.n == 0 }

// initInventory は参加時の中身(前からの見本の道具)。
func (p *Player) initInventory() {
	hotbar := []string{"stone", "oak_planks", "glass", "torch", "redstone", "redstone_block", "redstone_lamp", "oak_stairs", "water_bucket"}
	for i, n := range hotbar {
		p.inv[36+i] = stack{id: itemID(n), n: 1}
	}
	extra := map[int]string{9: "glowstone", 10: "oak_leaves", 11: "grass_block", 12: "diamond_hoe",
		13: "oak_log", 14: "cobblestone", 15: "sand", 16: "lava_bucket", 17: "white_wool"}
	for slot, n := range extra {
		p.inv[slot] = stack{id: itemID(n), n: 1}
	}
}

// setSlot はクリエイティブの持ち替えでスロットを置き換える。
func (p *Player) setSlot(slot int, item, count int32) {
	if item == 0 || count <= 0 {
		p.inv[slot] = stack{}
		return
	}
	p.inv[slot] = stack{id: item, n: count}
}

// invOrder はアイテムを入れる順(バニラと同じ。ホットバーが先、次にメインの 27 個)。
var invOrder = func() []int {
	o := []int{}
	for s := 36; s <= 44; s++ {
		o = append(o, s)
	}
	for s := 9; s <= 35; s++ {
		o = append(o, s)
	}
	return o
}()

// giveItems は既にあるスタックに足し、残りを空きに入れる。入りきらない分は捨てる(落とすアイテムは未実装)。
func (p *Player) giveItems(item, maxStack, count int32) int32 {
	return p.giveStack(stack{id: item}, maxStack, count)
}

// giveStack は部品も含めて同じ物に足す。
func (p *Player) giveStack(proto stack, maxStack, count int32) int32 {
	item := proto.id
	rem := count
	var placed int32
	for pass := 0; pass < 2 && rem > 0; pass++ {
		for _, slot := range invOrder {
			st := &p.inv[slot]
			if pass == 0 {
				if st.empty() || st.id != item || st.dmg != proto.dmg || st.ench != proto.ench || st.comp != proto.comp || st.chg != proto.chg || st.n >= maxStack {
					continue
				}
			} else if !st.empty() {
				continue
			}
			add := min(maxStack-st.n, rem)
			if pass == 1 {
				st.id, st.dmg, st.ench, st.comp, st.chg = item, proto.dmg, proto.ench, proto.comp, proto.chg
			}
			st.n += add
			rem -= add
			placed += add
			if rem == 0 {
				break
			}
		}
	}
	p.sendInventory()
	return placed
}

// clearItems は一致する物を取り除く(test なら数えるだけ)。
func (p *Player) clearItems(item, limit int32, test bool) int32 {
	return p.clearMatching(func(id int32) bool { return item == -1 || id == item }, limit, test)
}

// clearMatching は match に合う物を最大 limit 個(負なら無制限)取り除く(test なら数えるだけ)。
func (p *Player) clearMatching(match func(int32) bool, limit int32, test bool) int32 {
	if test {
		limit = -1
	}
	var n int32
	for slot := 9; slot < 46; slot++ {
		st := &p.inv[slot]
		if st.empty() || !match(st.id) {
			continue
		}
		take := st.n
		if limit >= 0 && n+take > limit {
			take = limit - n
		}
		n += take
		if !test {
			st.n -= take
			if st.n == 0 {
				st.id = 0
			}
		}
		if limit >= 0 && n >= limit {
			break
		}
	}
	if !test {
		p.sendInventory()
	}
	return n
}

// sendEntityEvent は権限レベルを伝える(24 + レベル)。
func (p *Player) sendEntityEvent(status int) {
	pk := proto.NewPacket(proto.PEntityEvent)
	pk.I32(p.eid)
	pk.U8(uint8(status))
	p.send(pk.Frame())
}
