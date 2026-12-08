package command

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/advancement"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
)

// EntitySelector / EntitySelectorParser / EntitySelectorOptions の移植。

type selOrder int

const (
	orderArbitrary selOrder = iota
	orderNearest
	orderFurthest
	orderRandom
)

type floatRange struct {
	min, max       float64
	hasMin, hasMax bool
}

func (r floatRange) matches(v float64) bool {
	return (!r.hasMin || v >= r.min) && (!r.hasMax || v <= r.max)
}

// Selector は解析した対象指定。
type Selector struct {
	maxResults       int
	includesEntities bool
	worldLimited     bool
	selfSelector     bool
	currentEntity    bool
	usesSelectors    bool
	order            selOrder

	x, y, z    *float64
	dx, dy, dz *float64
	distance   *floatRange
	xRot, yRot *floatRange
	level      *floatRange
	levelInt   bool

	playerName string
	uuid       *[16]byte

	filters []func(e Entity, s *Source, pos Vec3) bool // 追加の絞り込み

	typeFixed    string // type= で指定されたもの(inverted でないとき)
	typeInverted []string
	hasType      bool
	hasGamemode  bool
	hasTeamEq    bool
	hasNameEq    bool
	hasLimit     bool
	hasSort      bool
	hasScores    bool
	hasAdv       bool
	hasTeamNe    bool
	hasTypeInv   bool
	hasPredicate bool
}

const maxResultsAll = math.MaxInt32

func (s *Selector) MaxResults() int        { return s.maxResults }
func (s *Selector) IncludesEntities() bool { return s.includesEntities }
func (s *Selector) IsSelf() bool           { return s.selfSelector }
func (s *Selector) UsesSelectors() bool    { return s.usesSelectors }

type selParser struct {
	r       *Reader
	sel     *Selector
	src     *Source
	allowed bool
}

func parseSelector(r *Reader, single, playersOnly bool, src *Source) (*Selector, *SyntaxError) {
	p := &selParser{r: r, sel: &Selector{maxResults: maxResultsAll}, src: src}
	sel, err := p.parse()
	if err != nil {
		return nil, err
	}
	if sel.maxResults > 1 && single {
		r.Pos = 0
		if playersOnly {
			return nil, r.Err("argument.player.toomany")
		}
		return nil, r.Err("argument.entity.toomany")
	}
	if sel.includesEntities && playersOnly && !sel.selfSelector {
		r.Pos = 0
		return nil, r.Err("argument.player.entities")
	}
	return sel, nil
}

func (p *selParser) parse() (*Selector, *SyntaxError) {
	r := p.r
	if r.CanRead() && r.Peek() == '@' {
		r.Skip()
		if err := p.parseAt(); err != nil {
			return nil, err
		}
	} else if err := p.parseNameOrUUID(); err != nil {
		return nil, err
	}
	p.finalize()
	return p.sel, nil
}

func (p *selParser) finalize() {
	s := p.sel
	if s.hasType && !s.hasTypeInv && s.typeFixed != "" {
		// type= で型が決まっているので、プレイヤーだけの選択器でも他の型を取れる(バニラは type=player だと includesEntities=false)
	}
}

func (p *selParser) parseNameOrUUID() *SyntaxError {
	r := p.r
	start := r.Pos
	name, err := r.ReadString()
	if err != nil {
		return err
	}
	p.sel.maxResults = 1
	if u, ok := parseUUID(name); ok {
		p.sel.uuid = &u
		p.sel.includesEntities = true
		return nil
	}
	if name == "" || len(name) > 16 {
		r.Pos = start
		return r.Err("argument.entity.invalid")
	}
	p.sel.includesEntities = false
	p.sel.playerName = name
	return nil
}

func (p *selParser) parseAt() *SyntaxError {
	r := p.r
	s := p.sel
	s.usesSelectors = true
	if !r.CanRead() {
		return r.Err("argument.entity.selector.missing")
	}
	start := r.Pos
	c := r.Read()
	switch c {
	case 'p':
		s.maxResults, s.includesEntities, s.order = 1, false, orderNearest
	case 'a':
		s.maxResults, s.includesEntities, s.order = maxResultsAll, false, orderArbitrary
	case 'r':
		s.maxResults, s.includesEntities, s.order = 1, false, orderRandom
	case 's':
		s.maxResults, s.includesEntities, s.currentEntity, s.selfSelector = 1, true, true, true
	case 'e':
		s.maxResults, s.includesEntities, s.order = maxResultsAll, true, orderArbitrary
	case 'n':
		s.maxResults, s.includesEntities, s.order = 1, true, orderNearest
	default:
		r.Pos = start
		return r.Err("argument.entity.selector.unknown", "@"+string(rune(c)))
	}
	if r.CanRead() && r.Peek() == '[' {
		r.Skip()
		return p.parseOptions()
	}
	return nil
}

func (p *selParser) parseOptions() *SyntaxError {
	r := p.r
	r.SkipWhitespace()
	for r.CanRead() && r.Peek() != ']' {
		r.SkipWhitespace()
		start := r.Pos
		key, err := r.ReadString()
		if err != nil {
			return err
		}
		opt := selOptions[key]
		if opt == nil {
			r.Pos = start
			return r.Err("argument.entity.options.unknown", key)
		}
		if !opt.canUse(p.sel) {
			r.Pos = start
			return r.Err("argument.entity.options.inapplicable", key)
		}
		r.SkipWhitespace()
		if !r.CanRead() || r.Peek() != '=' {
			r.Pos = start
			return r.Err("argument.entity.options.valueless", key)
		}
		r.Skip()
		r.SkipWhitespace()
		if err := opt.handle(p); err != nil {
			return err
		}
		r.SkipWhitespace()
		if r.CanRead() {
			if r.Peek() == ',' {
				r.Skip()
				continue
			}
			if r.Peek() != ']' {
				break
			}
		}
	}
	if r.CanRead() {
		r.Skip()
		return nil
	}
	return r.Err("argument.entity.options.unterminated")
}

type selOption struct {
	canUse func(s *Selector) bool
	handle func(p *selParser) *SyntaxError
}

func (o *selOption) can(s *Selector) bool { return o.canUse(s) }

func parseUUID(s string) ([16]byte, bool) {
	var u [16]byte
	if len(s) != 36 {
		return u, false
	}
	h := strings.ReplaceAll(s, "-", "")
	if len(h) != 32 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return u, false
	}
	for i := 0; i < 16; i++ {
		hi, ok1 := hexVal(h[2*i])
		lo, ok2 := hexVal(h[2*i+1])
		if !ok1 || !ok2 {
			return u, false
		}
		u[i] = hi<<4 | lo
	}
	return u, true
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// readInvert は先頭の ! を読む(読んだら真)。
func readInvert(r *Reader) bool {
	r.SkipWhitespace()
	if r.CanRead() && r.Peek() == '!' {
		r.Skip()
		r.SkipWhitespace()
		return true
	}
	return false
}

var selOptions map[string]*selOption

func init() {
	always := func(*Selector) bool { return true }
	fp := func(v **float64) func(p *selParser) *SyntaxError { return nil }
	_ = fp
	num := func(set func(s *Selector, v float64)) func(p *selParser) *SyntaxError {
		return func(p *selParser) *SyntaxError {
			v, err := p.r.ReadDouble()
			if err != nil {
				return err
			}
			set(p.sel, v)
			return nil
		}
	}
	selOptions = map[string]*selOption{
		"x":  {func(s *Selector) bool { return s.x == nil }, num(func(s *Selector, v float64) { s.x = &v; s.worldLimited = true })},
		"y":  {func(s *Selector) bool { return s.y == nil }, num(func(s *Selector, v float64) { s.y = &v; s.worldLimited = true })},
		"z":  {func(s *Selector) bool { return s.z == nil }, num(func(s *Selector, v float64) { s.z = &v; s.worldLimited = true })},
		"dx": {func(s *Selector) bool { return s.dx == nil }, num(func(s *Selector, v float64) { s.dx = &v; s.worldLimited = true })},
		"dy": {func(s *Selector) bool { return s.dy == nil }, num(func(s *Selector, v float64) { s.dy = &v; s.worldLimited = true })},
		"dz": {func(s *Selector) bool { return s.dz == nil }, num(func(s *Selector, v float64) { s.dz = &v; s.worldLimited = true })},
		"x_rotation": {func(s *Selector) bool { return s.xRot == nil }, func(p *selParser) *SyntaxError {
			r, err := readFloatRange(p.r, false)
			if err != nil {
				return err
			}
			p.sel.xRot = r
			return nil
		}},
		"y_rotation": {func(s *Selector) bool { return s.yRot == nil }, func(p *selParser) *SyntaxError {
			r, err := readFloatRange(p.r, false)
			if err != nil {
				return err
			}
			p.sel.yRot = r
			return nil
		}},
		"distance": {func(s *Selector) bool { return s.distance == nil }, func(p *selParser) *SyntaxError {
			start := p.r.Pos
			r, err := readFloatRange(p.r, false)
			if err != nil {
				return err
			}
			if (r.hasMin && r.min < 0) || (r.hasMax && r.max < 0) {
				p.r.Pos = start
				return p.r.Err("argument.entity.options.distance.negative")
			}
			p.sel.distance = r
			p.sel.worldLimited = true
			return nil
		}},
		"level": {func(s *Selector) bool { return s.level == nil }, func(p *selParser) *SyntaxError {
			start := p.r.Pos
			r, err := readFloatRange(p.r, true)
			if err != nil {
				return err
			}
			if (r.hasMin && r.min < 0) || (r.hasMax && r.max < 0) {
				p.r.Pos = start
				return p.r.Err("argument.entity.options.level.negative")
			}
			p.sel.level = r
			p.sel.includesEntities = false
			return nil
		}},
		"limit": {func(s *Selector) bool { return !s.currentEntity && !s.hasLimit }, func(p *selParser) *SyntaxError {
			start := p.r.Pos
			v, err := p.r.ReadInt()
			if err != nil {
				return err
			}
			if v < 1 {
				p.r.Pos = start
				return p.r.Err("argument.entity.options.limit.toosmall")
			}
			p.sel.maxResults = int(v)
			p.sel.hasLimit = true
			return nil
		}},
		"sort": {func(s *Selector) bool { return !s.currentEntity && !s.hasSort }, func(p *selParser) *SyntaxError {
			start := p.r.Pos
			name, err := p.r.ReadUnquotedOrErr()
			if err != nil {
				return err
			}
			switch name {
			case "nearest":
				p.sel.order = orderNearest
			case "furthest":
				p.sel.order = orderFurthest
			case "random":
				p.sel.order = orderRandom
			case "arbitrary":
				p.sel.order = orderArbitrary
			default:
				p.r.Pos = start
				return p.r.Err("argument.entity.options.sort.irreversible", name)
			}
			p.sel.hasSort = true
			return nil
		}},
		"gamemode": {func(s *Selector) bool { return !s.hasGamemode }, func(p *selParser) *SyntaxError {
			r := p.r
			inv := readInvert(r)
			start := r.Pos
			name := r.ReadUnquoted()
			mode, ok := gameModeByName(name)
			if !ok {
				r.Pos = start
				return r.Err("argument.entity.options.mode.invalid", name)
			}
			p.sel.includesEntities = false
			p.sel.hasGamemode = true
			p.sel.filters = append(p.sel.filters, func(e Entity, s *Source, pos Vec3) bool {
				pl := e.AsPlayer()
				if pl == nil {
					return false
				}
				return (pl.GameMode() == mode) != inv
			})
			return nil
		}},
		"name": {always, func(p *selParser) *SyntaxError {
			r := p.r
			inv := readInvert(r)
			name, err := r.ReadString()
			if err != nil {
				return err
			}
			if !inv {
				p.sel.hasNameEq = true
			}
			p.sel.filters = append(p.sel.filters, func(e Entity, s *Source, pos Vec3) bool { return (e.Name() == name) != inv })
			return nil
		}},
		"type": {func(s *Selector) bool { return !s.hasType }, func(p *selParser) *SyntaxError {
			r := p.r
			start := r.Pos
			inv := readInvert(r)
			if p.sel.hasTypeInv && !inv {
				r.Pos = start
				return r.Err("argument.entity.options.inapplicable", "type")
			}
			if inv {
				p.sel.hasTypeInv = true
			}
			if r.CanRead() && r.Peek() == '#' {
				r.Skip()
				id, err := readResourceLocation(r)
				if err != nil {
					return err
				}
				if !tagExists("minecraft:entity_type", id) {
					r.Pos = start
					return r.Err("argument.entity.options.type.invalid", id)
				}
				p.sel.filters = append(p.sel.filters, func(e Entity, s *Source, pos Vec3) bool {
					return tagContains("minecraft:entity_type", id, e.Type()) != inv
				})
				p.sel.hasType = !inv
				return nil
			}
			idStart := r.Pos
			id, err := readResourceLocation(r)
			if err != nil {
				return err
			}
			if !registryHas("minecraft:entity_type", id) {
				r.Pos = start
				_ = idStart
				return r.Err("argument.entity.options.type.invalid", id)
			}
			if id == "minecraft:player" && !inv {
				p.sel.includesEntities = false
			}
			p.sel.hasType = !inv
			p.sel.filters = append(p.sel.filters, func(e Entity, s *Source, pos Vec3) bool { return (e.Type() == id) != inv })
			return nil
		}},
		"tag": {always, func(p *selParser) *SyntaxError {
			r := p.r
			inv := readInvert(r)
			tag := r.ReadUnquoted()
			p.sel.filters = append(p.sel.filters, func(e Entity, s *Source, pos Vec3) bool {
				tags := e.Tags()
				if tag == "" {
					return (len(tags) == 0) != inv
				}
				for _, t := range tags {
					if t == tag {
						return !inv
					}
				}
				return inv
			})
			return nil
		}},
		"team": {func(s *Selector) bool { return !s.hasTeamEq }, func(p *selParser) *SyntaxError {
			r := p.r
			inv := readInvert(r)
			name := r.ReadUnquoted()
			if !inv {
				p.sel.hasTeamEq = true
			}
			p.sel.filters = append(p.sel.filters, func(e Entity, s *Source, pos Vec3) bool {
				team := s.Env.Scoreboard().TeamOf[scoreHolderName(e)]
				if name == "" {
					return (team == "") != inv
				}
				return (team == name) != inv
			})
			return nil
		}},
		"nbt": {always, func(p *selParser) *SyntaxError {
			r := p.r
			inv := readInvert(r)
			tag, err := parseCompoundSNBT(r)
			if err != nil {
				return err
			}
			p.sel.filters = append(p.sel.filters, func(e Entity, s *Source, pos Vec3) bool {
				return nbtSubset(tag, e.NBT()) != inv
			})
			return nil
		}},
		"scores": {func(s *Selector) bool { return !s.hasScores }, func(p *selParser) *SyntaxError {
			r := p.r
			if err := r.Expect('{'); err != nil {
				return err
			}
			r.SkipWhitespace()
			type need struct {
				obj string
				rng floatRange
			}
			var needs []need
			for r.CanRead() && r.Peek() != '}' {
				r.SkipWhitespace()
				obj, err := r.ReadUnquotedOrErr()
				if err != nil {
					return err
				}
				r.SkipWhitespace()
				if err := r.Expect('='); err != nil {
					return err
				}
				r.SkipWhitespace()
				rg, err := readFloatRange(r, true)
				if err != nil {
					return err
				}
				needs = append(needs, need{obj, *rg})
				r.SkipWhitespace()
				if r.CanRead() && r.Peek() == ',' {
					r.Skip()
				}
			}
			if err := r.Expect('}'); err != nil {
				return err
			}
			p.sel.hasScores = true
			p.sel.filters = append(p.sel.filters, func(e Entity, s *Source, pos Vec3) bool {
				sb := s.Env.Scoreboard()
				name := scoreHolderName(e)
				for _, n := range needs {
					if sb.Objectives[n.obj] == nil {
						return false
					}
					v, ok := sb.Get(name, n.obj)
					if !ok || !n.rng.matches(float64(v)) {
						return false
					}
				}
				return true
			})
			return nil
		}},
		"advancements": {func(s *Selector) bool { return !s.hasAdv }, func(p *selParser) *SyntaxError {
			// EntitySelectorOptions の advancements={id=true|false, id={criterion=true|false}}
			r := p.r
			type crit map[string]bool
			type want struct {
				done  *bool
				crits crit
			}
			needs := map[string]*want{}
			var order []string
			if err := r.Expect('{'); err != nil {
				return err
			}
			r.SkipWhitespace()
			for r.CanRead() && r.Peek() != '}' {
				r.SkipWhitespace()
				id, err := readResourceLocation(r)
				if err != nil {
					return err
				}
				r.SkipWhitespace()
				if err := r.Expect('='); err != nil {
					return err
				}
				r.SkipWhitespace()
				w := &want{}
				if r.CanRead() && r.Peek() == '{' {
					w.crits = crit{}
					r.SkipWhitespace()
					if err := r.Expect('{'); err != nil {
						return err
					}
					r.SkipWhitespace()
					for r.CanRead() && r.Peek() != '}' {
						r.SkipWhitespace()
						name := r.ReadUnquoted()
						r.SkipWhitespace()
						if err := r.Expect('='); err != nil {
							return err
						}
						r.SkipWhitespace()
						v, err := r.ReadBool()
						if err != nil {
							return err
						}
						w.crits[name] = v
						r.SkipWhitespace()
						if r.CanRead() && r.Peek() == ',' {
							r.Skip()
						}
					}
					r.SkipWhitespace()
					if err := r.Expect('}'); err != nil {
						return err
					}
					r.SkipWhitespace()
				} else {
					v, err := r.ReadBool()
					if err != nil {
						return err
					}
					w.done = &v
				}
				if _, ok := needs[id]; !ok {
					order = append(order, id)
				}
				needs[id] = w
				r.SkipWhitespace()
				if r.CanRead() && r.Peek() == ',' {
					r.Skip()
				}
			}
			if err := r.Expect('}'); err != nil {
				return err
			}
			if len(needs) > 0 {
				p.sel.filters = append(p.sel.filters, func(e Entity, s *Source, pos Vec3) bool {
					pl := e.AsPlayer()
					ap, ok := pl.(AdvPlayer)
					if !ok {
						return false
					}
					adv := ap.Advancements()
					for _, id := range order {
						n := advancement.Default().Nodes[id]
						if n == nil {
							return false
						}
						w := needs[id]
						pr := adv.GetOrStart(n.Adv)
						if w.crits == nil {
							if pr.IsDone() != *w.done {
								return false
							}
							continue
						}
						for name, v := range w.crits {
							if _, has := pr.Criteria[name]; !has || pr.Done(name) != v {
								return false
							}
						}
					}
					return true
				})
				p.sel.includesEntities = false
			}
			p.sel.hasAdv = true
			return nil
		}},
		"predicate": {always, func(p *selParser) *SyntaxError {
			r := p.r
			inv := readInvert(r)
			id, err := readResourceLocation(r)
			if err != nil {
				return err
			}
			p.sel.filters = append(p.sel.filters, func(e Entity, s *Source, pos Vec3) bool {
				return s.Env.TestPredicate(id, e) != inv
			})
			return nil
		}},
	}
}

func scoreHolderName(e Entity) string {
	if e.AsPlayer() != nil {
		return e.Name()
	}
	return uuidString(e.UUID())
}

func gameModeByName(n string) (int, bool) {
	for i, m := range modeNames {
		if m == n {
			return i, true
		}
	}
	return 0, false
}

var modeNames = [...]string{"survival", "creative", "adventure", "spectator"}

// ReadUnquotedOrErr は readUnquotedString(空でもそのまま返す)。
func (r *Reader) ReadUnquotedOrErr() (string, *SyntaxError) { return r.ReadUnquoted(), nil }

// readFloatRange は MinMaxBounds.Doubles/Ints の parse(`a`, `a..b`, `..b`, `a..`)。
func readFloatRange(r *Reader, intsOnly bool) (*floatRange, *SyntaxError) {
	if !r.CanRead() {
		return nil, r.Err("argument.range.empty")
	}
	start := r.Pos
	var rg floatRange
	rd := func() (float64, bool, *SyntaxError) {
		st := r.Pos
		for r.CanRead() && isRangeChar(r, intsOnly) {
			r.Skip()
		}
		s := r.In[st:r.Pos]
		if s == "" {
			return 0, false, nil
		}
		if intsOnly {
			v, ok := parseJavaInt(s, 32)
			if !ok {
				r.Pos = st
				return 0, false, r.Err("parsing.int.invalid", s)
			}
			return float64(v), true, nil
		}
		v, ok := parseJavaDouble(s)
		if !ok {
			r.Pos = st
			return 0, false, r.Err("parsing.double.invalid", s)
		}
		return v, true, nil
	}
	min, hasMin, err := rd()
	if err != nil {
		return nil, err
	}
	if r.CanReadN(2) && r.In[r.Pos] == '.' && r.In[r.Pos+1] == '.' {
		r.Pos += 2
		max, hasMax, err := rd()
		if err != nil {
			return nil, err
		}
		if !hasMin && !hasMax {
			r.Pos = start
			return nil, r.Err("argument.range.empty")
		}
		if hasMin && hasMax && min > max {
			r.Pos = start
			return nil, r.Err("argument.range.swapped")
		}
		rg = floatRange{min, max, hasMin, hasMax}
		return &rg, nil
	}
	if !hasMin {
		r.Pos = start
		return nil, r.Err("argument.range.empty")
	}
	if intsOnly && r.CanRead() && r.Peek() == '.' {
		r.Pos = start
		return nil, r.Err("argument.range.ints")
	}
	rg = floatRange{min, min, true, true}
	return &rg, nil
}

func isRangeChar(r *Reader, intsOnly bool) bool {
	c := r.Peek()
	if c >= '0' && c <= '9' || c == '-' {
		return true
	}
	if c == '.' {
		// ".." は範囲の区切り
		if r.CanReadN(2) && r.In[r.Pos+1] == '.' {
			return false
		}
		return !intsOnly
	}
	return false
}

// --- 実行 ---

// bbox は実体の当たり判定。
func bbox(e Entity) (min, max Vec3) {
	w, h := e.Size()
	p := e.Pos()
	return Vec3{p.X - w/2, p.Y, p.Z - w/2}, Vec3{p.X + w/2, p.Y + h, p.Z + w/2}
}

func (s *Selector) absAABB(pos Vec3) (min, max Vec3, ok bool) {
	if s.dx == nil && s.dy == nil && s.dz == nil {
		if s.distance != nil && s.distance.hasMax {
			d := s.distance.max
			return Vec3{pos.X - d, pos.Y - d, pos.Z - d}, Vec3{pos.X + d + 1, pos.Y + d + 1, pos.Z + d + 1}, true
		}
		return Vec3{}, Vec3{}, false
	}
	get := func(p *float64) float64 {
		if p == nil {
			return 0
		}
		return *p
	}
	dx, dy, dz := get(s.dx), get(s.dy), get(s.dz)
	lo := func(d float64) float64 {
		if d < 0 {
			return d
		}
		return 0
	}
	hi := func(d float64) float64 {
		if d < 0 {
			return 1
		}
		return d + 1
	}
	return Vec3{pos.X + lo(dx), pos.Y + lo(dy), pos.Z + lo(dz)}, Vec3{pos.X + hi(dx), pos.Y + hi(dy), pos.Z + hi(dz)}, true
}

func (s *Selector) test(e Entity, src *Source, pos Vec3, amin, amax Vec3, hasBox bool) bool {
	if hasBox {
		bmin, bmax := bbox(e)
		if !(bmin.X < amax.X && bmax.X > amin.X && bmin.Y < amax.Y && bmax.Y > amin.Y && bmin.Z < amax.Z && bmax.Z > amin.Z) {
			return false
		}
	}
	if s.distance != nil {
		p := e.Pos()
		d2 := (p.X-pos.X)*(p.X-pos.X) + (p.Y-pos.Y)*(p.Y-pos.Y) + (p.Z-pos.Z)*(p.Z-pos.Z)
		r := s.distance
		if r.hasMin && d2 < r.min*r.min || r.hasMax && d2 > r.max*r.max {
			return false
		}
	}
	if s.xRot != nil || s.yRot != nil {
		yaw, pitch := e.Rot()
		if s.xRot != nil && !matchesWrapped(s.xRot, float64(pitch)) {
			return false
		}
		if s.yRot != nil && !matchesWrapped(s.yRot, float64(yaw)) {
			return false
		}
	}
	if s.level != nil {
		pl, ok := e.(interface{ XPLevel() int32 })
		if !ok || !s.level.matches(float64(pl.XPLevel())) {
			return false
		}
	}
	for _, f := range s.filters {
		if !f(e, src, pos) {
			return false
		}
	}
	return true
}

// matchesWrapped は MinMaxBounds.Doubles.matchesWrapped(角度の範囲)。
func matchesWrapped(r *floatRange, v float64) bool {
	f := wrapDegrees(v)
	min := 0.0
	if r.hasMin {
		min = wrapDegrees(r.min)
	} else {
		min = f
	}
	max := f
	if r.hasMax {
		max = wrapDegrees(r.max)
	}
	if min > max {
		return f >= min || f <= max
	}
	return f >= min && f <= max
}

func (s *Selector) position(src *Source) Vec3 {
	p := src.Pos
	if s.x != nil {
		p.X = *s.x
	}
	if s.y != nil {
		p.Y = *s.y
	}
	if s.z != nil {
		p.Z = *s.z
	}
	return p
}

func (s *Selector) checkPermissions(src *Source) *SyntaxError {
	if s.usesSelectors && src.Perm < 2 {
		return fail("argument.entity.selector.not_allowed")
	}
	return nil
}

// Find は findEntities / findPlayers(結果は空でもよい)。
func (s *Selector) Find(src *Source) ([]Entity, *SyntaxError) {
	if err := s.checkPermissions(src); err != nil {
		return nil, err
	}
	env := src.Env
	if s.playerName != "" {
		if p := env.PlayerByName(s.playerName); p != nil {
			return []Entity{p}, nil
		}
		return nil, nil
	}
	if s.uuid != nil {
		if e := env.EntityByUUID(*s.uuid); e != nil && e.Alive() {
			if !s.includesEntities && e.AsPlayer() == nil {
				return nil, nil
			}
			return []Entity{e}, nil
		}
		return nil, nil
	}
	pos := s.position(src)
	amin, amax, hasBox := s.absAABB(pos)
	if s.currentEntity {
		e := src.Entity
		if e != nil && e.Alive() && s.test(e, src, pos, amin, amax, hasBox) && (s.includesEntities || e.AsPlayer() != nil) {
			return []Entity{e}, nil
		}
		return nil, nil
	}
	var cands []Entity
	if s.includesEntities {
		cands = env.Entities()
	} else {
		for _, p := range env.Players() {
			cands = append(cands, p)
		}
	}
	var out []Entity
	for _, e := range cands {
		if !e.Alive() {
			continue
		}
		if !s.includesEntities && e.AsPlayer() == nil {
			continue
		}
		if s.test(e, src, pos, amin, amax, hasBox) {
			out = append(out, e)
		}
	}
	return s.sortAndLimit(pos, out), nil
}

func (s *Selector) sortAndLimit(pos Vec3, l []Entity) []Entity {
	d2 := func(e Entity) float64 {
		p := e.Pos()
		return (p.X-pos.X)*(p.X-pos.X) + (p.Y-pos.Y)*(p.Y-pos.Y) + (p.Z-pos.Z)*(p.Z-pos.Z)
	}
	switch s.order {
	case orderNearest:
		sort.SliceStable(l, func(i, j int) bool { return d2(l[i]) < d2(l[j]) })
	case orderFurthest:
		sort.SliceStable(l, func(i, j int) bool { return d2(l[i]) > d2(l[j]) })
	case orderRandom:
		rand.Shuffle(len(l), func(i, j int) { l[i], l[j] = l[j], l[i] })
	}
	if len(l) > s.maxResults {
		l = l[:s.maxResults]
	}
	return l
}
