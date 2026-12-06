package server

// skyDarken(Level.updateSkyBrightness / isBrightOutside / isDarkOutside)。
// 26.3 では SKY_LIGHT_LEVEL が環境属性になっていて、既定 15 → タイムライン day の
// minecraft:gameplay/sky_light_level(multiply、キーフレームを線形補間、周期 24000)→ 天気レイヤーの順に決まる。

type skyKey struct {
	ticks int64
	v     float32
}

// day.json の minecraft:gameplay/sky_light_level のキーフレーム。
var skyLightKeys = []skyKey{{133, 1.0}, {11867, 1.0}, {13670, 0.26666668}, {22330, 0.26666668}}

const skyPeriod = 24000

// mthLerp は Mth.lerp(float, float, float)。FMA にならないよう丸めを挟む。
func mthLerp(t, a, b float32) float32 { return a + mul32(t, b-a) }

// mul32 は丸めた積。float32 同士の積に float32() を付けても arm64 では積和(FMA)にまとめられてしまうため、
// 関数を分けて必ず一度丸める(バニラの Java は積と和を別々に丸める)。
//
//go:noinline
func mul32(a, b float32) float32 { return a * b }

// skyKeyframeValue は KeyframeTrackSampler.sample(周期あり・線形)。
func skyKeyframeValue(total int64) float32 {
	t := total % skyPeriod
	if t < 0 {
		t += skyPeriod
	}
	n := len(skyLightKeys)
	type seg struct {
		fa, ta int64
		fv, tv float32
	}
	segs := []seg{{skyLightKeys[n-1].ticks - skyPeriod, skyLightKeys[0].ticks, skyLightKeys[n-1].v, skyLightKeys[0].v}}
	for i := 0; i+1 < n; i++ {
		segs = append(segs, seg{skyLightKeys[i].ticks, skyLightKeys[i+1].ticks, skyLightKeys[i].v, skyLightKeys[i+1].v})
	}
	segs = append(segs, seg{skyLightKeys[n-1].ticks, skyLightKeys[0].ticks + skyPeriod, skyLightKeys[n-1].v, skyLightKeys[0].v})
	s := segs[len(segs)-1]
	for _, c := range segs {
		if t < c.ta {
			s = c
			break
		}
	}
	if t <= s.fa {
		return s.fv
	}
	if t >= s.ta {
		return s.tv
	}
	f := float32(t-s.fa) / float32(s.ta-s.fa)
	return mthLerp(f, s.fv, s.tv)
}

// skyLightLevel は SKY_LIGHT_LEVEL の値(時計の ticks と雨・雷の強さから)。
func skyLightLevel(clockTicks int64, rain, thunder float32) float32 {
	v := mul32(15, skyKeyframeValue(clockTicks)) // 積を丸めてから足す(arm64 の FMA 対策)
	thunderL := thunder
	rainOnly := rain - thunderL
	if rainOnly > 0 { // WeatherAttributes.RAIN: ALPHA_BLEND(4.0, 0.3125)
		m := mthLerp(0.3125, v, 4.0)
		v = mthLerp(rainOnly, v, m)
	}
	if thunderL > 0 { // THUNDER: ALPHA_BLEND(4.0, 0.52734375)
		m := mthLerp(0.52734375, v, 4.0)
		v = mthLerp(thunderL, v, m)
	}
	return v
}

// skyDarkenAt は Level.skyDarken = (int)(15 − SKY_LIGHT_LEVEL)。
func skyDarkenAt(clockTicks int64, rain, thunder float32) int {
	return int(float32(15) - skyLightLevel(clockTicks, rain, thunder))
}

// updateSkyBrightness は ServerLevel.updateSkyBrightness(skyDarken を計算し直して覚える)。
// バニラの skyDarken は tick の中(天気・寝過ごしの後)でだけ更新されるキャッシュで、/time set などでは変わらない。
func (w *worldState) updateSkyBrightness() {
	w.skyDark = skyDarkenAt(w.clocks["minecraft:overworld"].ticks, w.rainLevel, w.thunderLevel)
}

// skyDarken は覚えている skyDarken。
func (w *worldState) skyDarken() int { return w.skyDark }

// isBrightOutside は Level.isBrightOutside(固定時間でなく skyDarken < 4。オーバーワールドは固定時間ではない)。
func (w *worldState) isBrightOutside() bool { return w.skyDarken() < 4 }

// isDarkOutside は Level.isDarkOutside。
func (w *worldState) isDarkOutside() bool { return !w.isBrightOutside() }
