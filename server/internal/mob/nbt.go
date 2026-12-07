package mob

// 保存用の NBT(entities フォルダの 1 件)。キー名と型は 26.3 の Entity / LivingEntity / Mob / AgeableMob / Animal /
// Sheep / Chicken の addAdditionalSaveData の通りを目指す。保存しない値(目標の途中経過など)は読み込み時に初期化される。
// 要確認: UUID・LoveCause・Brain・attributes・drop_chances など、まだ扱っていないキーがある。

import "math"

func dyeName(id int) string {
	if id < 0 || id >= len(dyeNames) {
		return "white"
	}
	return dyeNames[id]
}

func uuidInts(u [16]byte) []int32 {
	out := make([]int32, 4)
	for i := range out {
		out[i] = int32(uint32(u[i*4])<<24 | uint32(u[i*4+1])<<16 | uint32(u[i*4+2])<<8 | uint32(u[i*4+3]))
	}
	return out
}

// ToNBT はモブの保存データ(id を含む)。
func (m *Mob) ToNBT() map[string]any {
	b := func(v bool) int8 {
		if v {
			return 1
		}
		return 0
	}
	t := map[string]any{
		"id":                  m.T.Name,
		"Pos":                 []any{m.X, m.Y, m.Z},
		"Motion":              []any{m.VX, m.VY, m.VZ},
		"Rotation":            []any{m.Yaw, m.Pitch},
		"FallDistance":        m.FallDistance,
		"OnGround":            b(m.OnGround),
		"Air":                 int16(m.AirSupply),
		"UUID":                uuidInts(m.UUID),
		"Health":              m.Health,
		"Age":                 int32(m.Age),
		"ForcedAge":           int32(m.ForcedAge),
		"InLove":              int32(m.LoveTime),
		"PersistenceRequired": b(m.Persistent),
		"NoAI":                b(m.NoAI),
		"NoGravity":           b(m.NoGravity),
	}
	if m.AgeLocked {
		t["AgeLocked"] = int8(1)
	}
	if _, _, _, _, ok := m.variantData(); ok {
		t["variant"] = "minecraft:" + m.GetVariant()
		if m.SoundVariant != "" {
			t["sound_variant"] = "minecraft:" + m.SoundVariant
		}
	}
	switch k := m.Kind.(type) {
	case *SheepData:
		t["Sheared"] = b(k.Sheared)
		t["Color"] = int8(DyeID(k.Color))
	case *ChickenData:
		t["EggLayTime"] = int32(k.EggTime)
	}
	return t
}

func nbtF64s(v any, n int) ([]float64, bool) {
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

func nbtInt(v any) (int, bool) {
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

func nbtBool(v any) bool { n, _ := nbtInt(v); return n != 0 }

// FromNBT は保存データを読んで状態へ入れる(New のあとに呼ぶ)。
func (m *Mob) FromNBT(t map[string]any) {
	if p, ok := nbtF64s(t["Pos"], 3); ok {
		m.SetPos(p[0], p[1], p[2])
		m.OldX, m.OldY, m.OldZ = p[0], p[1], p[2]
	}
	if v, ok := nbtF64s(t["Motion"], 3); ok {
		m.VX, m.VY, m.VZ = v[0], v[1], v[2]
	}
	if r, ok := nbtF64s(t["Rotation"], 2); ok {
		m.SetYawPitch(float32(r[0]), float32(r[1]))
		m.OldYaw, m.OldPitch = m.Yaw, m.Pitch
		m.YHeadRot, m.YBodyRot = m.Yaw, m.Yaw
		m.YHeadRotO, m.YBodyRotO = m.Yaw, m.Yaw
	}
	if f, ok := t["FallDistance"].(float64); ok && !math.IsNaN(f) {
		m.FallDistance = f
	}
	m.OnGround = nbtBool(t["OnGround"])
	if n, ok := nbtInt(t["Air"]); ok {
		m.AirSupply = n
	}
	if u, ok := t["UUID"].([]int32); ok && len(u) == 4 {
		for i, w := range u {
			m.UUID[i*4], m.UUID[i*4+1], m.UUID[i*4+2], m.UUID[i*4+3] = byte(w>>24), byte(w>>16), byte(w>>8), byte(w)
		}
	}
	if h, ok := t["Health"].(float32); ok {
		m.Health = h
	}
	if n, ok := nbtInt(t["Age"]); ok {
		m.Age = n
	}
	if n, ok := nbtInt(t["ForcedAge"]); ok {
		m.ForcedAge = n
	}
	if n, ok := nbtInt(t["InLove"]); ok {
		m.LoveTime = n
	}
	m.AgeLocked = nbtBool(t["AgeLocked"])
	m.Persistent = nbtBool(t["PersistenceRequired"])
	m.NoAI = nbtBool(t["NoAI"])
	m.NoGravity = nbtBool(t["NoGravity"])
	switch k := m.Kind.(type) {
	case *SheepData:
		k.Sheared = nbtBool(t["Sheared"])
		if n, ok := nbtInt(t["Color"]); ok {
			k.Color = dyeName(n)
		}
	case *ChickenData:
		if n, ok := nbtInt(t["EggLayTime"]); ok {
			k.EggTime = n
		}
	}
	if _, _, _, _, ok := m.variantData(); ok {
		if s, ok := t["variant"].(string); ok && len(s) > 10 {
			m.SetVariant(s[len("minecraft:"):])
		}
		if s, ok := t["sound_variant"].(string); ok && len(s) > 10 {
			m.SoundVariant = s[len("minecraft:"):]
		}
	}
	m.FirstTick = true
}
