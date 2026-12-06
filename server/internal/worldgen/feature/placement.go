package feature

import (
	"encoding/json"
	"fmt"
	"math"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/surface"
)

// Feature は net.minecraft.world.level.levelgen.feature.Feature(設定を持った地物)。
type Feature interface {
	Place(reg *Region, rnd Random, pos Pos) bool
}

// featureTypes は地物の種類(JSON の type)ごとの読み込み。未対応の種類は載せない。
var featureTypes = map[string]func(m map[string]any) Feature{
	"ore": parseOre,
}

// ErrUnsupported は未対応の地物・修飾子を読もうとしたとき。
type ErrUnsupported struct{ What string }

func (e ErrUnsupported) Error() string { return "feature: 未対応の " + e.What }

type placeCtx struct {
	reg *Region
	// top は placeWithBiomeCheck で渡す、いま置こうとしている placed_feature の名前(BiomeFilter が使う)。
	top string
}

// modifier は PlacementModifier。
type modifier interface {
	modify(c *placeCtx, r Random, p Pos, emit func(Pos))
}

type modFunc func(c *placeCtx, r Random, p Pos, emit func(Pos))

func (f modFunc) modify(c *placeCtx, r Random, p Pos, emit func(Pos)) { f(c, r, p, emit) }

// filter は PlacementFilter(通すか落とすか)。
func filter(f func(c *placeCtx, r Random, p Pos) bool) modifier {
	return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
		if f(c, r, p) {
			emit(p)
		}
	})
}

func parseModifier(v any) modifier {
	m := asMap(v)
	switch typeOf(v) {
	case "count":
		cnt := ParseIntProvider(m["count"])
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			n := cnt.Sample(r)
			for i := int32(0); i < n; i++ {
				emit(p)
			}
		})
	case "in_square":
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			x := r.NextIntN(16) + p.X
			z := r.NextIntN(16) + p.Z
			emit(Pos{x, p.Y, z})
		})
	case "height_range":
		h := ParseHeightProvider(m["height"])
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			emit(Pos{p.X, h.Sample(r), p.Z})
		})
	case "biome":
		return filter(func(c *placeCtx, r Random, p Pos) bool {
			return BiomeHasFeature(c.reg.Biome(p.X, p.Y, p.Z), c.top)
		})
	case "rarity_filter":
		chance := asInt(m["chance"])
		return filter(func(c *placeCtx, r Random, p Pos) bool { return r.NextFloat() < float32(1.0)/float32(chance) })
	case "heightmap":
		t := parseHeightmapType(m["heightmap"].(string))
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			y := c.reg.Height(t, p.X, p.Z)
			if y > MinY {
				emit(Pos{p.X, y, p.Z})
			}
		})
	case "offset":
		px, py, pz := ParseIntProvider(m["x"]), ParseIntProvider(m["y"]), ParseIntProvider(m["z"])
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			dx := px.Sample(r)
			dy := py.Sample(r)
			dz := pz.Sample(r)
			emit(p.Add(dx, dy, dz))
		})
	case "cuboid":
		// CuboidPlacement: ySize → xzSize → xzSize の順に引き、x・y・z の順に走査(辺・内部は設定で除く)
		xz, ys := ParseIntProvider(m["xz_size"]), ParseIntProvider(m["y_size"])
		edges, interior := true, true
		if v, ok := m["include_edges"].(bool); ok {
			edges = v
		}
		if v, ok := m["include_interior"].(bool); ok {
			interior = v
		}
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			sy := ys.Sample(r)
			sx := xz.Sample(r)
			sz := xz.Sample(r)
			for a := int32(0); a <= sx; a++ {
				for b := int32(0); b <= sy; b++ {
					for cc := int32(0); cc <= sz; cc++ {
						ea, eb, ec := a == 0 || a == sx, b == 0 || b == sy, cc == 0 || cc == sz
						if !edges && ((ea && eb) || (ec && eb) || (ea && ec)) {
							continue
						}
						if !interior && !ea && !eb && !ec {
							continue
						}
						emit(Pos{p.X + a, p.Y + b, p.Z + cc})
					}
				}
			}
		})
	case "random_chance":
		chance := float32(asFloat(m["chance"]))
		return filter(func(c *placeCtx, r Random, p Pos) bool { return r.NextFloat() < chance })
	case "noise_threshold_count":
		level := asFloat(m["noise_level"])
		below, above := asInt(m["below_noise"]), asInt(m["above_noise"])
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			d := float64(surface.BiomeInfoNoise(float64(p.X)/200.0, float64(p.Z)/200.0))
			n := above
			if d < level {
				n = below
			}
			for i := int32(0); i < n; i++ {
				emit(p)
			}
		})
	case "noise_based_count":
		factor := asFloat(m["noise_factor"])
		offset := 0.0
		if v, ok := m["noise_offset"]; ok {
			offset = asFloat(v)
		}
		ratio := asInt(m["noise_to_count_ratio"])
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			d := float64(surface.BiomeInfoNoise(float64(p.X)/factor, float64(p.Z)/factor))
			n := int32(math.Ceil(float64(d+offset) * float64(ratio)))
			for i := int32(0); i < n; i++ {
				emit(p)
			}
		})
	case "surface_relative_threshold_filter":
		t := parseHeightmapType(m["heightmap"].(string))
		lo, hi := int64(math.MinInt32), int64(math.MaxInt32)
		if v, ok := m["min_inclusive"]; ok {
			lo = int64(asInt(v))
		}
		if v, ok := m["max_inclusive"]; ok {
			hi = int64(asInt(v))
		}
		return filter(func(c *placeCtx, r Random, p Pos) bool {
			h := int64(c.reg.Height(t, p.X, p.Z))
			return h+lo <= int64(p.Y) && int64(p.Y) <= h+hi
		})
	case "fixed_placement":
		var ps []Pos
		for _, e := range asList(m["positions"]) {
			l := asList(e)
			ps = append(ps, Pos{asInt(l[0]), asInt(l[1]), asInt(l[2])})
		}
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			for _, q := range ps {
				emit(q)
			}
		})
	case "count_on_every_layer":
		cnt := ParseIntProvider(m["count"])
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			layer := int32(0)
			for {
				any := false
				for i := int32(0); i < cnt.Sample(r); i++ {
					x := r.NextIntN(16) + p.X
					z := r.NextIntN(16) + p.Z
					y := c.reg.Height(MotionBlocking, x, z)
					yy := findOnGround(c.reg, x, y, z, layer)
					if yy != math.MaxInt32 {
						emit(Pos{x, yy, z})
						any = true
					}
				}
				layer++
				if !any {
					return
				}
			}
		})
	case "environment_scan":
		dir := map[string]int{"up": 1, "down": 0}[m["direction_of_search"].(string)]
		maxSteps := asInt(m["max_steps"])
		target := ParseBlockPredicate(m["target_condition"])
		allowed := BlockPredicate(predFunc(func(*Region, Pos) bool { return true }))
		if v, ok := m["allowed_search_condition"]; ok {
			allowed = ParseBlockPredicate(v)
		}
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			q := p
			if !allowed.Test(c.reg, q) {
				return
			}
			for i := int32(0); i < maxSteps; i++ {
				if target.Test(c.reg, q) {
					emit(q)
					return
				}
				q = q.Rel(dir)
				if isOutside(q.Y) {
					return
				}
				if !allowed.Test(c.reg, q) {
					break
				}
			}
			if target.Test(c.reg, q) {
				emit(q)
			}
		})
	case "block_predicate_filter":
		pr := ParseBlockPredicate(m["predicate"])
		return filter(func(c *placeCtx, r Random, p Pos) bool { return pr.Test(c.reg, p) })
	case "surface_water_depth_filter":
		maxDepth := asInt(m["max_water_depth"])
		return filter(func(c *placeCtx, r Random, p Pos) bool {
			return c.reg.Height(WorldSurface, p.X, p.Z)-c.reg.Height(OceanFloor, p.X, p.Z) <= maxDepth
		})
	}
	panic(ErrUnsupported{"修飾子 " + typeOf(v)})
}

func parseHeightmapType(s string) HeightmapType {
	switch s {
	case "WORLD_SURFACE_WG":
		return WorldSurfaceWG
	case "WORLD_SURFACE":
		return WorldSurface
	case "OCEAN_FLOOR_WG":
		return OceanFloorWG
	case "OCEAN_FLOOR":
		return OceanFloor
	case "MOTION_BLOCKING":
		return MotionBlocking
	case "MOTION_BLOCKING_NO_LEAVES":
		return MotionBlockingNoLeaves
	}
	panic("feature: 未知の高さ地図 " + s)
}

// PlacedFeature は placed_feature(地物 + 修飾子の列)。
type PlacedFeature struct {
	Name string
	feat Feature
	mods []modifier
}

var (
	pfMu    sync.Mutex
	pfCache = map[string]*PlacedFeature{}
	pfBad   = map[string]error{}
)

func rawToAny(raw json.RawMessage) any {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		panic(err)
	}
	return v
}

// LoadPlaced は placed_feature を読む(名前は minecraft: 付きでもなしでもよい)。未対応なら ErrUnsupported。
func LoadPlaced(name string) (*PlacedFeature, error) {
	pfMu.Lock()
	defer pfMu.Unlock()
	return loadPlaced(name)
}

// loadPlaced は pfMu を持っている間に呼ぶ(入れ子の参照は同じ錠の中で読む)。
func loadPlaced(name string) (pf *PlacedFeature, err error) {
	name = ns(name)
	if p, ok := pfCache[name]; ok {
		return p, nil
	}
	if e, ok := pfBad[name]; ok {
		return nil, e
	}
	defer func() {
		if r := recover(); r != nil {
			if u, ok := r.(ErrUnsupported); ok {
				pfBad[name] = u
				pf, err = nil, u
				return
			}
			panic(r)
		}
	}()
	raw, ok := data.Get("placed_feature/" + name)
	if !ok {
		return nil, fmt.Errorf("feature: placed_feature/%s がない", name)
	}
	m := asMap(rawToAny(raw))
	p := &PlacedFeature{Name: name}
	p.feat = loadConfigured(m["feature"])
	for _, e := range asList(m["placement"]) {
		p.mods = append(p.mods, parseModifier(e))
	}
	pfCache[name] = p
	return p, nil
}

// loadConfigured は configured feature(名前の参照か、直接書かれた定義)を読む。
func loadConfigured(v any) Feature {
	var m map[string]any
	if s, ok := v.(string); ok {
		raw, ok := data.Get("feature/" + ns(s))
		if !ok {
			panic(fmt.Sprintf("feature: feature/%s がない", s))
		}
		m = asMap(rawToAny(raw))
	} else {
		m = asMap(v)
	}
	t := typeOf(m)
	mk, ok := featureTypes[t]
	if !ok {
		panic(ErrUnsupported{"地物 " + t})
	}
	return mk(m)
}

// placer は FeaturePlacer(修飾子の列を深さ優先のスタックで処理する)。
type placer struct {
	reg       *Region
	positions []Pos
	modIdx    []int
	modified  []Pos
}

func (pl *placer) place(pf *PlacedFeature, r Random, pos Pos, biomeCheck bool) bool {
	ctx := &placeCtx{reg: pl.reg}
	if biomeCheck {
		ctx.top = pf.Name
	}
	if len(pf.mods) == 0 {
		return pf.feat.Place(pl.reg, r, pos)
	}
	placed := false
	pl.positions = append(pl.positions[:0], pos)
	pl.modIdx = append(pl.modIdx[:0], 0)
	emit := func(p Pos) { pl.modified = append(pl.modified, p) }
	for len(pl.positions) > 0 {
		n := len(pl.positions) - 1
		p, mi := pl.positions[n], pl.modIdx[n]
		pl.positions, pl.modIdx = pl.positions[:n], pl.modIdx[:n]
		pf.mods[mi].modify(ctx, r, p, emit)
		if mi+1 >= len(pf.mods) {
			for _, q := range pl.modified {
				if pf.feat.Place(pl.reg, r, q) {
					placed = true
				}
			}
		} else {
			for k := len(pl.modified) - 1; k >= 0; k-- {
				pl.positions = append(pl.positions, pl.modified[k])
				pl.modIdx = append(pl.modIdx, mi+1)
			}
		}
		pl.modified = pl.modified[:0]
	}
	return placed
}

// findOnGround は CountOnEveryLayerPlacement.findOnGroundYPosition。
func findOnGround(reg *Region, x, y, z, layer int32) int32 {
	isEmpty := func(s uint16) bool {
		st := &blockstate.States[s]
		return st.Air || st.Block == "minecraft:water" || st.Block == "minecraft:lava"
	}
	count := int32(0)
	state := reg.State(x, y, z)
	for j := y; j >= MinY+1; j-- {
		below := reg.State(x, j-1, z)
		if !isEmpty(below) && isEmpty(state) && blockstate.States[below].Block != "minecraft:bedrock" {
			if count == layer {
				return j
			}
			count++
		}
		state = below
	}
	return math.MaxInt32
}
