package command

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/loot"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 引数の解析。値の型:
//   bool → bool / integer → int32 / long → int64 / float → float32 / double → float64 / string → string
//   entity・game_profile → *Selector / score_holder → *ScoreHolderArg / vec3・block_pos・vec2・column_pos・rotation → *Coordinates
//   block_state・predicate → *BlockArg / item_stack・predicate → *ItemArg / component・message → Msg(message は *MessageArg)
//   nbt_compound_tag → map[string]any / nbt_tag → any / nbt_path → *NbtPath / time → int32 / range → *floatRange

func parseArgument(n *Node, r *Reader, src *Source) (any, *SyntaxError) {
	switch n.Parser {
	case ArgBool:
		v, err := r.ReadBool()
		if err != nil {
			return nil, err
		}
		return v, nil
	case ArgInteger:
		start := r.Pos
		v, err := r.ReadInt()
		if err != nil {
			return nil, err
		}
		if float64(v) < n.Min {
			r.Pos = start
			return nil, r.Err("argument.integer.low", int32(n.Min), v)
		}
		if float64(v) > n.Max {
			r.Pos = start
			return nil, r.Err("argument.integer.big", int32(n.Max), v)
		}
		return v, nil
	case ArgLong:
		start := r.Pos
		v, err := r.ReadLong()
		if err != nil {
			return nil, err
		}
		if float64(v) < n.Min {
			r.Pos = start
			return nil, r.Err("argument.long.low", int64(n.Min), v)
		}
		if float64(v) > n.Max {
			r.Pos = start
			return nil, r.Err("argument.long.big", int64(n.Max), v)
		}
		return v, nil
	case ArgFloat:
		start := r.Pos
		v, err := r.ReadFloat()
		if err != nil {
			return nil, err
		}
		if float64(v) < n.Min {
			r.Pos = start
			return nil, r.Err("argument.float.low", float32(n.Min), v)
		}
		if float64(v) > n.Max {
			r.Pos = start
			return nil, r.Err("argument.float.big", float32(n.Max), v)
		}
		return v, nil
	case ArgDouble:
		start := r.Pos
		v, err := r.ReadDouble()
		if err != nil {
			return nil, err
		}
		if v < n.Min {
			r.Pos = start
			return nil, r.Err("argument.double.low", n.Min, v)
		}
		if v > n.Max {
			r.Pos = start
			return nil, r.Err("argument.double.big", n.Max, v)
		}
		return v, nil
	case ArgString:
		switch n.StrKind {
		case 0:
			return r.ReadUnquoted(), nil
		case 1:
			s, err := r.ReadString()
			if err != nil {
				return nil, err
			}
			return s, nil
		}
		s := r.Remaining()
		r.Pos = len(r.In)
		return s, nil
	case ArgEntity:
		return parseSelector(r, n.Flags&1 != 0, n.Flags&2 != 0, src)
	case ArgGameProfile:
		return parseProfile(r, src)
	case ArgBlockPos:
		return parseBlockPos(r)
	case ArgColumnPos:
		return parseColumnPos(r)
	case ArgVec3:
		return parseVec3(r, true)
	case ArgVec2:
		return parseVec2(r, true)
	case ArgRotation:
		return parseRotation(r)
	case ArgAngle:
		return parseAngle(r)
	case ArgBlockState:
		return parseBlock(r, false)
	case ArgBlockPredicate:
		return parseBlock(r, true)
	case ArgItemStack:
		return parseItem(r, false)
	case ArgItemPredicate:
		return parseItem(r, true)
	case ArgColor:
		return parseTeamColor(r)
	case ArgHexColor:
		return parseHexColor(r)
	case ArgComponent:
		return parseComponentArg(r)
	case ArgStyle:
		return parseStyleArg(r)
	case ArgMessage:
		return parseMessage(r, src)
	case ArgNbtCompound:
		return parseCompoundArg(r)
	case ArgNbtTag:
		return parseNbtTagArg(r)
	case ArgNbtPath:
		return parseNbtPath(r)
	case ArgObjective:
		return r.ReadUnquoted(), nil
	case ArgCriteria:
		return parseCriteria(r)
	case ArgOperation:
		return parseOperation(r)
	case ArgParticle:
		return parseParticle(r)
	case ArgScoreboardSlot:
		return parseSlotName(r)
	case ArgScoreHolder:
		return parseScoreHolder(r, n.Flags&1 != 0, src)
	case ArgSwizzle:
		return parseSwizzle(r)
	case ArgTeam:
		return r.ReadUnquoted(), nil
	case ArgItemSlot:
		return parseSlotArg(r, false)
	case ArgItemSlots:
		return parseSlotArg(r, true)
	case ArgResourceLoc:
		return readResourceLocation(r)
	case ArgFunction:
		return parseFunctionArg(r)
	case ArgEntityAnchor:
		start := r.Pos
		s := r.ReadUnquoted()
		switch s {
		case "feet":
			return 0, nil
		case "eyes":
			return 1, nil
		}
		r.Pos = start
		return nil, r.Err("argument.anchor.invalid", s)
	case ArgIntRange:
		return readFloatRange(r, true)
	case ArgFloatRange:
		return readFloatRange(r, false)
	case ArgDimension:
		start := r.Pos
		id, err := readResourceLocation(r)
		if err != nil {
			return nil, err
		}
		if !knownDimension(id) {
			_ = start
			return nil, fail("argument.dimension.invalid", id)
		}
		return id, nil
	case ArgGameMode:
		s := r.ReadUnquoted()
		m, ok := gameModeByName(s)
		if !ok {
			return nil, r.Err("argument.gamemode.invalid", s)
		}
		return m, nil
	case ArgTime:
		return parseTimeArg(r, int32(n.Min))
	case ArgResourceOrTag, ArgResourceOrTagK:
		return parseResourceOrTag(r, n.Registry)
	case ArgResource, ArgResourceKey:
		return parseResource(r, n.Registry)
	case ArgResourceSel:
		return parseResourceSelector(r, n.Registry)
	case ArgMirror, ArgRotationT, ArgHeightmap, ArgSwing:
		return parseEnumArg(r, n.Parser)
	case ArgLootTable:
		v, err := parseResourceOrInline(r)
		if id, ok := v.(string); ok && err == nil && !loot.HasAnyTable(id) {
			return nil, r.Err("argument.resource_or_id.no_such_element", id, "minecraft:loot_table")
		}
		return v, err
	case ArgLootModifier, ArgLootPredicate:
		// データパックが無いので、組み込みの修飾子・述語の id は存在しない(ResourceOrIdArgument)。
		v, err := parseResourceOrInline(r)
		if id, ok := v.(string); ok && err == nil {
			reg := "minecraft:item_modifier"
			if n.Parser == ArgLootPredicate {
				reg = "minecraft:predicate"
			}
			return nil, r.Err("argument.resource_or_id.no_such_element", id, reg)
		}
		return v, err
	case ArgDialog, ArgFeature:
		return parseResourceOrInline(r)
	case ArgCtxFloat, ArgCtxInt:
		// ResourceOrIdArgument の文法は「id、だめならインライン値」の順。数字も id の文字なので 2.5 は minecraft:2.5 になる。
		if r.CanRead() {
			p0 := r.Pos
			for r.CanRead() && isIDChar(r.Peek()) {
				r.Skip()
			}
			word := r.Pos > p0 && (!r.CanRead() || r.Peek() == ' ')
			r.Pos = p0
			if word {
				{
					id, err := readResourceLocation(r)
					if err != nil {
						return nil, err
					}
					set, reg := builtinCtxFloatIds, "minecraft:context_float_provider"
					if n.Parser == ArgCtxInt {
						set, reg = builtinCtxIntIds, "minecraft:context_int_provider"
					}
					if !set[id] {
						return nil, r.Err("argument.resource_or_id.no_such_element", id, reg)
					}
					return id, nil
				}
			}
		}
		return parseNbtTagArg(r)
	case ArgSlotSource:
		return parseSlotSource(r)
	case ArgUUID:
		start := r.Pos
		for r.CanRead() && r.Peek() != ' ' {
			r.Skip()
		}
		u, ok := parseUUID(r.In[start:r.Pos])
		if !ok {
			r.Pos = start
			return nil, r.Err("argument.uuid.invalid")
		}
		return u, nil
	}
	return nil, r.Err("command.unknown.argument")
}

func isIDChar(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c == '_' || c == ':' || c == '/' || c == '.' || c == '-'
}

// readResourceLocation は ResourceLocation.read(minecraft: は省略時に補う)。
func readResourceLocation(r *Reader) (string, *SyntaxError) {
	start := r.Pos
	for r.CanRead() && isIDChar(r.Peek()) {
		r.Skip()
	}
	s := r.In[start:r.Pos]
	ns, path := "minecraft", s
	if i := strings.IndexByte(s, ':'); i >= 0 {
		ns, path = s[:i], s[i+1:]
	}
	valid := path != "" || !strings.Contains(s, ":")
	for i := 0; i < len(ns); i++ {
		c := ns[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c == '_' || c == '.' || c == '-') {
			valid = false
		}
	}
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c == ':' {
			valid = false
		}
	}
	if !valid {
		r.Pos = start
		return "", r.Err("argument.id.invalid")
	}
	return ns + ":" + path, nil
}

func uuidString(u [16]byte) string {
	return fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		u[0], u[1], u[2], u[3], u[4], u[5], u[6], u[7], u[8], u[9], u[10], u[11], u[12], u[13], u[14], u[15])
}

// --- レジストリ ---

// registryHas は登録簿に ID があるか。
// 組み込みのデータ駆動の登録簿(時計とタイムライン)。
var staticRegistries = map[string]map[string]bool{
	"minecraft:world_clock": {"minecraft:overworld": true, "minecraft:the_end": true},
	"minecraft:timeline":    {"minecraft:day": true, "minecraft:early_game": true, "minecraft:moon": true, "minecraft:villager_schedule": true},
}

// registryKnown はその登録簿の中身を全部知っているか(知らないものは引数の段階では確かめない)。
func registryKnown(reg string) bool {
	if _, ok := staticRegistries[reg]; ok {
		return true
	}
	if m, ok := vanilla.Registries[reg]; ok && len(m) > 0 {
		return true
	}
	if m, ok := registry.Entries[reg]; ok && len(m) > 0 {
		return true
	}
	return false
}

func registryHas(reg, id string) bool {
	if m, ok := staticRegistries[reg]; ok {
		return m[id]
	}
	if m, ok := vanilla.Registries[reg]; ok {
		_, ok := m[id]
		return ok
	}
	if m, ok := registry.Entries[reg]; ok {
		_, ok := m[id]
		return ok
	}
	return false
}

// Registry 名の別名(ResourceKey の登録簿名 → このプロジェクトの表)。
func registryHasKey(reg, id string) bool {
	switch reg {
	case "minecraft:worldgen/biome":
		return registryHas(reg, id)
	}
	return registryHas(reg, id)
}

var entityTags = map[string][]string{}

func tagExists(reg, id string) bool {
	_, ok := entityTags[id]
	return ok
}
func tagContains(reg, id, member string) bool {
	for _, m := range entityTags[id] {
		if m == member {
			return true
		}
	}
	return false
}

func knownDimension(id string) bool {
	switch id {
	case "minecraft:overworld", "minecraft:the_nether", "minecraft:the_end":
		return true
	}
	return false
}

// --- 時間 ---

func parseTimeArg(r *Reader, min int32) (any, *SyntaxError) {
	v, err := r.ReadFloat()
	if err != nil {
		return nil, err
	}
	unit := r.ReadUnquoted()
	var factor float32
	switch unit {
	case "d":
		factor = 24000
	case "s":
		factor = 20
	case "t", "":
		factor = 1
	default:
		return nil, r.Err("argument.time.invalid_unit")
	}
	t := int32(math.Floor(float64(v*factor) + 0.5))
	if t < min {
		return nil, r.Err("argument.time.tick_count_too_low", min, t)
	}
	return t, nil
}

// javaFloat は Float.toString。
// JavaFloat / JavaDouble は Java の Float.toString / Double.toString と同じ書き方。
func JavaFloat(f float32) string  { return javaFloat(f) }
func JavaDouble(f float64) string { return javaFmt(f, 64) }

func javaFloat(f float32) string {
	return javaFmt(float64(f), 32)
}

// javaDouble は Double.toString。
func javaDouble(f float64) string {
	return javaFmt(f, 64)
}

func javaFmt(f float64, bits int) string {
	if math.IsNaN(f) {
		return "NaN"
	}
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	if math.IsInf(f, -1) {
		return "-Infinity"
	}
	if f == 0 {
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	abs := math.Abs(f)
	if abs >= 1e-3 && abs < 1e7 {
		s := strconv.FormatFloat(f, 'f', -1, bits)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	s := strconv.FormatFloat(f, 'e', -1, bits) // 1.2345e+10
	mant, exp, _ := strings.Cut(s, "e")
	if !strings.Contains(mant, ".") {
		mant += ".0"
	}
	e, _ := strconv.Atoi(exp)
	return mant + "E" + strconv.Itoa(e)
}

// formatFixed は %.Nf(Java の %f と同じ丸め=HALF_UP に近づけるため、strconv の最短表現でなく十進展開を使う)。
func formatFixed(v float64, n int) string {
	return strconv.FormatFloat(v, 'f', n, 64)
}

func strconvItoa(i int) string { return strconv.Itoa(i) }
