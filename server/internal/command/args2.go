package command

import (
	"sort"
	"strconv"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// ProfileArg は game_profile(セレクターか名前)。
type ProfileArg struct {
	Sel  *Selector
	Name string
}

func parseProfile(r *Reader, src *Source) (any, *SyntaxError) {
	if r.CanRead() && r.Peek() == '@' {
		// GameProfileArgument.parse: カーソルを戻さずに(セレクタの終わりで)players only のエラーを出す。
		sel, err := parseSelector(r, false, false, src)
		if err != nil {
			return nil, err
		}
		if sel.includesEntities {
			return nil, r.Err("argument.player.entities")
		}
		return &ProfileArg{Sel: sel}, nil
	}
	start := r.Pos
	for r.CanRead() && r.Peek() != ' ' {
		r.Skip()
	}
	name := r.In[start:r.Pos]
	if name == "" {
		r.Pos = start
		return nil, r.Err("argument.entity.invalid")
	}
	return &ProfileArg{Name: name}, nil
}

// parseAngle は AngleArgument(`~` 相対可)。
type AngleArg struct {
	rel bool
	v   float32
}

func (a AngleArg) Get(cur float32) float32 {
	if a.rel {
		return float32(wrapDegrees(float64(cur + a.v)))
	}
	return float32(wrapDegrees(float64(a.v)))
}

func parseAngle(r *Reader) (any, *SyntaxError) {
	if !r.CanRead() {
		return nil, r.Err("argument.angle.incomplete")
	}
	rel := isRelative(r)
	var v float32
	if r.CanRead() && r.Peek() != ' ' {
		f, err := r.ReadFloat()
		if err != nil {
			return nil, err
		}
		v = f
	} else if !rel {
		return nil, r.Err("argument.angle.incomplete")
	}
	return AngleArg{rel, v}, nil
}

// --- ブロック・アイテム ---

// BlockArg は block_state / block_predicate。
type BlockArg struct {
	Name  string // minecraft:stone
	State int32  // タグでなければ状態番号(指定されたプロパティを既定に重ねたもの)
	Props map[string]string
	NBT   map[string]any
	Tag   string // #タグ(述語のとき)
}

func parseBlock(r *Reader, allowTag bool) (any, *SyntaxError) {
	start := r.Pos
	b := &BlockArg{}
	if allowTag && r.CanRead() && r.Peek() == '#' {
		r.Skip()
		id, err := readResourceLocation(r)
		if err != nil {
			return nil, err
		}
		b.Tag = id
		if !blockTagExists(id) {
			r.Pos = start
			return nil, r.Err("arguments.block.tag.unknown", id)
		}
	} else {
		idStart := r.Pos
		id, err := readResourceLocation(r)
		if err != nil {
			return nil, err
		}
		blk := blockstate.Blocks[id]
		if blk == nil {
			r.Pos = idStart
			return nil, r.Err("argument.block.id.invalid", id)
		}
		b.Name = id
		b.State = blk.Default
	}
	if r.CanRead() && r.Peek() == '[' {
		r.Skip()
		if err := parseBlockProps(r, b); err != nil {
			return nil, err
		}
	}
	if r.CanRead() && r.Peek() == '{' {
		m, err := parseCompoundSNBT(r)
		if err != nil {
			return nil, err
		}
		b.NBT = m
	}
	if b.Tag == "" && len(b.Props) > 0 {
		id, ok := blockstate.ID(b.Name, b.Props)
		if ok {
			b.State = id
		}
	}
	return b, nil
}

func blockTagExists(id string) bool { return false }

func parseBlockProps(r *Reader, b *BlockArg) *SyntaxError {
	r.SkipWhitespace()
	b.Props = map[string]string{}
	valid := map[string][]string{}
	if b.Tag == "" {
		blk := blockstate.Blocks[b.Name]
		for _, k := range blk.Props {
			valid[k] = nil
		}
		for id := blk.MinID; id <= blk.MaxID; id++ {
			for k, v := range blockstate.States[id].Props {
				found := false
				for _, e := range valid[k] {
					if e == v {
						found = true
					}
				}
				if !found {
					valid[k] = append(valid[k], v)
				}
			}
		}
	}
	for r.CanRead() && r.Peek() != ']' {
		r.SkipWhitespace()
		start := r.Pos
		key, err := r.ReadString()
		if err != nil {
			return err
		}
		if b.Tag == "" {
			if _, ok := valid[key]; !ok {
				r.Pos = start
				return r.Err("argument.block.property.unknown", b.Name, key)
			}
		}
		if _, dup := b.Props[key]; dup {
			r.Pos = start
			return r.Err("argument.block.property.duplicate", key, b.Name)
		}
		r.SkipWhitespace()
		if !r.CanRead() || r.Peek() != '=' {
			r.Pos = start
			return r.Err("argument.block.property.novalue", key, b.Name)
		}
		r.Skip()
		r.SkipWhitespace()
		vstart := r.Pos
		val, err := r.ReadString()
		if err != nil {
			return err
		}
		if b.Tag == "" {
			ok := false
			for _, e := range valid[key] {
				if e == val {
					ok = true
				}
			}
			if !ok {
				r.Pos = vstart
				return r.Err("argument.block.property.invalid", b.Name, val, key)
			}
		}
		b.Props[key] = val
		r.SkipWhitespace()
		if r.CanRead() {
			if r.Peek() == ',' {
				r.Skip()
				continue
			}
			if r.Peek() == ']' {
				break
			}
			return r.Err("argument.block.property.unclosed")
		}
	}
	if r.CanRead() && r.Peek() == ']' {
		r.Skip()
		return nil
	}
	return r.Err("argument.block.property.unclosed")
}

// ItemArg は item_stack / item_predicate。
type ItemArg struct {
	ID         int32
	Name       string
	Components map[string]any
	Tag        string
	Any        bool // item_predicate の "*"
	Raw        string
}

func parseItem(r *Reader, pred bool) (any, *SyntaxError) {
	it := &ItemArg{}
	start := r.Pos
	switch {
	case pred && r.CanRead() && r.Peek() == '*':
		r.Skip()
		it.Any = true
	case pred && r.CanRead() && r.Peek() == '#':
		r.Skip()
		id, err := readResourceLocation(r)
		if err != nil {
			return nil, err
		}
		it.Tag = id
		if !itemTagExists(id) {
			r.Pos = start
			return nil, r.Err("arguments.item.tag.unknown", id)
		}
	default:
		id, err := readResourceLocation(r)
		if err != nil {
			return nil, err
		}
		n, ok := vanilla.Registries["minecraft:item"][id]
		if !ok {
			r.Pos = start
			return nil, r.Err("argument.item.id.invalid", id)
		}
		it.ID, it.Name = n, id
	}
	if r.CanRead() && r.Peek() == '[' {
		r.Skip()
		comps := map[string]any{}
		r.SkipWhitespace()
		for r.CanRead() && r.Peek() != ']' {
			r.SkipWhitespace()
			cs := r.Pos
			neg := false
			if r.CanRead() && r.Peek() == '!' {
				r.Skip()
				neg = true
			}
			if pred {
				// 述語は ~ ! | = を含む自由な形。閉じかっこまで読み飛ばす
				depth := 0
				for r.CanRead() {
					c := r.Peek()
					if c == '{' || c == '[' {
						depth++
					} else if c == '}' || c == ']' {
						if depth == 0 {
							break
						}
						depth--
					} else if c == ',' && depth == 0 {
						break
					}
					r.Skip()
				}
				_ = neg
			} else {
				id, err := readResourceLocation(r)
				if err != nil {
					r.Pos = cs
					return nil, r.Err("arguments.item.component.expected")
				}
				if !registryHas("minecraft:data_component_type", id) {
					r.Pos = cs
					return nil, r.Err("arguments.item.component.unknown", id)
				}
				if _, dup := comps[id]; dup {
					r.Pos = cs
					return nil, r.Err("arguments.item.component.repeated", id)
				}
				if neg {
					comps[id] = nil
				} else {
					r.SkipWhitespace()
					if err := r.Expect('='); err != nil {
						return nil, err
					}
					r.SkipWhitespace()
					v, err := parseSNBTValue(r)
					if err != nil {
						return nil, err
					}
					comps[id] = v
				}
			}
			r.SkipWhitespace()
			if r.CanRead() && r.Peek() == ',' {
				r.Skip()
				continue
			}
			break
		}
		if err := r.Expect(']'); err != nil {
			return nil, err
		}
		it.Components = comps
	}
	it.Raw = r.In[start:r.Pos]
	return it, nil
}

func itemTagExists(id string) bool { return false }

// --- チーム色・色 ---

var chatColors = []string{"black", "dark_blue", "dark_green", "dark_aqua", "dark_red", "dark_purple", "gold", "gray",
	"dark_gray", "blue", "green", "aqua", "red", "light_purple", "yellow", "white"}

func parseTeamColor(r *Reader) (any, *SyntaxError) {
	s := r.ReadUnquoted()
	if s == "reset" {
		return s, nil
	}
	for _, c := range chatColors {
		if c == s {
			return s, nil
		}
	}
	return nil, r.Err("argument.color.invalid", s)
}

func parseHexColor(r *Reader) (any, *SyntaxError) {
	start := r.Pos
	s := r.ReadUnquoted()
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	r.Pos = start
	for r.CanRead() && r.Peek() != ' ' {
		r.Skip()
	}
	raw := r.In[start:r.Pos]
	h := strings.TrimPrefix(raw, "#")
	if len(h) != 6 && len(h) != 8 && len(h) != 3 {
		r.Pos = start
		return nil, r.Err("argument.hexcolor.invalid", raw)
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		r.Pos = start
		return nil, r.Err("argument.hexcolor.invalid", raw)
	}
	return int32(v), nil
}

// --- 文章 ---

func parseComponentArg(r *Reader) (any, *SyntaxError) {
	start := r.Pos
	v, err := parseSNBTValue(r)
	if err != nil {
		return nil, err
	}
	m, ok := snbtToComponent(v)
	if !ok {
		s := r.In[start:r.Pos]
		r.Pos = start
		return nil, r.Err("argument.component.invalid", s)
	}
	return m, nil
}

func snbtToComponent(v any) (Msg, bool) {
	switch x := v.(type) {
	case string:
		return Msg{"text": x}, true
	case int8, int16, int32, int64, float32, float64:
		return Msg{"text": plainScalar(x)}, true
	case map[string]any:
		return Msg(x), true
	case []any:
		if len(x) == 0 {
			return Msg{"text": ""}, true
		}
		first, ok := snbtToComponent(x[0])
		if !ok {
			return nil, false
		}
		var extra []any
		for _, e := range x[1:] {
			c, ok := snbtToComponent(e)
			if !ok {
				return nil, false
			}
			extra = append(extra, c)
		}
		out := Msg{}
		for k, vv := range first {
			out[k] = vv
		}
		if len(extra) > 0 {
			if old, ok := out["extra"].([]any); ok {
				extra = append(old, extra...)
			}
			out["extra"] = extra
		}
		return out, true
	}
	return nil, false
}

func plainScalar(v any) string {
	switch x := v.(type) {
	case int8:
		return strconv.Itoa(int(x))
	case int16:
		return strconv.Itoa(int(x))
	case int32:
		return strconv.Itoa(int(x))
	case int64:
		return strconv.FormatInt(x, 10)
	case float32:
		return javaFloat(x)
	case float64:
		return javaDouble(x)
	}
	return ""
}

func parseStyleArg(r *Reader) (any, *SyntaxError) {
	start := r.Pos
	v, err := parseSNBTValue(r)
	if err != nil {
		return nil, err
	}
	m, ok := v.(map[string]any)
	if !ok {
		s := r.In[start:r.Pos]
		r.Pos = start
		return nil, r.Err("argument.style.invalid", s)
	}
	return Msg(m), nil
}

// MessageArg は message(@セレクターを含みうる文章)。
type MessageArg struct {
	Text  string
	Parts []msgPart
}

type msgPart struct {
	start, end int
	sel        *Selector
}

func parseMessage(r *Reader, src *Source) (any, *SyntaxError) {
	text := r.Remaining()
	base := r.Pos
	m := &MessageArg{Text: text}
	for r.CanRead() {
		if r.Peek() == '@' {
			ps := r.Pos
			p := &selParser{r: r, sel: &Selector{maxResults: maxResultsAll}, src: src}
			sel, err := p.parse()
			if err != nil {
				if err.Key == "argument.entity.selector.missing" || err.Key == "argument.entity.selector.unknown" {
					r.Pos = ps + 1
					continue
				}
				return nil, err
			}
			m.Parts = append(m.Parts, msgPart{ps - base, r.Pos - base, sel})
		} else {
			r.Skip()
		}
	}
	return m, nil
}

// Resolve は文章を組み立てる(セレクターは名前の並びに置き換える)。
func (m *MessageArg) Resolve(src *Source, allowSelectors bool) (Msg, error) {
	if !allowSelectors || len(m.Parts) == 0 {
		return Msg{"text": m.Text}, nil
	}
	var extra []any
	pos := 0
	for _, p := range m.Parts {
		ents, err := p.sel.Find(src)
		if err != nil {
			return nil, err
		}
		if len(ents) == 0 {
			continue
		}
		if pos < p.start {
			extra = append(extra, Msg{"text": m.Text[pos:p.start]})
		}
		extra = append(extra, joinNames(ents))
		pos = p.end
	}
	if pos < len(m.Text) {
		extra = append(extra, Msg{"text": m.Text[pos:]})
	}
	return Msg{"text": "", "extra": extra}, nil
}

// joinNames は ComponentUtils.formatList(…, getDisplayName)。
func joinNames(es []Entity) Msg {
	var parts []any
	for i, e := range es {
		if i > 0 {
			parts = append(parts, Msg{"text": ", ", "color": "gray"})
		}
		parts = append(parts, e.DisplayName())
	}
	if len(parts) == 1 {
		return parts[0].(Msg)
	}
	return Msg{"text": "", "extra": parts}
}

func parseCompoundArg(r *Reader) (any, *SyntaxError) {
	m, err := parseCompoundSNBT(r)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func parseNbtTagArg(r *Reader) (any, *SyntaxError) {
	return parseSNBTValue(r)
}

// --- 目標・演算・その他 ---

func parseCriteria(r *Reader) (any, *SyntaxError) {
	start := r.Pos
	for r.CanRead() && r.Peek() != ' ' {
		r.Skip()
	}
	s := r.In[start:r.Pos]
	if !validCriteria(s) {
		r.Pos = start
		return nil, r.Err("argument.criteria.invalid", s)
	}
	return s, nil
}

var simpleCriteria = map[string]bool{"dummy": true, "trigger": true, "deathCount": true, "playerKillCount": true,
	"totalKillCount": true, "health": true, "food": true, "air": true, "armor": true, "xp": true, "level": true}

func validCriteria(s string) bool {
	if simpleCriteria[s] {
		return true
	}
	for _, c := range chatColors {
		if s == "teamkill."+c || s == "killedByTeam."+c {
			return true
		}
	}
	// minecraft.<stat type>:minecraft.<id>
	if i := strings.IndexByte(s, ':'); i > 0 {
		t := strings.Replace(s[:i], ".", ":", 1)
		switch t {
		case "minecraft:custom", "minecraft:mined", "minecraft:crafted", "minecraft:used", "minecraft:broken",
			"minecraft:picked_up", "minecraft:dropped", "minecraft:killed", "minecraft:killed_by":
			return true
		}
	}
	return false
}

var operations = []string{"=", "+=", "-=", "*=", "/=", "%=", "<", ">", "><"}

func parseOperation(r *Reader) (any, *SyntaxError) {
	if !r.CanRead() {
		return nil, r.Err("arguments.operation.invalid")
	}
	start := r.Pos
	for r.CanRead() && r.Peek() != ' ' {
		r.Skip()
	}
	s := r.In[start:r.Pos]
	for _, o := range operations {
		if o == s {
			return s, nil
		}
	}
	return nil, fail("arguments.operation.invalid")
}

var scoreboardSlots = []string{"list", "sidebar", "below_name", "sidebar.team.black", "sidebar.team.dark_blue", "sidebar.team.dark_green",
	"sidebar.team.dark_aqua", "sidebar.team.dark_red", "sidebar.team.dark_purple", "sidebar.team.gold", "sidebar.team.gray",
	"sidebar.team.dark_gray", "sidebar.team.blue", "sidebar.team.green", "sidebar.team.aqua", "sidebar.team.red",
	"sidebar.team.light_purple", "sidebar.team.yellow", "sidebar.team.white"}

func parseSlotName(r *Reader) (any, *SyntaxError) {
	s := r.ReadUnquoted()
	for _, n := range scoreboardSlots {
		if n == s {
			return s, nil
		}
	}
	return nil, r.Err("argument.scoreboardDisplaySlot.invalid", s)
}

// ScoreHolderArg は score_holder。
type ScoreHolderArg struct {
	Sel      *Selector
	Name     string
	Wildcard bool
}

func parseScoreHolder(r *Reader, multiple bool, src *Source) (any, *SyntaxError) {
	if r.CanRead() && r.Peek() == '@' {
		sel, err := parseSelector(r, !multiple, false, src)
		if err != nil {
			return nil, err
		}
		return &ScoreHolderArg{Sel: sel}, nil
	}
	start := r.Pos
	for r.CanRead() && r.Peek() != ' ' {
		r.Skip()
	}
	name := r.In[start:r.Pos]
	if name == "*" {
		return &ScoreHolderArg{Wildcard: true}, nil
	}
	return &ScoreHolderArg{Name: name}, nil
}

func parseSwizzle(r *Reader) (any, *SyntaxError) {
	start := r.Pos
	s := r.ReadUnquoted()
	seen := map[rune]bool{}
	for _, c := range s {
		if (c != 'x' && c != 'y' && c != 'z') || seen[c] {
			r.Pos = start
			return nil, r.Err("arguments.swizzle.invalid")
		}
		seen[c] = true
	}
	return s, nil
}

func parseSlotArg(r *Reader, multiple bool) (any, *SyntaxError) {
	start := r.Pos
	s := r.ReadUnquoted()
	if s == "" {
		return nil, r.Err("slot.unknown", s)
	}
	if sl, ok := slotRanges[s]; ok && (multiple || len(sl) == 1) {
		if !multiple {
			return sl[0], nil
		}
		return s, nil
	}
	_ = start // SlotArgument.parse は readUnquotedString の後(トークンの終わり)でエラーにする
	return nil, r.Err("slot.unknown", s)
}

func validSlot(s string, multiple bool) bool {
	switch s {
	case "weapon", "weapon.mainhand", "weapon.offhand", "armor.head", "armor.chest", "armor.legs", "armor.feet",
		"armor.body", "saddle", "horse.chest", "player.cursor", "contents":
		return true
	}
	if multiple && (strings.HasSuffix(s, ".*") || s == "weapon.*" || s == "armor.*" || s == "container.*" || s == "hotbar.*" || s == "inventory.*" || s == "enderchest.*" || s == "villager.*" || s == "horse.*" || s == "player.crafting.*") {
		return true
	}
	for _, p := range []struct {
		pre string
		max int
	}{{"container.", 53}, {"hotbar.", 8}, {"inventory.", 26}, {"enderchest.", 26}, {"villager.", 7}, {"horse.", 14}, {"player.crafting.", 3}} {
		if strings.HasPrefix(s, p.pre) {
			n, err := strconv.Atoi(s[len(p.pre):])
			if err == nil && n >= 0 && n <= p.max {
				return true
			}
		}
	}
	return false
}

func parseFunctionArg(r *Reader) (any, *SyntaxError) {
	if r.CanRead() && r.Peek() == '#' {
		r.Skip()
		id, err := readResourceLocation(r)
		if err != nil {
			return nil, err
		}
		return "#" + id, nil
	}
	return readResourceLocation(r)
}

// ResourceArg は resource / resource_key / resource_or_tag の値。
type ResourceArg struct {
	ID  string
	Tag bool
	Reg string
}

func parseResource(r *Reader, reg string) (any, *SyntaxError) {
	id, err := readResourceLocation(r)
	if err != nil {
		return nil, err
	}
	// ResourceArgument.parse は読んだその場で登録簿を引く(なければ「Can't find element」を位置つきで)
	if registryKnown(reg) && !registryHas(reg, id) {
		return nil, r.Err("argument.resource.not_found", id, reg)
	}
	return &ResourceArg{ID: id, Reg: reg}, nil
}

func parseResourceOrTag(r *Reader, reg string) (any, *SyntaxError) {
	if r.CanRead() && r.Peek() == '#' {
		r.Skip()
		id, err := readResourceLocation(r)
		if err != nil {
			return nil, err
		}
		return &ResourceArg{ID: id, Tag: true, Reg: reg}, nil
	}
	return parseResource(r, reg)
}

func parseResourceSelector(r *Reader, reg string) (any, *SyntaxError) {
	start := r.Pos
	for r.CanRead() && r.Peek() != ' ' {
		r.Skip()
	}
	return &ResourceArg{ID: r.In[start:r.Pos], Reg: reg}, nil
}

func parseEnumArg(r *Reader, parser int) (any, *SyntaxError) {
	start := r.Pos
	s := r.ReadUnquoted()
	var opts []string
	switch parser {
	case ArgMirror:
		opts = []string{"none", "left_right", "front_back"}
	case ArgRotationT:
		opts = []string{"none", "clockwise_90", "180", "counterclockwise_90"}
	case ArgHeightmap:
		opts = []string{"world_surface", "motion_blocking", "motion_blocking_no_leaves", "ocean_floor"}
	case ArgSwing:
		opts = []string{"mainhand", "offhand"}
	}
	for _, o := range opts {
		if o == s {
			return s, nil
		}
	}
	r.Pos = start
	if parser == ArgSwing {
		return nil, r.Err("argument.swing_animation.invalid", s)
	}
	return nil, r.Err("argument.enum.invalid", s)
}

func parseResourceOrInline(r *Reader) (any, *SyntaxError) {
	if r.CanRead() && (r.Peek() == '{' || r.Peek() == '[') {
		return parseSNBTValue(r)
	}
	return readResourceLocation(r)
}

// parseParticle は ParticleArgument(種類とオプション)。
type ParticleArg struct {
	ID      string
	Options string
}

func parseParticle(r *Reader) (any, *SyntaxError) {
	start := r.Pos
	id, err := readResourceLocation(r)
	if err != nil {
		return nil, err
	}
	if !registryHas("minecraft:particle_type", id) {
		return nil, r.Err("particle.notFound", id)
	}
	p := &ParticleArg{ID: id}
	switch id {
	case "minecraft:block", "minecraft:block_marker", "minecraft:falling_dust", "minecraft:dust_pillar", "minecraft:block_crumble":
		if err := expectSpace(r); err != nil {
			return nil, err
		}
		if _, err := parseBlock(r, false); err != nil {
			return nil, err
		}
	case "minecraft:dust":
		if err := readNums(r, 4); err != nil {
			return nil, err
		}
	case "minecraft:dust_color_transition":
		if err := readNums(r, 7); err != nil {
			return nil, err
		}
	case "minecraft:item":
		if err := expectSpace(r); err != nil {
			return nil, err
		}
		if _, err := parseItem(r, false); err != nil {
			return nil, err
		}
	case "minecraft:sculk_charge":
		if err := readNums(r, 1); err != nil {
			return nil, err
		}
	case "minecraft:shriek":
		if err := expectSpace(r); err != nil {
			return nil, err
		}
		if _, err := r.ReadInt(); err != nil {
			return nil, err
		}
	case "minecraft:power":
		if err := readNums(r, 1); err != nil {
			return nil, err
		}
	case "minecraft:entity_effect", "minecraft:tinted_leaves", "minecraft:flash", "minecraft:dragon_breath":
		// 色(あれば)。r g b a か整数
	case "minecraft:trail":
		if err := readNums(r, 5); err != nil {
			return nil, err
		}
	case "minecraft:vibration":
		if err := readNums(r, 4); err != nil {
			return nil, err
		}
	}
	p.Options = r.In[start:r.Pos]
	return p, nil
}

func expectSpace(r *Reader) *SyntaxError {
	if err := r.Expect(' '); err != nil {
		return err
	}
	return nil
}

func readNums(r *Reader, n int) *SyntaxError {
	for i := 0; i < n; i++ {
		if err := expectSpace(r); err != nil {
			return err
		}
		if _, err := r.ReadDouble(); err != nil {
			return err
		}
	}
	return nil
}

// --- NBT パス ---

// NbtPath は nbt_path の解析結果(ノードの並び)。
type NbtPath struct {
	Raw   string
	Nodes []pathNode
}

type pathNode struct {
	kind   int // 0 root{filter}, 1 key, 2 key{filter}, 3 index, 4 all, 5 filter
	key    string
	filter map[string]any
	index  int
	end    int // 解析したあとの位置(見つからないときのエラーに出す、ここまでのパス)
}

func parseNbtPath(r *Reader) (any, *SyntaxError) {
	start := r.Pos
	p := &NbtPath{}
	first := true
	for r.CanRead() && r.Peek() != ' ' {
		if !first {
			c := r.Peek()
			if c != '[' && c != '.' {
				break
			}
			if c == '.' {
				r.Skip()
			}
		}
		if r.CanRead() && r.Peek() == '{' && first {
			f, err := parseCompoundSNBT(r)
			if err != nil {
				return nil, err
			}
			p.Nodes = append(p.Nodes, pathNode{kind: 0, filter: f})
		} else if r.CanRead() && r.Peek() == '[' {
			r.Skip()
			if !r.CanRead() {
				return nil, r.Err("arguments.nbtpath.node.invalid")
			}
			switch c := r.Peek(); {
			case c == '{':
				f, err := parseCompoundSNBT(r)
				if err != nil {
					return nil, err
				}
				if err := r.Expect(']'); err != nil {
					return nil, err
				}
				p.Nodes = append(p.Nodes, pathNode{kind: 5, filter: f})
			case c == ']':
				r.Skip()
				p.Nodes = append(p.Nodes, pathNode{kind: 4})
			default:
				i, err := r.ReadInt()
				if err != nil {
					return nil, err
				}
				if err := r.Expect(']'); err != nil {
					return nil, err
				}
				p.Nodes = append(p.Nodes, pathNode{kind: 3, index: int(i)})
			}
		} else {
			var key string
			if r.CanRead() && isQuote(r.Peek()) {
				k, err := r.ReadQuoted()
				if err != nil {
					return nil, err
				}
				key = k
			} else {
				st := r.Pos
				for r.CanRead() && !strings.ContainsRune(" .[]{}\"'", rune(r.Peek())) {
					r.Skip()
				}
				key = r.In[st:r.Pos]
			}
			if key == "" {
				return nil, r.Err("arguments.nbtpath.node.invalid")
			}
			if r.CanRead() && r.Peek() == '{' {
				f, err := parseCompoundSNBT(r)
				if err != nil {
					return nil, err
				}
				p.Nodes = append(p.Nodes, pathNode{kind: 2, key: key, filter: f})
			} else {
				p.Nodes = append(p.Nodes, pathNode{kind: 1, key: key})
			}
		}
		p.Nodes[len(p.Nodes)-1].end = r.Pos - start
		first = false
	}
	p.Raw = r.In[start:r.Pos]
	if len(p.Nodes) == 0 {
		return nil, r.Err("arguments.nbtpath.node.invalid")
	}
	return p, nil
}

func sortedKeys(m map[string]any) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}
