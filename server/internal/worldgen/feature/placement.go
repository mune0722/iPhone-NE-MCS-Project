package feature

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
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
		xz, yy := ParseIntProvider(m["xz_spread"]), ParseIntProvider(m["y_spread"])
		return modFunc(func(c *placeCtx, r Random, p Pos, emit func(Pos)) {
			dx := xz.Sample(r)
			dy := yy.Sample(r)
			dz := xz.Sample(r)
			emit(p.Add(dx, dy, dz))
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
func LoadPlaced(name string) (pf *PlacedFeature, err error) {
	name = ns(name)
	pfMu.Lock()
	defer pfMu.Unlock()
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
