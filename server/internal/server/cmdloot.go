package server

import (
	"crypto/rand"
	mrand "math/rand/v2"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/loot"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	rng "github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// /loot 用(LootCommand のテーブル評価と、アイテム実体・持ち物への受け渡し)。

func lootStackNBT(d loot.Stack) map[string]any {
	m := map[string]any{"id": d.Item, "count": int32(d.Count)}
	comps := map[string]any{}
	for k, v := range d.Comp {
		comps[k] = v
	}
	if len(d.Props) > 0 {
		bs := map[string]any{}
		for k, v := range d.Props {
			bs[k] = v
		}
		comps["minecraft:block_state"] = bs
	}
	if len(comps) > 0 {
		m["components"] = comps
	}
	return m
}

func lootItems(ds []loot.Stack) []map[string]any {
	out := make([]map[string]any, 0, len(ds))
	for _, d := range ds {
		out = append(out, lootStackNBT(d))
	}
	return out
}

func toolOf(tool map[string]any) *loot.Tool {
	t := &loot.Tool{}
	if tool == nil {
		return t
	}
	t.Item, _ = tool["id"].(string)
	if c, ok := tool["components"].(map[string]any); ok {
		if e, ok := c["minecraft:enchantments"].(map[string]any); ok {
			t.Enchants = map[string]int{}
			for k, v := range e {
				if lv, ok := v.(int32); ok {
					t.Enchants[k] = int(lv)
				}
			}
		}
	}
	return t
}

// tableRand はテーブルの乱数(random_sequence があればその名前付きの列、なければ新しい乱数)。
func (s *Server) tableRand(table string) rng.Source {
	if seq := loot.TableSequence(table); seq != "" {
		return s.lootSeq.Get(seq)
	}
	return rng.NewXoroshiro128(int64(mrand.Uint64()), int64(mrand.Uint64()))
}

func (c cmdWorld) BlockLoot(x, y, z int, tool map[string]any, self command.Entity) (string, string, []map[string]any, error) {
	s := c.s
	st := &blockstate.States[s.level.Get(x, y, z)]
	name := "minecraft:blocks/" + strings.TrimPrefix(st.Block, "minecraft:")
	if !loot.HasTable(st.Block) {
		return "", st.Block, nil, nil
	}
	drops, err := loot.Drops(&loot.Context{
		Rand: s.lootSeq.Get(loot.SequenceName(st.Block)), Block: st.Block, Props: st.Props,
		Tool: toolOf(tool), HasEntity: self != nil,
		BlockAt: func(dx, dy, dz int) (string, map[string]string) {
			b := &blockstate.States[s.level.Get(x+dx, y+dy, z+dz)]
			return b.Block, b.Props
		},
	})
	if err != nil {
		s.Logs.Err("ドロップの計算に失敗: %v", err)
		return name, st.Block, nil, errFailed
	}
	return name, st.Block, lootItems(drops), nil
}

var errFailed = command.Failed()

func (c cmdWorld) EntityLoot(e command.Entity, src command.Entity) (string, []map[string]any, error) {
	s := c.s
	cm, ok := e.(cmdMob)
	if !ok {
		return "", nil, nil
	}
	name := "minecraft:entities/" + strings.TrimPrefix(cm.m.T.Name, "minecraft:")
	if !loot.HasEntityTable(name) {
		return "", nil, nil
	}
	ec := &loot.EntityCtx{HasAttacker: src != nil, PlayerKilled: src != nil && src.AsPlayer() != nil,
		Smelt: func(it string) (string, bool) {
			id, ok := vanillaItemID(it)
			if !ok {
				return "", false
			}
			r := item.CookingRecipe("minecraft:furnace", id)
			if r == nil {
				return "", false
			}
			return itemNames[r.Result], true
		}}
	ec.IsSheep = cm.m.T == mob.Sheep
	if ec.IsSheep {
		ec.SheepColor, ec.Sheared = mob.SheepState(cm.m)
	}
	drops, err := loot.EntityDrops(name, s.lootSeq.Get(name), ec)
	if err != nil {
		s.Logs.Err("モブのドロップの計算に失敗: %v", err)
		return name, nil, errFailed
	}
	return name, lootItems(drops), nil
}

func (c cmdWorld) TableLoot(table, kind string, pos command.Vec3, tool map[string]any, self command.Entity) ([]map[string]any, error) {
	s := c.s
	drops, err := loot.TableDrops(table, s.tableRand(table), &loot.Context{Tool: toolOf(tool), HasEntity: self != nil,
		BlockAt: func(dx, dy, dz int) (string, map[string]string) { return "minecraft:air", nil }})
	if err != nil {
		s.Logs.Err("ルートテーブルの計算に失敗: %v", err)
		return nil, errFailed
	}
	return lootItems(drops), nil
}

func (c cmdWorld) DropItem(pos command.Vec3, st map[string]any) {
	s := c.s
	name, _ := st["id"].(string)
	n, _ := st["count"].(int32)
	id, ok := vanillaItemID(name)
	if !ok || n <= 0 {
		return
	}
	stk := nbtToStack(st)
	it := &entity.Item{
		ID: s.nextEID, X: pos.X, Y: pos.Y, Z: pos.Z,
		VX: mrand.Float64()*0.2 - 0.1, VY: 0.2, VZ: mrand.Float64()*0.2 - 0.1,
		Stack:       entity.Stack{Item: name, Count: int(n), Damage: int(stk.dmg), Ench: stk.ench},
		PickupDelay: entity.DefaultPickupDelay,
		MaxStack:    int(command.MaxStack(id)),
	}
	rand.Read(it.UUID[:])
	s.nextEID++
	s.items[it.ID] = it
	s.broadcastJoined(s.itemSpawnPackets(it)...)
}

func (c cmdWorld) GiveItem(p command.Player, st map[string]any) bool {
	cp, ok := p.(cmdPlayer)
	if !ok {
		return false
	}
	stk := nbtToStack(st)
	if stk.empty() {
		return false
	}
	return cp.p.giveStack(stk, item.MaxStack(stk.id), stk.n) == stk.n
}

func (c cmdWorld) BlockEntityKind(x, y, z int) string {
	return blockstate.BlockEntityType(c.s.level.Get(x, y, z))
}

var _ command.LootProvider = cmdWorld{}

func vanillaItemID(name string) (int32, bool) {
	id := item.ID(name)
	return id, id != 0
}
