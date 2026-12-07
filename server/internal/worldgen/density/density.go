// Package density はバニラ 26.3 の密度関数(worldgen/density_function)を
// DensitySampler.sampleValue と同じ float 演算で評価する。
//
// 構造: JSON → Node(木)→ Compiler.compile → Sampler。
// 名前付き参照("minecraft:overworld/continents")は 1 度だけコンパイルして共有する。
package density

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/noise"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// Sampler は DensitySampler.sampleValue(ctx, x, y, z)。
type Sampler interface {
	Sample(x, y, z int32) float32
}

// Compiler は RandomState 相当(シードからノイズと乱数を作り、関数をコンパイルする)。
type Compiler struct {
	Seed   int64
	Legacy bool
	// PointMode が真なら interpolated を sampleValue(1 点ずつの三重線形)で評価する。
	// 偽(既定)ならチャンク生成と同じ sampleVolume の経路(セル内を y 方向に足し込む)で評価する。
	PointMode bool
	random    rng.Positional
	noises    map[string]noise.Getter
	refs      map[string]Sampler
	compiling map[string]bool
	interps   []*interpolated
	// Beard は beardifier の値(構造物の周りの地形の補正)。nil なら 0(Beardifier.EMPTY)。
	// チャンクの地形を埋める間だけ設定する。
	Beard Sampler
}

// beardS は beardifier(DensityFunctions.BeardifierMarker)。
type beardS struct{ c *Compiler }

func (s beardS) Sample(x, y, z int32) float32 {
	if s.c.Beard == nil {
		return 0
	}
	return s.c.Beard.Sample(x, y, z)
}

func NewCompiler(seed int64, legacy bool) *Compiler {
	var r rng.Source
	if legacy {
		r = rng.NewLegacy(seed)
	} else {
		r = rng.NewXoroshiro(seed)
	}
	return &Compiler{
		Seed: seed, Legacy: legacy,
		random:    r.ForkPositional(),
		noises:    map[string]noise.Getter{},
		refs:      map[string]Sampler{},
		compiling: map[string]bool{},
	}
}

func nsPath(id string) string {
	if i := strings.IndexByte(id, ':'); i >= 0 {
		return id[i+1:]
	}
	return id
}

func fullID(id string) string {
	if strings.IndexByte(id, ':') < 0 {
		return "minecraft:" + id
	}
	return id
}

// Noise は Noises.instantiate / CompileContext.createNoiseSampler。
func (c *Compiler) Noise(id string) noise.Getter {
	id = fullID(id)
	if n, ok := c.noises[id]; ok {
		return n
	}
	raw, ok := data.Get("noise/" + nsPath(id))
	if !ok {
		panic("density: unknown noise " + id)
	}
	var p noise.Params
	if err := json.Unmarshal(raw, &p); err != nil {
		panic(err)
	}
	var n noise.Getter
	switch id {
	case "minecraft:temperature_nether", "minecraft:vegetation_nether":
		panic("density: legacy nether biome noise is not implemented yet")
	default:
		n = noise.NewNormal(c.random.FromHashOf(id), p)
	}
	c.noises[id] = n
	return n
}

// Ref は名前付き密度関数をコンパイルして返す。
func (c *Compiler) Ref(id string) Sampler {
	id = fullID(id)
	if s, ok := c.refs[id]; ok {
		return s
	}
	if c.compiling[id] {
		panic("density: cyclic reference " + id)
	}
	c.compiling[id] = true
	defer delete(c.compiling, id)
	raw, ok := data.Get("density_function/" + nsPath(id))
	if !ok {
		panic("density: unknown density function " + id)
	}
	s := c.Compile(raw)
	c.refs[id] = s
	return s
}

// node は JSON を数値保持のまま読むための汎用形。
type node = map[string]json.RawMessage

func decode(raw json.RawMessage) (any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	err := d.Decode(&v)
	return v, err
}

func f32(raw json.RawMessage) float32 {
	v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 32)
	if err != nil {
		panic(err)
	}
	return float32(v)
}

func f64(raw json.RawMessage) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	if err != nil {
		panic(err)
	}
	return v
}

func i32(raw json.RawMessage) int32 {
	v, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 32)
	if err != nil {
		panic(err)
	}
	return int32(v)
}

func str(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		panic(err)
	}
	return s
}

// constOf は「その場の数値リテラル」(ConstantFunction)なら値を返す。
// 名前付き参照は HolderHolder なのでバニラでも定数扱いされない。
func constOf(raw json.RawMessage) (float32, bool) {
	t := bytes.TrimSpace(raw)
	if len(t) > 0 && (t[0] == '-' || (t[0] >= '0' && t[0] <= '9')) {
		return f32(t), true
	}
	if len(t) > 0 && t[0] == '{' {
		var n node
		if json.Unmarshal(t, &n) == nil {
			if ty, ok := n["type"]; ok && str(ty) == "minecraft:constant" {
				return f32(n["argument"]), true
			}
		}
	}
	return 0, false
}

// Compile は JSON の密度関数をコンパイルする。
func (c *Compiler) Compile(raw json.RawMessage) Sampler {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		panic("density: empty")
	}
	if v, ok := constOf(t); ok {
		return constS(v)
	}
	if t[0] == '"' {
		return c.Ref(str(t))
	}
	var n node
	if err := json.Unmarshal(t, &n); err != nil {
		panic(err)
	}
	ty := fullID(str(n["type"]))
	switch ty {
	case "minecraft:cache", "minecraft:blend_density":
		return c.Compile(n["input"])
	case "minecraft:blend_alpha":
		return constS(1)
	case "minecraft:blend_offset":
		return constS(0)
	case "minecraft:beardifier":
		return beardS{c}
	case "minecraft:interpolated":
		cxz, cy := i32(n["cell_size_xz"]), i32(n["cell_size_y"])
		ip := &interpolated{in: c.Compile(n["input"]), cxz: cxz, cy: cy, point: c.PointMode, invXz: 1 / float32(cxz), invY: 1 / float32(cy)}
		c.interps = append(c.interps, ip)
		return ip
	case "minecraft:noise":
		s := &noiseS{noise: c.Noise(str(n["noise"])), xz: f64(n["xz_scale"]), y: f64(n["y_scale"])}
		for i, k := range []string{"shift_x", "shift_y", "shift_z"} {
			if r, ok := n[k]; ok {
				s.shift[i] = c.Compile(r)
			}
		}
		return s
	case "minecraft:shift_a":
		return &shiftS{n: c.Noise(str(n["noise"])), kind: 'a'}
	case "minecraft:shift_b":
		return &shiftS{n: c.Noise(str(n["noise"])), kind: 'b'}
	case "minecraft:shift":
		return &shiftS{n: c.Noise(str(n["noise"])), kind: 's'}
	case "minecraft:gradient":
		return c.gradient(n)
	case "minecraft:old_blended_noise":
		return c.blended(n)
	case "minecraft:clamp":
		return &clampS{c.Compile(n["input"]), f32(n["min"]), f32(n["max"])}
	case "minecraft:lerp":
		return &lerpS{c.Compile(n["alpha"]), c.Compile(n["first"]), c.Compile(n["second"])}
	case "minecraft:range_choice":
		return &rangeChoiceS{c.Compile(n["input"]), f32(n["min_inclusive"]), f32(n["max_exclusive"]),
			c.Compile(n["when_in_range"]), c.Compile(n["when_out_of_range"])}
	case "minecraft:interval_select":
		return c.intervalSelect(n)
	case "minecraft:find_top_surface":
		return &findTopS{c.Compile(n["density"]), c.Compile(n["upper_bound"]), i32(n["lower_bound"]), i32(n["cell_height"])}
	case "minecraft:slice":
		return &sliceS{c.Compile(n["input"]), str(n["axis"]), i32(n["coordinate"])}
	case "minecraft:spline":
		return &splineS{c.spline(n["spline"])}
	case "minecraft:pow":
		return c.pow(n)
	case "minecraft:add", "minecraft:sub", "minecraft:mul", "minecraft:div", "minecraft:min", "minecraft:max":
		return c.binary(ty[len("minecraft:"):], n["left"], n["right"])
	}
	if u, ok := unaryOps[ty[len("minecraft:"):]]; ok {
		return &unaryS{c.Compile(n["input"]), u}
	}
	panic(fmt.Sprintf("density: type %s is not implemented", ty))
}

// ---- 生成系 ----

type constS float32

func (s constS) Sample(x, y, z int32) float32 { return float32(s) }

type noiseS struct {
	noise noise.Getter
	xz, y float64
	shift [3]Sampler
}

func (s *noiseS) Sample(x, y, z int32) float32 {
	px := float64(x) * s.xz
	py := float64(y) * s.y
	pz := float64(z) * s.xz
	if s.shift[0] != nil || s.shift[1] != nil || s.shift[2] != nil {
		px += float64(sampleOr0(s.shift[0], x, y, z))
		if s.shift[1] != nil {
			py += float64(s.shift[1].Sample(x, y, z))
		}
		pz += float64(sampleOr0(s.shift[2], x, y, z))
	}
	return s.noise.Get(px, py, pz)
}

func sampleOr0(s Sampler, x, y, z int32) float32 {
	if s == nil {
		return 0
	}
	return s.Sample(x, y, z)
}

type shiftS struct {
	n    noise.Getter
	kind byte
}

func (s *shiftS) Sample(x, y, z int32) float32 {
	switch s.kind {
	case 'a':
		return float32(s.n.Get(float64(x)*0.25, float64(y)*0, float64(z)*0.25) * 4)
	case 'b':
		return float32(s.n.Get(float64(z)*0.25, float64(x)*0.25, 0) * 4)
	default:
		return float32(s.n.Get(float64(x)*0.25, float64(y)*0.25, float64(z)*0.25) * 4)
	}
}

type gradientS struct {
	axis             byte
	mode             byte // c=clamp r=repeat m=mirrored
	from, lo, hi, rg int32
	fromValue, k     float32
}

func (c *Compiler) gradient(n node) Sampler {
	from, to := i32(n["from_coordinate"]), i32(n["to_coordinate"])
	fv, tv := f32(n["from_value"]), f32(n["to_value"])
	rg := to - from
	s := &gradientS{axis: str(n["axis"])[0], from: from, rg: rg, fromValue: fv, k: float32((tv - fv) / float32(rg))}
	mode := "clamp_to_edge"
	if m, ok := n["tiling"]; ok {
		mode = str(m)
	}
	switch mode {
	case "clamp_to_edge":
		s.mode = 'c'
		s.lo, s.hi = min(from, to), max(from, to)
	case "repeat":
		s.mode = 'r'
	case "mirrored_repeat":
		s.mode = 'm'
	default:
		panic("density: tiling " + mode)
	}
	return s
}

func (s *gradientS) Sample(x, y, z int32) float32 {
	v := y
	switch s.axis {
	case 'x':
		v = x
	case 'z':
		v = z
	}
	switch s.mode {
	case 'c':
		d := clampI(v, s.lo, s.hi) - s.from
		return s.fromValue + float32(float32(d)*s.k)
	case 'r':
		return s.fromValue + float32(float32(floorMod(v-s.from, s.rg))*s.k)
	default:
		d := v - s.from
		q := floorDiv(d, s.rg)
		r := d - q*s.rg
		if q&1 == 0 {
			return s.fromValue + float32(float32(r)*s.k)
		}
		return s.fromValue + float32(float32(s.rg-r)*s.k)
	}
}

// old_blended_noise(BlendedNoise)
func (c *Compiler) blended(n node) Sampler {
	xzScale, yScale := f64(n["xz_scale"]), f64(n["y_scale"])
	xzFactor, yFactor := f64(n["xz_factor"]), f64(n["y_factor"])
	smear := f64(n["smear_scale_multiplier"])
	var r rng.Source
	if c.Legacy {
		r = rng.NewLegacy(c.Seed)
	} else {
		r = c.random.FromHashOf("minecraft:terrain")
	}
	xzMul := 684.412 * xzScale
	yMul := 684.412 * yScale
	d2 := yMul * smear
	d4 := d2 / yFactor
	minL := noise.CreateFbm(r, -15, d2, 0.9999847412109375)
	maxL := noise.CreateFbm(r, -15, d2, 0.9999847412109375)
	main := noise.CreateFbm(r, -7, d4, 12.75)
	return &lerpS{
		alpha:  &clampS{&addConstS{&noiseS{noise: main, xz: xzMul / xzFactor, y: yMul / yFactor}, 0.5}, 0, 1},
		first:  &noiseS{noise: minL, xz: xzMul, y: yMul},
		second: &noiseS{noise: maxL, xz: xzMul, y: yMul},
	}
}

// ---- 演算 ----

type clampS struct {
	in     Sampler
	lo, hi float32
}

func (s *clampS) Sample(x, y, z int32) float32 { return clampF(s.in.Sample(x, y, z), s.lo, s.hi) }

type lerpS struct{ alpha, first, second Sampler }

func (s *lerpS) Sample(x, y, z int32) float32 {
	a := s.alpha.Sample(x, y, z)
	if a == 0 {
		return s.first.Sample(x, y, z)
	}
	if a == 1 {
		return s.second.Sample(x, y, z)
	}
	f := s.first.Sample(x, y, z)
	return lerpF(a, f, s.second.Sample(x, y, z))
}

type rangeChoiceS struct {
	in       Sampler
	lo, hi   float32
	inR, out Sampler
}

func (s *rangeChoiceS) Sample(x, y, z int32) float32 {
	v := s.in.Sample(x, y, z)
	if v >= s.lo && v < s.hi {
		return s.inR.Sample(x, y, z)
	}
	return s.out.Sample(x, y, z)
}

type intervalSelectS struct {
	in         Sampler
	thresholds []float32
	fs         []Sampler
}

func (c *Compiler) intervalSelect(n node) Sampler {
	s := &intervalSelectS{in: c.Compile(n["input"])}
	var th []json.RawMessage
	var fs []json.RawMessage
	json.Unmarshal(n["thresholds"], &th)
	json.Unmarshal(n["functions"], &fs)
	for _, t := range th {
		s.thresholds = append(s.thresholds, f32(t))
	}
	for _, f := range fs {
		s.fs = append(s.fs, c.Compile(f))
	}
	return s
}

func (s *intervalSelectS) Sample(x, y, z int32) float32 {
	v := s.in.Sample(x, y, z)
	i := len(s.fs) - 1
	for k, t := range s.thresholds {
		if v < t {
			i = k
			break
		}
	}
	return s.fs[i].Sample(x, y, z)
}

type findTopS struct {
	density, upper    Sampler
	lower, cellHeight int32
}

func (s *findTopS) Sample(x, y, z int32) float32 {
	u := s.upper.Sample(x, y, z)
	start := floorF(u/float32(s.cellHeight)) * s.cellHeight
	if start <= s.lower {
		return float32(s.lower)
	}
	for yy := start; yy >= s.lower; yy -= s.cellHeight {
		if s.density.Sample(x, yy, z) > 0 {
			return float32(yy)
		}
	}
	return float32(s.lower)
}

type sliceS struct {
	in    Sampler
	axis  string
	coord int32
}

func (s *sliceS) Sample(x, y, z int32) float32 {
	switch s.axis {
	case "x":
		return s.in.Sample(s.coord, y, z)
	case "y":
		return s.in.Sample(x, s.coord, z)
	default:
		return s.in.Sample(x, y, s.coord)
	}
}

type interpolated struct {
	in          Sampler
	cxz, cy     int32
	point       bool
	invXz, invY float32
	memo        map[[3]int32]float32 // BeginMemo で有効になる角の値の記憶(位置の純関数なので結果は変わらない)
	memoOn      bool
	cc          *cornerCache // BeginVolume で有効になる角の値のキャッシュ(結果は変えない)
}

// cornerCache は 1 つの interpolated の入力関数の「セル角」の値を、BeginVolume で指定した範囲について覚える。
// 角の値は点の純関数なので、覚えても結果は変わらない(ブロックごとに 8 角を計算し直さずに済む)。
type cornerCache struct {
	ox, oy, oz int32
	nx, ny, nz int32
	vals       []float32
	gen        []uint32
	cur        uint32 // 現在の世代(gen[i] == cur の角だけ有効)
}

func (s *interpolated) Sample(x, y, z int32) float32 {
	rx, ry, rz := floorMod(x, s.cxz), floorMod(y, s.cy), floorMod(z, s.cxz)
	if !s.point {
		return s.volumeSample(x-rx, y-ry, z-rz, rx, ry, rz)
	}
	if rx == 0 && ry == 0 && rz == 0 {
		return s.in.Sample(x, y, z)
	}
	x0, y0, z0 := x-rx, y-ry, z-rz
	x1, y1, z1 := x0+s.cxz, y0+s.cy, z0+s.cxz
	return noise.Lerp3(float32(rx)/float32(s.cxz), float32(ry)/float32(s.cy), float32(rz)/float32(s.cxz),
		s.in.Sample(x0, y0, z0), s.in.Sample(x1, y0, z0), s.in.Sample(x0, y1, z0), s.in.Sample(x1, y1, z0),
		s.in.Sample(x0, y0, z1), s.in.Sample(x1, y0, z1), s.in.Sample(x0, y1, z1), s.in.Sample(x1, y1, z1))
}

// ---- 単項 ----

type unaryFn func(float32) float32

var unaryOps = map[string]unaryFn{
	"abs":    func(v float32) float32 { return float32(math.Abs(float64(v))) },
	"square": func(v float32) float32 { return v * v },
	"cube":   cubeF,
	"sqrt":   func(v float32) float32 { return float32(math.Sqrt(float64(v))) },
	"half_negative": func(v float32) float32 {
		if v > 0 {
			return v
		}
		return v * 0.5
	},
	"quarter_negative": func(v float32) float32 {
		if v > 0 {
			return v
		}
		return v * 0.25
	},
	"reciprocal": func(v float32) float32 { return 1 / v },
	"negate":     func(v float32) float32 { return -v },
	"squeeze": func(v float32) float32 {
		c := clampF(v, -1, 1)
		return c/2 - cubeF(c)/24
	},
	"log":  func(v float32) float32 { return float32(math.Log(float64(v))) },
	"sign": signumF,
}

type unaryS struct {
	in Sampler
	f  unaryFn
}

func (s *unaryS) Sample(x, y, z int32) float32 { return s.f(s.in.Sample(x, y, z)) }

// ---- 二項(BinaryFunction.compileSampler の定数特化を再現) ----

type addS struct{ l, r Sampler }
type addConstS struct {
	l Sampler
	c float32
}
type subS struct{ l, r Sampler }
type constSubS struct {
	c float32
	r Sampler
}
type mulS struct{ l, r Sampler }
type mulConstS struct {
	l Sampler
	c float32
}
type divS struct{ l, r Sampler }
type constDivS struct {
	c float32
	r Sampler
}
type minS struct{ l, r Sampler }
type minConstS struct {
	l Sampler
	c float32
}
type maxS struct{ l, r Sampler }
type maxConstS struct {
	l Sampler
	c float32
}

func (s *addS) Sample(x, y, z int32) float32      { return s.l.Sample(x, y, z) + s.r.Sample(x, y, z) }
func (s *addConstS) Sample(x, y, z int32) float32 { return s.l.Sample(x, y, z) + s.c }
func (s *subS) Sample(x, y, z int32) float32      { return s.l.Sample(x, y, z) - s.r.Sample(x, y, z) }
func (s *constSubS) Sample(x, y, z int32) float32 { return s.c - s.r.Sample(x, y, z) }
func (s *mulS) Sample(x, y, z int32) float32 {
	l := s.l.Sample(x, y, z)
	if l == 0 {
		return 0
	}
	return l * s.r.Sample(x, y, z)
}
func (s *mulConstS) Sample(x, y, z int32) float32 { return s.l.Sample(x, y, z) * s.c }
func (s *divS) Sample(x, y, z int32) float32 {
	l := s.l.Sample(x, y, z)
	if l == 0 {
		return 0
	}
	return l / s.r.Sample(x, y, z)
}
func (s *constDivS) Sample(x, y, z int32) float32 { return s.c / s.r.Sample(x, y, z) }
func (s *minS) Sample(x, y, z int32) float32 {
	return jminF(s.l.Sample(x, y, z), s.r.Sample(x, y, z))
}
func (s *minConstS) Sample(x, y, z int32) float32 { return jminF(s.l.Sample(x, y, z), s.c) }
func (s *maxS) Sample(x, y, z int32) float32 {
	return jmaxF(s.l.Sample(x, y, z), s.r.Sample(x, y, z))
}
func (s *maxConstS) Sample(x, y, z int32) float32 { return jmaxF(s.l.Sample(x, y, z), s.c) }

func (c *Compiler) binary(op string, lraw, rraw json.RawMessage) Sampler {
	lc, lIsC := constOf(lraw)
	rc, rIsC := constOf(rraw)
	var l, r Sampler
	if !lIsC {
		l = c.Compile(lraw)
	}
	if !rIsC {
		r = c.Compile(rraw)
	}
	if lIsC && rIsC {
		// バニラは左を定数として扱う(右も ConstantFunction の Sampler)
		r = constS(rc)
		rIsC = false
	}
	switch op {
	case "add":
		switch {
		case lIsC:
			return &addConstS{r, lc}
		case rIsC:
			return &addConstS{l, rc}
		}
		return &addS{l, r}
	case "sub":
		switch {
		case lIsC:
			return &constSubS{lc, r}
		case rIsC:
			return &addConstS{l, -rc}
		}
		return &subS{l, r}
	case "mul":
		switch {
		case lIsC:
			return &mulConstS{r, lc}
		case rIsC:
			return &mulConstS{l, rc}
		}
		return &mulS{l, r}
	case "div":
		switch {
		case lIsC:
			return &constDivS{lc, r}
		case rIsC:
			return &mulConstS{l, 1 / rc}
		}
		return &divS{l, r}
	case "min":
		switch {
		case lIsC:
			return &minConstS{r, lc}
		case rIsC:
			return &minConstS{l, rc}
		}
		return &minS{l, r}
	case "max":
		switch {
		case lIsC:
			return &maxConstS{r, lc}
		case rIsC:
			return &maxConstS{l, rc}
		}
		return &maxS{l, r}
	}
	panic(op)
}

// ---- pow ----

type powS struct {
	base, exp   Sampler
	cBase, cExp float64
	kind        byte
}

func (c *Compiler) pow(n node) Sampler {
	bc, bIsC := constOf(n["base"])
	ec, eIsC := constOf(n["exponent"])
	switch {
	case bIsC && !eIsC:
		return &powS{exp: c.Compile(n["exponent"]), cBase: float64(bc), kind: 'b'}
	case eIsC:
		return &powS{base: c.Compile(n["base"]), cExp: float64(ec), kind: 'e'}
	}
	return &powS{base: c.Compile(n["base"]), exp: c.Compile(n["exponent"])}
}

func (s *powS) Sample(x, y, z int32) float32 {
	switch s.kind {
	case 'b':
		return float32(math.Pow(s.cBase, float64(s.exp.Sample(x, y, z))))
	case 'e':
		return float32(math.Pow(float64(s.base.Sample(x, y, z)), s.cExp))
	}
	return float32(math.Pow(float64(s.base.Sample(x, y, z)), float64(s.exp.Sample(x, y, z))))
}

// volumeSample は InterpolatedFunction$Sampler.sampleWithBlockStep / fillCell の計算順序を再現する
// (セルに揃ったチャンク範囲を塗るときの値)。
func (s *interpolated) volumeSample(x0, y0, z0, dx, dy, dz int32) float32 {
	x1, y1, z1 := x0+s.cxz, y0+s.cy, z0+s.cxz
	v000 := s.corner(x0, y0, z0)
	v100 := s.corner(x1, y0, z0)
	v010 := s.corner(x0, y1, z0)
	v110 := s.corner(x1, y1, z0)
	v001 := s.corner(x0, y0, z1)
	v101 := s.corner(x1, y0, z1)
	v011 := s.corner(x0, y1, z1)
	v111 := s.corner(x1, y1, z1)
	tz := float32(dz) * s.invXz
	a := lerpF(tz, v000, v001)
	b := lerpF(tz, v010, v011)
	c := lerpF(tz, v100, v101)
	d := lerpF(tz, v110, v111)
	tx := float32(dx) * s.invXz
	lo := lerpF(tx, a, c)
	hi := lerpF(tx, b, d)
	step := float32((hi - lo) * s.invY)
	v := lo + float32(step*0)
	for i := int32(0); i < dy; i++ {
		v += step
	}
	return v
}

// corner は入力関数の角の値(キャッシュ有効時は覚えた値)。
func (s *interpolated) corner(x, y, z int32) float32 {
	c := s.cc
	if c == nil {
		if s.memoOn {
			k := [3]int32{x, y, z}
			if v, ok := s.memo[k]; ok {
				return v
			}
			v := s.in.Sample(x, y, z)
			if len(s.memo) >= 1<<22 {
				s.memo = map[[3]int32]float32{}
			}
			s.memo[k] = v
			return v
		}
		return s.in.Sample(x, y, z)
	}
	dx, dy, dz := x-c.ox, y-c.oy, z-c.oz
	if dx < 0 || dy < 0 || dz < 0 || dx%s.cxz != 0 || dy%s.cy != 0 || dz%s.cxz != 0 {
		return s.in.Sample(x, y, z)
	}
	ix, iy, iz := dx/s.cxz, dy/s.cy, dz/s.cxz
	if ix >= c.nx || iy >= c.ny || iz >= c.nz {
		return s.in.Sample(x, y, z)
	}
	i := (iy*c.nz+iz)*c.nx + ix
	if c.gen[i] == c.cur {
		return c.vals[i]
	}
	v := s.in.Sample(x, y, z)
	c.vals[i], c.gen[i] = v, c.cur
	return v
}

// BeginVolume は原点 (ox,oy,oz)・大きさ (sx,sy,sz) の範囲(両端の角を含む)で interpolated の角の値を
// 覚えるようにし、以前の値を捨てる。結果は変わらない(速度だけ)。この Compiler から作った Sampler は
// BeginVolume 以降、1 つの goroutine からだけ使うこと。範囲がセルに揃っていない関数はキャッシュしない。
func (c *Compiler) BeginVolume(ox, oy, oz, sx, sy, sz int32) {
	for _, ip := range c.interps {
		if ox%ip.cxz != 0 || oy%ip.cy != 0 || oz%ip.cxz != 0 || sx%ip.cxz != 0 || sy%ip.cy != 0 || sz%ip.cxz != 0 {
			ip.cc = nil
			continue
		}
		nx, ny, nz := sx/ip.cxz+1, sy/ip.cy+1, sz/ip.cxz+1
		cc := ip.cc
		if cc == nil || int(nx*ny*nz) != len(cc.vals) {
			cc = &cornerCache{vals: make([]float32, nx*ny*nz), gen: make([]uint32, nx*ny*nz)}
			ip.cc = cc
		}
		cc.ox, cc.oy, cc.oz, cc.nx, cc.ny, cc.nz = ox, oy, oz, nx, ny, nz
		cc.cur++
	}
}

// EndVolume は BeginVolume で有効にしたキャッシュを無効にする。
func (c *Compiler) EndVolume() {
	for _, ip := range c.interps {
		ip.cc = nil
	}
}

// PositionalFactory は RandomState.getOrCreateRandomFactory(id)(ルート乱数 → fromHashOf(id) → forkPositional)。
func (c *Compiler) PositionalFactory(id string) rng.Positional {
	return c.random.FromHashOf(fullID(id)).ForkPositional()
}

// Random はルートの位置乱数ファクトリ(RandomState.random)。
func (c *Compiler) Random() rng.Positional { return c.random }

// SetCornerMemo は interpolated の角の値を位置ごとに(上限つきで)覚えるかを切り替える。
// 角の値は位置の純関数なので結果は変わらない。列の高さ(BaseHeight)を何度も引くとき、隣の列と角を共有して速くする。
func (c *Compiler) SetCornerMemo(on bool) {
	for _, ip := range c.interps {
		ip.memoOn = on
		if on && ip.memo == nil {
			ip.memo = map[[3]int32]float32{}
		}
	}
}
