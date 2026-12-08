package server

import (
	"bytes"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// アイテムの部品(DataComponentType)の通信形式。
// stack.comp には保存形式(Codec → NBT)のまま入っているので、通信形式(StreamCodec)との変換をここに集める。
// 登録の番号は data_component_type、各 StreamCodec は javap で確認した。ここに無い部品は通信に載せない(読めない部品が来たらそこで読むのをやめる)。

type compCodec struct {
	name  string
	id    int32
	read  func(r *proto.R) (any, bool)
	write func(w *proto.W, v any) bool
}

var compCodecs = map[int32]*compCodec{}
var compByName = map[string]*compCodec{}

func regComp(name string, read func(r *proto.R) (any, bool), write func(w *proto.W, v any) bool) {
	full := "minecraft:" + name
	id, ok := vanilla.Registries["minecraft:data_component_type"][full]
	if !ok {
		panic("部品が無い: " + full)
	}
	c := &compCodec{name: full, id: id, read: read, write: write}
	compCodecs[id] = c
	compByName[full] = c
}

func numI32(v any) (int32, bool) {
	switch x := v.(type) {
	case int8:
		return int32(x), true
	case int16:
		return int32(x), true
	case int32:
		return x, true
	case int64:
		return int32(x), true
	}
	return 0, false
}

func numF32(v any) (float32, bool) {
	switch x := v.(type) {
	case float32:
		return x, true
	case float64:
		return float32(x), true
	}
	i, ok := numI32(v)
	return float32(i), ok
}

func boolB(b bool) int8 {
	if b {
		return 1
	}
	return 0
}

// 登録簿の名前 ⇔ 番号(静的な登録簿は vanilla、動的な登録簿は registry_data から)
func regID(reg, name string) (int32, bool) {
	if id, ok := vanilla.Registries[reg][name]; ok {
		return id, true
	}
	id, ok := registry.Entries[reg][name]
	return id, ok
}

func regName(reg string, id int32) (string, bool) {
	for n, i := range vanilla.Registries[reg] {
		if i == id {
			return n, true
		}
	}
	names := registryNames(reg)
	if id >= 0 && int(id) < len(names) && names[id] != "" {
		return names[id], true
	}
	return "", false
}

var dyeNames = []string{"white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray", "light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black"}

func dyeIndex(v any) (int32, bool) {
	s, _ := v.(string)
	for i, n := range dyeNames {
		if n == s {
			return int32(i), true
		}
	}
	return 0, false
}

var rarityNames = []string{"common", "uncommon", "rare", "epic"}

func readNetNBT(r *proto.R) (any, bool) {
	v, n, err := nbt.ReadNetworkAny(r.Peek())
	if err != nil {
		r.Err = err
		return nil, false
	}
	r.Skip(n)
	return v, true
}

func writeNetNBT(w *proto.W, v any) bool {
	var b bytes.Buffer
	if err := nbt.WriteNetworkAny(&b, v); err != nil {
		return false
	}
	w.Write(b.Bytes())
	return true
}

func varIntComp(name string) {
	regComp(name, func(r *proto.R) (any, bool) { return r.VarInt(), r.Err == nil }, func(w *proto.W, v any) bool {
		n, ok := numI32(v)
		if ok {
			w.VarInt(n)
		}
		return ok
	})
}

func unitComp(name string) {
	regComp(name, func(r *proto.R) (any, bool) { return map[string]any{}, true }, func(w *proto.W, v any) bool { return true })
}

func nbtComp(name string) { regComp(name, readNetNBT, writeNetNBT) }

func dyeComp(name string) {
	regComp(name, func(r *proto.R) (any, bool) {
		i := r.VarInt()
		if i < 0 || int(i) >= len(dyeNames) {
			return nil, false
		}
		return dyeNames[i], true
	}, func(w *proto.W, v any) bool {
		i, ok := dyeIndex(v)
		if ok {
			w.VarInt(i)
		}
		return ok
	})
}

func identComp(name string) {
	regComp(name, func(r *proto.R) (any, bool) { return r.String(), r.Err == nil }, func(w *proto.W, v any) bool {
		s, ok := v.(string)
		if ok {
			w.String(s)
		}
		return ok
	})
}

func enchantMapComp(name string) {
	regComp(name, func(r *proto.R) (any, bool) {
		names := registryNames("minecraft:enchantment")
		m := map[string]any{}
		for k := r.VarInt(); k > 0 && r.Err == nil; k-- {
			idx, lv := r.VarInt(), r.VarInt()
			if idx < 0 || int(idx) >= len(names) {
				return nil, false
			}
			m[names[idx]] = lv
		}
		return m, r.Err == nil
	}, func(w *proto.W, v any) bool {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			if _, ok := registry.Entries["minecraft:enchantment"][k]; ok {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		w.VarInt(int32(len(keys)))
		for _, k := range keys {
			lv, _ := numI32(m[k])
			w.VarInt(registry.Entries["minecraft:enchantment"][k])
			w.VarInt(lv)
		}
		return true
	})
}

// MobEffectInstance.STREAM_CODEC(効果の登録番号 + Details)
func writeEffect(w *proto.W, m map[string]any) bool {
	name, _ := m["id"].(string)
	id, ok := vanilla.Registries["minecraft:mob_effect"][name]
	if !ok {
		return false
	}
	w.VarInt(id)
	return writeEffectDetails(w, m)
}

func writeEffectDetails(w *proto.W, m map[string]any) bool {
	amp, _ := numI32(m["amplifier"])
	dur, _ := numI32(m["duration"])
	flag := func(k string, def bool) bool {
		if x, ok := numI32(m[k]); ok {
			return x != 0
		}
		return def
	}
	vis := flag("show_particles", true)
	w.VarInt(amp)
	w.VarInt(dur)
	w.Bool(flag("ambient", false))
	w.Bool(vis)
	w.Bool(flag("show_icon", vis))
	if h, ok := m["hidden_effect"].(map[string]any); ok {
		w.Bool(true)
		return writeEffectDetails(w, h)
	}
	w.Bool(false)
	return true
}

func readEffectDetails(r *proto.R, m map[string]any) {
	m["amplifier"] = int8(r.VarInt())
	m["duration"] = r.VarInt()
	m["ambient"] = boolB(r.Bool())
	m["show_particles"] = boolB(r.Bool())
	m["show_icon"] = boolB(r.Bool())
	if r.Bool() && r.Err == nil {
		h := map[string]any{}
		readEffectDetails(r, h)
		m["hidden_effect"] = h
	}
}

func init() {
	for _, n := range []string{"max_stack_size", "max_damage", "repair_cost", "ominous_bottle_amplifier", "map_id", "additional_trade_cost"} {
		varIntComp(n)
	}
	for _, n := range []string{"unbreakable", "glider"} {
		unitComp(n)
	}
	nbtComp("custom_data")
	nbtComp("bucket_entity_data")
	nbtComp("custom_name")
	nbtComp("item_name")
	for _, n := range []string{"item_model", "tooltip_style", "note_block_sound"} {
		identComp(n)
	}
	for _, n := range []string{"dye", "base_color"} {
		dyeComp(n)
	}
	enchantMapComp("stored_enchantments")

	regComp("lore", func(r *proto.R) (any, bool) {
		n := r.VarInt()
		if n < 0 || n > 256 {
			return nil, false
		}
		var l []any
		for ; n > 0; n-- {
			v, ok := readNetNBT(r)
			if !ok {
				return nil, false
			}
			l = append(l, v)
		}
		return nbt.Mixed(l), true
	}, func(w *proto.W, v any) bool {
		l, ok := v.([]any)
		l = unmixed(l)
		if !ok || len(l) > 256 {
			return false
		}
		var b proto.W
		for _, x := range l {
			if !writeNetNBT(&b, x) {
				return false
			}
		}
		w.VarInt(int32(len(l)))
		w.Write(b.Bytes())
		return true
	})
	regComp("rarity", func(r *proto.R) (any, bool) {
		i := r.VarInt()
		if i < 0 || int(i) >= len(rarityNames) {
			return nil, false
		}
		return rarityNames[i], true
	}, func(w *proto.W, v any) bool {
		s, _ := v.(string)
		for i, n := range rarityNames {
			if n == s {
				w.VarInt(int32(i))
				return true
			}
		}
		return false
	})
	regComp("enchantment_glint_override", func(r *proto.R) (any, bool) { return boolB(r.Bool()), r.Err == nil }, func(w *proto.W, v any) bool {
		n, ok := numI32(v)
		w.Bool(n != 0)
		return ok
	})
	for _, n := range []string{"minimum_attack_charge", "potion_duration_scale"} {
		regComp(n, func(r *proto.R) (any, bool) { return r.F32(), r.Err == nil }, func(w *proto.W, v any) bool {
			f, ok := numF32(v)
			w.F32(f)
			return ok
		})
	}
	regComp("dyed_color", func(r *proto.R) (any, bool) { return r.I32(), r.Err == nil }, func(w *proto.W, v any) bool {
		n, ok := numI32(v)
		w.I32(n)
		return ok
	})
	regComp("custom_model_data", func(r *proto.R) (any, bool) {
		m := map[string]any{}
		list := func(key string, rd func() any) {
			n := r.VarInt()
			if n <= 0 || r.Err != nil {
				return
			}
			var l []any
			for ; n > 0 && r.Err == nil; n-- {
				l = append(l, rd())
			}
			m[key] = l
		}
		list("floats", func() any { return r.F32() })
		list("flags", func() any { return boolB(r.Bool()) })
		list("strings", func() any { return r.String() })
		list("colors", func() any { return r.I32() })
		return m, r.Err == nil
	}, func(w *proto.W, v any) bool {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		list := func(key string, wr func(x any) bool) bool {
			l, _ := m[key].([]any)
			w.VarInt(int32(len(l)))
			for _, x := range l {
				if !wr(x) {
					return false
				}
			}
			return true
		}
		return list("floats", func(x any) bool { f, ok := numF32(x); w.F32(f); return ok }) &&
			list("flags", func(x any) bool { n, ok := numI32(x); w.Bool(n != 0); return ok }) &&
			list("strings", func(x any) bool { s, ok := x.(string); w.String(s); return ok }) &&
			list("colors", func(x any) bool { n, ok := numI32(x); w.I32(n); return ok })
	})
	regComp("tooltip_display", func(r *proto.R) (any, bool) {
		m := map[string]any{}
		if r.Bool() {
			m["hide_tooltip"] = int8(1)
		}
		var l []any
		for n := r.VarInt(); n > 0 && r.Err == nil; n-- {
			name, ok := regName("minecraft:data_component_type", r.VarInt())
			if !ok {
				return nil, false
			}
			l = append(l, name)
		}
		if len(l) > 0 {
			m["hidden_components"] = l
		}
		return m, r.Err == nil
	}, func(w *proto.W, v any) bool {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		h, _ := numI32(m["hide_tooltip"])
		w.Bool(h != 0)
		l, _ := m["hidden_components"].([]any)
		var ids []int32
		for _, x := range l {
			s, _ := x.(string)
			if id, ok := vanilla.Registries["minecraft:data_component_type"][s]; ok {
				ids = append(ids, id)
			}
		}
		w.VarInt(int32(len(ids)))
		for _, id := range ids {
			w.VarInt(id)
		}
		return true
	})
	// PotionContents.STREAM_CODEC: Optional<Holder<Potion>>, Optional<INT>, List<MobEffectInstance>, Optional<STRING_UTF8>
	regComp("potion_contents", func(r *proto.R) (any, bool) {
		m := map[string]any{}
		if r.Bool() {
			name, ok := regName("minecraft:potion", r.VarInt())
			if !ok {
				return nil, false
			}
			m["potion"] = name
		}
		if r.Bool() {
			m["custom_color"] = r.I32()
		}
		var l []any
		for n := r.VarInt(); n > 0 && r.Err == nil; n-- {
			name, ok := regName("minecraft:mob_effect", r.VarInt())
			if !ok {
				return nil, false
			}
			e := map[string]any{"id": name}
			readEffectDetails(r, e)
			l = append(l, e)
		}
		if len(l) > 0 {
			m["custom_effects"] = l
		}
		if r.Bool() {
			m["custom_name"] = r.String()
		}
		return m, r.Err == nil
	}, func(w *proto.W, v any) bool {
		var m map[string]any
		switch x := v.(type) {
		case string: // 名前だけの書き方(PotionContents.CODEC の別の読み方)
			m = map[string]any{"potion": x}
		case map[string]any:
			m = x
		default:
			return false
		}
		var b proto.W
		if name, ok := m["potion"].(string); ok {
			id, ok := vanilla.Registries["minecraft:potion"][name]
			if !ok {
				return false
			}
			b.Bool(true)
			b.VarInt(id)
		} else {
			b.Bool(false)
		}
		if c, ok := numI32(m["custom_color"]); ok {
			b.Bool(true)
			b.I32(c)
		} else {
			b.Bool(false)
		}
		l, _ := m["custom_effects"].([]any)
		b.VarInt(int32(len(l)))
		for _, x := range l {
			e, ok := x.(map[string]any)
			if !ok || !writeEffect(&b, e) {
				return false
			}
		}
		if s, ok := m["custom_name"].(string); ok {
			b.Bool(true)
			b.String(s)
		} else {
			b.Bool(false)
		}
		w.Write(b.Bytes())
		return true
	})
	// ArmorTrim.STREAM_CODEC: Holder<TrimMaterial>, Holder<TrimPattern>(登録済みなら 番号+1)
	regComp("trim", func(r *proto.R) (any, bool) {
		m := map[string]any{}
		for _, f := range [][2]string{{"material", "minecraft:trim_material"}, {"pattern", "minecraft:trim_pattern"}} {
			h := r.VarInt()
			if h <= 0 {
				return nil, false
			}
			name, ok := regName(f[1], h-1)
			if !ok {
				return nil, false
			}
			m[f[0]] = name
		}
		return m, r.Err == nil
	}, func(w *proto.W, v any) bool {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		var b proto.W
		for _, f := range [][2]string{{"material", "minecraft:trim_material"}, {"pattern", "minecraft:trim_pattern"}} {
			name, _ := m[f[0]].(string)
			id, ok := registry.Entries[f[1]][name]
			if !ok {
				return false
			}
			b.VarInt(id + 1)
		}
		w.Write(b.Bytes())
		return true
	})
	// BannerPatternLayers: List<(Holder<BannerPattern>, DyeColor)>。登録済みの模様は 番号+1。
	regComp("banner_patterns", func(r *proto.R) (any, bool) {
		var l []any
		for n := r.VarInt(); n > 0 && r.Err == nil; n-- {
			h := r.VarInt()
			if h <= 0 { // 直接の定義は扱わない
				return nil, false
			}
			name, ok := regName("minecraft:banner_pattern", h-1)
			if !ok {
				return nil, false
			}
			c := r.VarInt()
			if c < 0 || int(c) >= len(dyeNames) {
				return nil, false
			}
			l = append(l, map[string]any{"pattern": name, "color": dyeNames[c]})
		}
		return l, r.Err == nil
	}, func(w *proto.W, v any) bool {
		l, ok := v.([]any)
		if !ok {
			return false
		}
		var b proto.W
		for _, x := range l {
			m, ok := x.(map[string]any)
			if !ok {
				return false
			}
			name, _ := m["pattern"].(string)
			id, ok := registry.Entries["minecraft:banner_pattern"][name]
			if !ok {
				return false
			}
			c, ok := dyeIndex(m["color"])
			if !ok {
				return false
			}
			b.VarInt(id + 1)
			b.VarInt(c)
		}
		w.VarInt(int32(len(l)))
		w.Write(b.Bytes())
		return true
	})
}

// writeComps は stack.comp の部品のうち通信形式を持つものを(番号順に)書く。数も返すために先に組み立てる。
func encodeCompWire(comp string) (n int32, body []byte) {
	if comp == "" {
		return 0, nil
	}
	c := decodeComp(comp)
	type ent struct {
		id  int32
		raw []byte
	}
	var ents []ent
	for name, v := range c {
		cc := compByName[name]
		if cc == nil {
			continue
		}
		var b proto.W
		if !cc.write(&b, v) {
			continue
		}
		ents = append(ents, ent{cc.id, b.Bytes()})
	}
	sort.Slice(ents, func(i, j int) bool { return ents[i].id < ents[j].id })
	var out proto.W
	for _, e := range ents {
		out.VarInt(e.id)
		out.Write(e.raw)
	}
	return int32(len(ents)), out.Bytes()
}

// unmixed は nbt.Mixed で包んだ要素({"": 値})を元に戻す。
func unmixed(l []any) []any {
	out := make([]any, len(l))
	for i, x := range l {
		if m, ok := x.(map[string]any); ok && len(m) == 1 {
			if v, ok := m[""]; ok {
				x = v
			}
		}
		out[i] = x
	}
	return out
}
