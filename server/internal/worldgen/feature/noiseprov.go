package feature

import (
	"encoding/json"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/noise"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// ノイズ系の BlockStateProvider(noise / noise_threshold / dual_noise)。

func parseNoiseParams(v any) noise.Params {
	b, _ := json.Marshal(v)
	var p noise.Params
	if err := json.Unmarshal(b, &p); err != nil {
		panic(err)
	}
	return p
}

func stateList(v any) []uint16 {
	var out []uint16
	for _, e := range asList(v) {
		out = append(out, ParseState(e))
	}
	return out
}

type noiseBased struct {
	n     *noise.Normal
	scale float32
}

func newNoiseBased(m map[string]any) noiseBased {
	seed := int64(asFloat(m["seed"]))
	return noiseBased{noise.NewNormal(rng.NewLegacy(seed), parseNoiseParams(m["noise"])), float32(asFloat(m["scale"]))}
}

func (b noiseBased) value(p Pos, scale float64) float32 {
	return b.n.Get(float64(p.X)*scale, float64(p.Y)*scale, float64(p.Z)*scale)
}

func clampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func randomState(states []uint16, noise float32) uint16 {
	d := clampF((1.0+noise)/2.0, 0.0, 0.9999)
	return states[int(d*float32(len(states)))]
}

type noiseState struct {
	noiseBased
	states []uint16
}

func (s noiseState) state(_ *Region, _ Random, p Pos) (uint16, bool) {
	return randomState(s.states, s.value(p, float64(s.scale))), true
}

type noiseThresholdState struct {
	noiseBased
	threshold, highChance float32
	def                   uint16
	low, high             []uint16
}

func (s noiseThresholdState) state(_ *Region, r Random, p Pos) (uint16, bool) {
	d := float64(s.value(p, float64(s.scale)))
	if d < float64(s.threshold) {
		return s.low[r.NextIntN(int32(len(s.low)))], true
	}
	if r.NextFloat() < s.highChance {
		return s.high[r.NextIntN(int32(len(s.high)))], true
	}
	return s.def, true
}

type dualNoiseState struct {
	noiseState
	slow       *noise.Normal
	slowScale  float32
	vmin, vmax int32
}

func (s dualNoiseState) slowValue(p Pos) float32 {
	return s.slow.Get(float64(float32(p.X)*s.slowScale), float64(float32(p.Y)*s.slowScale), float64(float32(p.Z)*s.slowScale))
}

// clampedMap は Mth.clampedMap(v, inMin, inMax, outMin, outMax)。
func clampedMap(v, inMin, inMax, outMin, outMax float64) float64 {
	t := (v - inMin) / (inMax - inMin)
	if t < 0 {
		return outMin
	}
	if t > 1 {
		return outMax
	}
	return outMin + float64(t*(outMax-outMin))
}

func (s dualNoiseState) state(_ *Region, _ Random, p Pos) (uint16, bool) {
	d := float64(s.slowValue(p))
	n := int(clampedMap(d, -1.0, 1.0, float64(s.vmin), float64(s.vmax+1)))
	list := make([]uint16, 0, n)
	for i := 0; i < n; i++ {
		list = append(list, randomState(s.states, s.slowValue(p.Add(int32(i)*54545, 0, int32(i)*34234))))
	}
	return randomState(list, s.value(p, float64(s.scale))), true
}

func parseNoiseProvider(kind string, m map[string]any) stateProvider {
	switch kind {
	case "noise_provider", "noise":
		return noiseState{newNoiseBased(m), stateList(m["states"])}
	case "noise_threshold":
		return noiseThresholdState{newNoiseBased(m), float32(asFloat(m["threshold"])), float32(asFloat(m["high_chance"])),
			ParseState(m["default_state"]), stateList(m["low_states"]), stateList(m["high_states"])}
	case "dual_noise":
		v := asList(m["variety"])
		seed := int64(asFloat(m["seed"]))
		_ = seed
		slow := noise.NewNormal(rng.NewLegacy(int64(asFloat(m["seed"]))), parseNoiseParams(m["slow_noise"]))
		return dualNoiseState{noiseState{newNoiseBased(m), stateList(m["states"])}, slow, float32(asFloat(m["slow_scale"])), asInt(v[0]), asInt(v[1])}
	}
	return nil
}
