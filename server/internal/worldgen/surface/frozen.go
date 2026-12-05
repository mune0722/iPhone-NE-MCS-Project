package surface

import (
	"encoding/json"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// frozenTemp は Biome.TemperatureModifier.FROZEN の 2 つのノイズ(Biome の static 初期化)。
type frozenTemp struct {
	stack simplexStack
	info  *simplex
}

func newFrozenTemp() *frozenTemp {
	r := rng.NewLegacy(3456)
	f := &frozenTemp{}
	for _, l := range []struct {
		freq float64
		amp  float32
	}{{1.0, 0.14285715}, {0.5, 0.2857143}, {0.25, 0.5714286}} {
		f.stack = append(f.stack, simplexLayer{n: newSimplex(r), freq: l.freq, amp: l.amp})
	}
	f.info = newSimplex(rng.NewLegacy(2345))
	return f
}

// modify は FROZEN.modifyTemperature(pos, base)。
func (f *frozenTemp) modify(x, z int32, base float32) float32 {
	fn := float64(f.stack.get(float64(x)*0.05, float64(z)*0.05) * 7.0)
	info := float64(f.info.get(float64(x)*0.2, float64(z)*0.2))
	if fn+info < 0.3 {
		info2 := float64(f.info.get(float64(x)*0.09, float64(z)*0.09))
		if info2 < 0.8 {
			return 0.2
		}
	}
	return base
}

// meltsIceberg は Biome.shouldMeltFrozenOceanIcebergSlightly(pos(x, 海面, z), 海面)。
// 氷山のある 2 つのバイオームはどちらも FROZEN 修飾。y は高さ補正(海面+17 より上だけ)に効くが、ここでは効かない。
func (s *System) meltsIceberg(biome int32, x, z int32) bool {
	if s.frozenTemp == nil {
		s.frozenTemp = newFrozenTemp()
	}
	base, ok := s.baseTemp[biome]
	if !ok {
		raw, found := data.Get("biome/" + s.biomeNames[biome])
		if !found {
			panic("surface: biome/" + s.biomeNames[biome])
		}
		var bj struct {
			Temperature         float32 `json:"temperature"`
			TemperatureModifier string  `json:"temperature_modifier"`
		}
		json.Unmarshal(raw, &bj)
		if bj.TemperatureModifier != "frozen" {
			panic("surface: temperature_modifier " + bj.TemperatureModifier + " は未対応")
		}
		base = bj.Temperature
		s.baseTemp[biome] = base
	}
	return s.frozenTemp.modify(x, z, base) > 0.1
}
