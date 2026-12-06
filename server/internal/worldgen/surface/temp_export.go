package surface

import (
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

var (
	frozenOnce sync.Once
	frozenSing *frozenTemp
	tempOnce   sync.Once
	tempNoise  *simplex
)

// FrozenModify は Biome.TemperatureModifier.FROZEN.modifyTemperature(pos, base)(地物の氷・雪の判定が使う)。
func FrozenModify(x, z int32, base float32) float32 {
	frozenOnce.Do(func() { frozenSing = newFrozenTemp() })
	return frozenSing.modify(x, z, base)
}

// TemperatureNoise は Biome.TEMPERATURE_NOISE.get(x, z)(高さによる気温補正のノイズ)。
func TemperatureNoise(x, z float64) float32 {
	tempOnce.Do(func() { tempNoise = newSimplex(rng.NewLegacy(1234)) })
	return tempNoise.get(x, z)
}
