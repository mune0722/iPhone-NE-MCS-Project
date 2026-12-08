package server

import (
	"crypto/rand"
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// 落下ブロック(minecraft:falling_block)と着火した TNT(minecraft:tnt)の保存・読み込み(entities/r.X.Z.mca)。
// キーは FallingBlockEntity / PrimedTnt の addAdditionalSaveData と Entity.saveWithoutId(javap で確認)。

func stateNBT(id uint16) map[string]any {
	st := &blockstate.States[id]
	out := map[string]any{"Name": st.Block}
	if len(st.Props) > 0 {
		props := map[string]any{}
		for k, v := range st.Props {
			props[k] = v
		}
		out["Properties"] = props
	}
	return out
}

func stateFromNBT(v any) (uint16, bool) {
	t, _ := v.(map[string]any)
	name, _ := t["Name"].(string)
	if name == "" {
		return 0, false
	}
	props := map[string]string{}
	if p, ok := t["Properties"].(map[string]any); ok {
		for k, v := range p {
			if sv, ok := v.(string); ok {
				props[k] = sv
			}
		}
	}
	id, ok := blockstate.ID(name, props)
	return uint16(id), ok
}

func uuidToInts(u [16]byte) []int32 {
	out := make([]int32, 4)
	for i := range out {
		out[i] = int32(uint32(u[i*4])<<24 | uint32(u[i*4+1])<<16 | uint32(u[i*4+2])<<8 | uint32(u[i*4+3]))
	}
	return out
}

func entBase(id string, f *entity.Falling) map[string]any {
	onGround := int8(0)
	if f.OnGround {
		onGround = 1
	}
	return map[string]any{
		"id":           id,
		"Pos":          []any{f.X, f.Y, f.Z},
		"Motion":       []any{f.VX, f.VY, f.VZ},
		"Rotation":     []any{float32(0), float32(0)},
		"FallDistance": f.FallDistance,
		"OnGround":     onGround,
		"Air":          int16(300),
		"UUID":         uuidToInts(f.UUID),
	}
}

func fallingToNBT(f *entity.Falling) map[string]any {
	b := func(v bool) int8 {
		if v {
			return 1
		}
		return 0
	}
	t := entBase("minecraft:falling_block", f)
	t["BlockState"] = stateNBT(f.State)
	t["Time"] = int32(f.Time)
	t["DropItem"] = b(f.DropItem)
	t["HurtEntities"] = b(f.HurtEntities)
	t["FallHurtAmount"] = f.FallDamagePerDistance
	t["FallHurtMax"] = int32(f.FallDamageMax)
	t["CancelDrop"] = b(f.CancelDrop)
	return t
}

// itemEntityToNBT は ItemEntity.addAdditionalSaveData(Health・Age・PickupDelay・Item。Thrower・Owner は持たないので出さない)と Entity.saveWithoutId。
func itemEntityToNBT(it *entity.Item) map[string]any {
	onGround := int8(0)
	if it.OnGround {
		onGround = 1
	}
	st := stack{id: item.ID(it.Stack.Item), n: int32(it.Stack.Count), dmg: int32(it.Stack.Damage), ench: it.Stack.Ench, chg: it.Stack.Chg, comp: it.Stack.Comp}
	return map[string]any{
		"id":           "minecraft:item",
		"Pos":          []any{it.X, it.Y, it.Z},
		"Motion":       []any{it.VX, it.VY, it.VZ},
		"Rotation":     []any{float32(0), float32(0)},
		"FallDistance": float64(0),
		"OnGround":     onGround,
		"Air":          int16(300),
		"UUID":         uuidToInts(it.UUID),
		"Health":       int16(5),
		"Age":          int16(it.Age),
		"PickupDelay":  int16(it.PickupDelay),
		"Item":         itemNBT(st),
	}
}

func tntToNBT(e *entity.Tnt) map[string]any {
	t := entBase("minecraft:tnt", &e.Falling)
	t["fuse"] = int16(e.Fuse)
	t["block_state"] = stateNBT(tntBlockStateID)
	if e.Power != 4 {
		t["explosion_power"] = e.Power
	}
	return t
}

func nbtNums(v any, n int) ([]float64, bool) {
	l, ok := v.([]any)
	if !ok || len(l) != n {
		return nil, false
	}
	out := make([]float64, n)
	for i, e := range l {
		switch x := e.(type) {
		case float64:
			out[i] = x
		case float32:
			out[i] = float64(x)
		default:
			return nil, false
		}
	}
	return out, true
}

func nbtI(v any) (int, bool) {
	switch x := v.(type) {
	case int8:
		return int(x), true
	case int16:
		return int(x), true
	case int32:
		return int(x), true
	case int64:
		return int(x), true
	}
	return 0, false
}

// loadBaseEntity は Entity.load の位置・速度・落下距離・着地・UUID。
func loadBaseEntity(f *entity.Falling, t map[string]any) {
	if p, ok := nbtNums(t["Pos"], 3); ok {
		f.X, f.Y, f.Z = p[0], p[1], p[2]
	}
	if v, ok := nbtNums(t["Motion"], 3); ok {
		f.VX, f.VY, f.VZ = v[0], v[1], v[2]
	}
	if d, ok := t["FallDistance"].(float64); ok && !math.IsNaN(d) {
		f.FallDistance = d
	}
	if n, ok := nbtI(t["OnGround"]); ok {
		f.OnGround = n != 0
	}
	if u, ok := t["UUID"].([]int32); ok && len(u) == 4 {
		for i, w := range u {
			f.UUID[i*4], f.UUID[i*4+1], f.UUID[i*4+2], f.UUID[i*4+3] = byte(w>>24), byte(w>>16), byte(w>>8), byte(w)
		}
	} else {
		rand.Read(f.UUID[:])
	}
}

// loadSavedEntity は entities の 1 件が落下ブロックか TNT なら世界へ入れて真を返す。
func (s *Server) loadSavedEntity(t map[string]any) bool {
	id, _ := t["id"].(string)
	switch id {
	case "minecraft:falling_block":
		st, ok := stateFromNBT(t["BlockState"])
		if !ok || blockstate.States[st].Air {
			return true // 読めない・空気は捨てる(FallingBlockEntity は空気なら消える)
		}
		f := entity.NewFalling(s.nextEID, 0, 0, 0, st)
		s.nextEID++
		loadBaseEntity(f, t)
		if n, ok := nbtI(t["Time"]); ok {
			f.Time = n
		}
		f.DropItem = true
		if n, ok := nbtI(t["DropItem"]); ok {
			f.DropItem = n != 0
		}
		if n, ok := nbtI(t["CancelDrop"]); ok {
			f.CancelDrop = n != 0
		}
		if n, ok := nbtI(t["HurtEntities"]); ok && n != 0 {
			amt, _ := t["FallHurtAmount"].(float32)
			if _, has := t["FallHurtAmount"]; !has {
				amt = 2 // DEFAULT_FALL_DAMAGE_PER_DISTANCE
			}
			mx := 40 // DEFAULT_MAX_FALL_DAMAGE
			if v, ok := nbtI(t["FallHurtMax"]); ok {
				mx = v
			}
			f.SetHurtsEntities(amt, mx)
		}
		s.fallings[f.ID] = f
		s.broadcastJoined(s.fallingSpawnPacket(f))
	case "minecraft:tnt":
		e := entity.NewTnt(s.nextEID, 0, 0, 0, 0)
		s.nextEID++
		loadBaseEntity(&e.Falling, t)
		e.Fuse = entity.DefaultFuse
		if n, ok := nbtI(t["fuse"]); ok {
			e.Fuse = n
		}
		if p, ok := t["explosion_power"].(float32); ok {
			e.Power = p
		}
		s.tnts[e.ID] = e
		s.broadcastJoined(s.tntSpawnPackets(e)...)
	case "minecraft:item":
		st := nbtStack(t["Item"])
		if st.empty() { // readAdditionalSaveData: 空なら discard
			return true
		}
		it := &entity.Item{
			ID:          s.nextEID,
			Stack:       entity.Stack{Item: item.Name(st.id), Count: int(st.n), Damage: int(st.dmg), Ench: st.ench, Chg: st.chg, Comp: st.comp},
			MaxStack:    int(item.MaxStack(st.id)),
			PickupDelay: 0, // getShortOr("PickupDelay", 0)
		}
		s.nextEID++
		var base entity.Falling
		loadBaseEntity(&base, t)
		it.X, it.Y, it.Z, it.VX, it.VY, it.VZ, it.OnGround, it.UUID = base.X, base.Y, base.Z, base.VX, base.VY, base.VZ, base.OnGround, base.UUID
		if n, ok := nbtI(t["Age"]); ok {
			it.Age = n
		}
		if n, ok := nbtI(t["PickupDelay"]); ok {
			it.PickupDelay = n
		}
		s.items[it.ID] = it
		s.broadcastJoined(s.itemSpawnPackets(it)...)
	default:
		return false
	}
	return true
}

// savedEntities は保存する落下ブロックと TNT を、チャンクごとに集める(drop があればそのチャンクの分だけ)。
func (s *Server) savedEntities(out map[[2]int][]any, drop map[[2]int]bool) {
	for _, f := range s.fallings {
		if f.Removed {
			continue
		}
		k := [2]int{floorI(f.X) >> 4, floorI(f.Z) >> 4}
		if drop == nil || drop[k] {
			out[k] = append(out[k], fallingToNBT(f))
		}
	}
	for _, e := range s.tnts {
		if e.Removed {
			continue
		}
		k := [2]int{floorI(e.X) >> 4, floorI(e.Z) >> 4}
		if drop == nil || drop[k] {
			out[k] = append(out[k], tntToNBT(e))
		}
	}
	for _, it := range s.items {
		if it.Removed {
			continue
		}
		k := [2]int{floorI(it.X) >> 4, floorI(it.Z) >> 4}
		if drop == nil || drop[k] {
			out[k] = append(out[k], itemEntityToNBT(it))
		}
	}
}

// dropSavedEntities は drop のチャンクにいる落下ブロックと TNT を世界から外す(見ている人には消えたと送る)。
func (s *Server) dropSavedEntities(drop map[[2]int]bool) {
	var gone []int32
	for id, f := range s.fallings {
		if drop[[2]int{floorI(f.X) >> 4, floorI(f.Z) >> 4}] {
			gone = append(gone, id)
			delete(s.fallings, id)
		}
	}
	for id, e := range s.tnts {
		if drop[[2]int{floorI(e.X) >> 4, floorI(e.Z) >> 4}] {
			gone = append(gone, id)
			delete(s.tnts, id)
		}
	}
	for id, it := range s.items {
		if drop[[2]int{floorI(it.X) >> 4, floorI(it.Z) >> 4}] {
			gone = append(gone, id)
			delete(s.items, id)
		}
	}
	if len(gone) > 0 {
		pk := proto.NewPacket(proto.PEntityDestroy)
		pk.VarInt(int32(len(gone)))
		for _, id := range gone {
			pk.VarInt(id)
		}
		s.broadcastJoined(pk.Frame())
	}
}
