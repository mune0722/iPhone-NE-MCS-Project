package density

import (
	"bytes"
	"encoding/json"
	"sort"
)

// CubicSpline(Constant / Multipoint)を float で評価する。
type spline interface {
	eval(x, y, z int32) float32
}

type splineConst float32

func (s splineConst) eval(x, y, z int32) float32 { return float32(s) }

type splineMulti struct {
	coord       Sampler
	locations   []float32
	values      []spline
	derivatives []float32
}

func (c *Compiler) spline(raw json.RawMessage) spline {
	t := bytes.TrimSpace(raw)
	if v, ok := constOf(t); ok && t[0] != '{' {
		return splineConst(v)
	}
	var n struct {
		Coordinate json.RawMessage `json:"coordinate"`
		Points     []struct {
			Location   json.RawMessage `json:"location"`
			Value      json.RawMessage `json:"value"`
			Derivative json.RawMessage `json:"derivative"`
		} `json:"points"`
	}
	if err := json.Unmarshal(t, &n); err != nil {
		panic(err)
	}
	s := &splineMulti{coord: c.Compile(n.Coordinate)}
	for _, p := range n.Points {
		s.locations = append(s.locations, f32(p.Location))
		s.values = append(s.values, c.spline(p.Value))
		s.derivatives = append(s.derivatives, f32(p.Derivative))
	}
	return s
}

func linearExtend(v float32, loc []float32, val float32, der []float32, i int) float32 {
	d := der[i]
	if d == 0 {
		return val
	}
	return val + float32(d*(v-loc[i]))
}

func (s *splineMulti) eval(x, y, z int32) float32 {
	v := s.coord.Sample(x, y, z)
	// Mth.binarySearch(0, n, i -> v < loc[i]) - 1
	start := sort.Search(len(s.locations), func(i int) bool { return v < s.locations[i] }) - 1
	last := len(s.locations) - 1
	if start < 0 {
		return linearExtend(v, s.locations, s.values[0].eval(x, y, z), s.derivatives, 0)
	}
	if start == last {
		return linearExtend(v, s.locations, s.values[last].eval(x, y, z), s.derivatives, last)
	}
	l0, l1 := s.locations[start], s.locations[start+1]
	t := (v - l0) / (l1 - l0)
	d0, d1 := s.derivatives[start], s.derivatives[start+1]
	v0 := s.values[start].eval(x, y, z)
	v1 := s.values[start+1].eval(x, y, z)
	a := float32(d0*(l1-l0)) - (v1 - v0)
	b := float32(-d1*(l1-l0)) + (v1 - v0)
	return lerpF(t, v0, v1) + float32(float32(t*(1-t))*lerpF(t, a, b))
}

type splineS struct{ s spline }

func (s *splineS) Sample(x, y, z int32) float32 { return s.s.eval(x, y, z) }
