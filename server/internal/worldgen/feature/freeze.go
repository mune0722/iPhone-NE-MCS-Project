package feature

import (
	"encoding/json"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/surface"
)

func init() {
	featureTypes["freeze_top_layer"] = func(map[string]any) Feature { return freezeTopLayer{} }
}

type biomeClimate struct {
	temp      float32
	frozen    bool
	hasPrecip bool
}

var (
	climateMu    sync.Mutex
	climateCache = map[string]biomeClimate{}
)

func climateOf(biome string) biomeClimate {
	climateMu.Lock()
	defer climateMu.Unlock()
	if c, ok := climateCache[biome]; ok {
		return c
	}
	raw, ok := data.Get("biome/" + ns(biome))
	if !ok {
		panic("feature: biome/" + biome + " がない")
	}
	var bj struct {
		Temperature         float32 `json:"temperature"`
		TemperatureModifier string  `json:"temperature_modifier"`
		HasPrecipitation    bool    `json:"has_precipitation"`
	}
	if err := json.Unmarshal(raw, &bj); err != nil {
		panic(err)
	}
	c := biomeClimate{bj.Temperature, bj.TemperatureModifier == "frozen", bj.HasPrecipitation}
	climateCache[biome] = c
	return c
}

// temperatureAt は Biome.getTemperature(pos, seaLevel)(getHeightAdjustedTemperature)。
func (c biomeClimate) temperatureAt(x, y, z, seaLevel int32) float32 {
	base := c.temp
	if c.frozen {
		base = surface.FrozenModify(x, z, base)
	}
	h := seaLevel + 17
	if y > h {
		n := surface.TemperatureNoise(float64(float32(x)/8.0), float64(float32(z)/8.0)) * 8.0
		return base - (n+float32(y)-float32(h))*0.05/40.0
	}
	return base
}

func (c biomeClimate) warmEnoughToRain(x, y, z, sea int32) bool {
	return c.temperatureAt(x, y, z, sea) >= 0.15
}

// shouldFreeze は Biome.shouldFreeze(level, pos, false)。
func shouldFreeze(reg *Region, c biomeClimate, p Pos) bool {
	if c.warmEnoughToRain(p.X, p.Y, p.Z, SeaLevel) {
		return false
	}
	if !isOutside(p.Y) { // ブロックの明るさは 0
		s := reg.State(p.X, p.Y, p.Z)
		if blockstate.States[s].Block == "minecraft:water" && blockstate.States[s].Fluid != nil && blockstate.States[s].Fluid.Source {
			return true
		}
	}
	return false
}

// shouldSnow は Biome.shouldSnow(level, pos)。
func shouldSnow(reg *Region, c biomeClimate, p Pos) bool {
	if !c.hasPrecip || c.warmEnoughToRain(p.X, p.Y, p.Z, SeaLevel) {
		return false
	}
	if !isOutside(p.Y) {
		s := reg.State(p.X, p.Y, p.Z)
		st := &blockstate.States[s]
		if (st.Air || st.Block == "minecraft:snow") && snowCanSurvive(reg, p) {
			return true
		}
	}
	return false
}

// snowCanSurvive は SnowLayerBlock.canSurvive。
func snowCanSurvive(reg *Region, p Pos) bool {
	below := reg.State(p.X, p.Y-1, p.Z)
	if BlockTag("cannot_support_snow_layer")[below] {
		return false
	}
	st := &blockstate.States[below]
	return BlockTag("support_override_snow_layer")[below] || upFaceFull(st) || (st.Block == "minecraft:snow" && st.Props["layers"] == "8")
}

// upFaceFull は Block.isFaceFull(collisionShape, UP)(y=0.9999999 の断面が単位正方形を覆うか)。
func upFaceFull(st *blockstate.State) bool {
	const y = 0.9999999
	var xs, zs []float64
	var boxes [][6]float64
	for _, b := range st.Collision {
		if b[1] <= y && y < b[4] {
			boxes = append(boxes, b)
			xs = append(xs, b[0], b[3])
			zs = append(zs, b[2], b[5])
		}
	}
	if len(boxes) == 0 {
		return false
	}
	xs = append(xs, 0, 1)
	zs = append(zs, 0, 1)
	covered := func(x, z float64) bool {
		for _, b := range boxes {
			if b[0] <= x && x < b[3] && b[2] <= z && z < b[5] {
				return true
			}
		}
		return false
	}
	for i := range xs {
		for j := range xs {
			x0, x1 := xs[i], xs[j]
			if x0 >= x1 || x0 < 0 || x1 > 1 {
				continue
			}
			for k := range zs {
				for l := range zs {
					z0, z1 := zs[k], zs[l]
					if z0 >= z1 || z0 < 0 || z1 > 1 {
						continue
					}
					if !covered((x0+x1)/2, (z0+z1)/2) {
						return false
					}
				}
			}
		}
	}
	return true
}

type freezeTopLayer struct{}

func (freezeTopLayer) Place(reg *Region, r Random, origin Pos) bool {
	ice, _ := blockstate.ID("minecraft:ice", nil)
	snow, _ := blockstate.ID("minecraft:snow", nil)
	for dx := int32(0); dx < 16; dx++ {
		for dz := int32(0); dz < 16; dz++ {
			x, z := origin.X+dx, origin.Z+dz
			y := reg.Height(MotionBlocking, x, z)
			pos := Pos{x, y, z}
			below := Pos{x, y - 1, z}
			cl := climateOf(reg.Biome(pos.X, pos.Y, pos.Z))
			if shouldFreeze(reg, cl, below) {
				reg.SetBlock(below.X, below.Y, below.Z, uint16(ice))
			}
			if shouldSnow(reg, cl, pos) {
				reg.SetBlock(pos.X, pos.Y, pos.Z, uint16(snow))
				bs := reg.State(below.X, below.Y, below.Z)
				if _, ok := blockstate.States[bs].Props["snowy"]; ok {
					if id, ok := blockstate.With(int32(bs), "snowy", "true"); ok {
						reg.SetBlock(below.X, below.Y, below.Z, uint16(id))
					}
				}
			}
		}
	}
	return true
}

// 降水の種類(Biome.getPrecipitationAt)。
const (
	PrecipNone = iota
	PrecipRain
	PrecipSnow
)

// PrecipitationAt は Biome.getPrecipitationAt(pos, seaLevel):降水のないバイオームは NONE、寒ければ SNOW、そうでなければ RAIN。
func PrecipitationAt(biome string, x, y, z int) int {
	c := climateOf(biome)
	if !c.hasPrecip {
		return PrecipNone
	}
	if !c.warmEnoughToRain(int32(x), int32(y), int32(z), SeaLevel) {
		return PrecipSnow
	}
	return PrecipRain
}
