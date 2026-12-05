// Package engine はワールドの1tickを計算するエンジン。
//
// 入出力はどのエンジンでも同じ形にそろえる(iOS の Core ML 版もこれに合わせる)。
//
//	入力 5面: block_id, water, crop_age, rand(0〜255), players
//	出力 7面: block_light, sky_light, redstone, lamp_lit, water_next, crop_next, path_reach
//
// 各面は [y][z][x] 順の uint8 を並べたもの。
package engine

import (
	"fmt"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/palette"
)

const (
	NumIn  = 5
	NumOut = 7

	InBlock, InWater, InCrop, InRand, InPlayers = 0, 1, 2, 3, 4

	OutBlockLight, OutSkyLight, OutRedstone, OutLampLit, OutWater, OutCrop, OutPath = 0, 1, 2, 3, 4, 5, 6

	PathRange    = 32
	CropGrowthK  = 16
	CropMinLight = 9
)

// Engine は tick を計算するもの。Tick は入力5面を受け取り出力7面を返す。
type Engine interface {
	Name() string
	Tick(in []byte) ([]byte, error)
}

type Shape struct{ Y, Z, X int }

func (s Shape) N() int { return s.Y * s.Z * s.X }

// CPU はふつうの CPU 実装(幅優先探索)。NPU 版との速度比較と答え合わせに使う。
type CPU struct {
	S Shape

	lv   []int16
	q    [][]int32
	dist []int16
}

func NewCPU(s Shape) *CPU {
	return &CPU{S: s, lv: make([]int16, s.N()), dist: make([]int16, s.N()), q: make([][]int32, 16)}
}

func (c *CPU) Name() string { return "CPU (Go)" }

type move struct{ dy, dz, dx int }

var n6 = []move{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}
var n4 = []move{{0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}
var walk = func() []move {
	var m []move
	for _, dy := range []int{-1, 0, 1} {
		for _, h := range n4 {
			m = append(m, move{dy, h.dz, h.dx})
		}
	}
	return m
}()

func (c *CPU) idx(y, z, x int) int { return (y*c.S.Z+z)*c.S.X + x }

// spread はバケツ式の幅優先で「減衰付き最大値伝播」をする。src/out は同じ配列でよい。
func (c *CPU) spread(level []int16, atten func(i int) int16, moves []move) {
	S := c.S
	for i := range c.q {
		c.q[i] = c.q[i][:0]
	}
	for i, v := range level {
		if v > 0 {
			c.q[v] = append(c.q[v], int32(i))
		}
	}
	for lvl := int16(15); lvl >= 1; lvl-- {
		for k := 0; k < len(c.q[lvl]); k++ {
			i := int(c.q[lvl][k])
			if level[i] != lvl {
				continue
			}
			x := i % S.X
			z := (i / S.X) % S.Z
			y := i / (S.X * S.Z)
			for _, m := range moves {
				ny, nz, nx := y+m.dy, z+m.dz, x+m.dx
				if ny < 0 || ny >= S.Y || nz < 0 || nz >= S.Z || nx < 0 || nx >= S.X {
					continue
				}
				j := c.idx(ny, nz, nx)
				v := lvl - atten(j)
				if v > level[j] {
					level[j] = v
					c.q[v] = append(c.q[v], int32(j))
				}
			}
		}
	}
}

func (c *CPU) Tick(in []byte) ([]byte, error) {
	S := c.S
	N := S.N()
	if len(in) != N*NumIn {
		return nil, fmt.Errorf("入力の大きさが違う: %d (期待 %d)", len(in), N*NumIn)
	}
	out := make([]byte, N*NumOut)
	bid := in[InBlock*N : (InBlock+1)*N]
	water := in[InWater*N : (InWater+1)*N]
	crop := in[InCrop*N : (InCrop+1)*N]
	rnd := in[InRand*N : (InRand+1)*N]
	players := in[InPlayers*N : (InPlayers+1)*N]
	plane := func(k int) []byte { return out[k*N : (k+1)*N] }

	prop := func(i int) palette.Props {
		b := int(bid[i])
		if b >= palette.NumBlocks {
			return palette.Props{}
		}
		return palette.Table[b]
	}
	is := func(i int, b int) bool { return int(bid[i]) == b }
	neighborIs := func(i int, b int) bool {
		x := i % S.X
		z := (i / S.X) % S.Z
		y := i / (S.X * S.Z)
		for _, m := range n6 {
			ny, nz, nx := y+m.dy, z+m.dz, x+m.dx
			if ny < 0 || ny >= S.Y || nz < 0 || nz >= S.Z || nx < 0 || nx >= S.X {
				continue
			}
			if int(bid[c.idx(ny, nz, nx)]) == b {
				return true
			}
		}
		return false
	}

	// レッドストーン
	lv := c.lv
	for i := 0; i < N; i++ {
		lv[i] = 0
		if is(i, palette.RedstoneDust) && neighborIs(i, palette.RedstoneBlock) {
			lv[i] = 15
		}
	}
	c.spread(lv, func(j int) int16 {
		if is(j, palette.RedstoneDust) {
			return 1
		}
		return 99
	}, n4)
	power := plane(OutRedstone)
	for i := 0; i < N; i++ {
		if is(i, palette.RedstoneDust) && lv[i] > 0 {
			power[i] = byte(lv[i])
		}
	}
	lamp := plane(OutLampLit)
	for i := 0; i < N; i++ {
		if !is(i, palette.RedstoneLamp) {
			continue
		}
		x := i % S.X
		z := (i / S.X) % S.Z
		y := i / (S.X * S.Z)
		for _, m := range n6 {
			ny, nz, nx := y+m.dy, z+m.dz, x+m.dx
			if ny < 0 || ny >= S.Y || nz < 0 || nz >= S.Z || nx < 0 || nx >= S.X {
				continue
			}
			j := c.idx(ny, nz, nx)
			if power[j] > 0 || is(j, palette.RedstoneBlock) {
				lamp[i] = 1
				break
			}
		}
	}

	// 水の整理
	w := make([]byte, N)
	for i := 0; i < N; i++ {
		if is(i, palette.WaterSource) {
			w[i] = 8
		} else if prop(i).Flowable {
			w[i] = water[i]
		}
	}
	atten := make([]int16, N)
	opa := make([]int16, N)
	for i := 0; i < N; i++ {
		o := int16(prop(i).Opacity)
		if prop(i).Flowable && w[i] > 0 {
			o++
		}
		opa[i] = o
		a := o
		if a < 1 {
			a = 1
		}
		if a > 15 {
			a = 15
		}
		atten[i] = a
	}
	at := func(j int) int16 { return atten[j] }

	// ブロックライト
	for i := 0; i < N; i++ {
		e := int16(prop(i).Emission)
		if lamp[i] > 0 {
			e += 15
		}
		if e > 15 {
			e = 15
		}
		lv[i] = e
	}
	c.spread(lv, at, n6)
	bl := plane(OutBlockLight)
	for i := 0; i < N; i++ {
		bl[i] = byte(lv[i])
	}

	// スカイライト
	for z := 0; z < S.Z; z++ {
		for x := 0; x < S.X; x++ {
			acc := int16(0)
			for y := S.Y - 1; y >= 0; y-- {
				i := c.idx(y, z, x)
				acc += opa[i]
				if acc > 15 {
					acc = 15
				}
				lv[i] = 15 - acc
			}
		}
	}
	c.spread(lv, at, n6)
	sl := plane(OutSkyLight)
	for i := 0; i < N; i++ {
		sl[i] = byte(lv[i])
	}

	// 作物
	cn := plane(OutCrop)
	for i := 0; i < N; i++ {
		if !is(i, palette.Wheat) {
			continue
		}
		a := crop[i]
		light := bl[i]
		if sl[i] > light {
			light = sl[i]
		}
		if light >= CropMinLight && rnd[i] < CropGrowthK {
			a++
		}
		if a > 7 {
			a = 7
		}
		cn[i] = a
	}

	// 水の流れ
	wn := plane(OutWater)
	for y := 0; y < S.Y; y++ {
		for z := 0; z < S.Z; z++ {
			for x := 0; x < S.X; x++ {
				i := c.idx(y, z, x)
				if is(i, palette.WaterSource) {
					wn[i] = 8
					continue
				}
				if !prop(i).Flowable {
					continue
				}
				best := 0
				if y+1 < S.Y && w[c.idx(y+1, z, x)] > 0 {
					best = 8
				}
				for _, m := range n4 {
					nz, nx := z+m.dz, x+m.dx
					if nz < 0 || nz >= S.Z || nx < 0 || nx >= S.X {
						continue
					}
					supported := y == 0 || prop(c.idx(y-1, nz, nx)).Solid
					if supported {
						if v := int(w[c.idx(y, nz, nx)]) - 1; v > best {
							best = v
						}
					}
				}
				wn[i] = byte(best)
			}
		}
	}

	// 経路の距離場
	walkable := make([]bool, N)
	for y := 0; y < S.Y; y++ {
		for z := 0; z < S.Z; z++ {
			for x := 0; x < S.X; x++ {
				i := c.idx(y, z, x)
				up := y+1 >= S.Y || !prop(c.idx(y+1, z, x)).Solid
				down := y == 0 || prop(c.idx(y-1, z, x)).Solid
				walkable[i] = !prop(i).Solid && up && down
			}
		}
	}
	dist := c.dist
	queue := make([]int32, 0, 1024)
	for i := 0; i < N; i++ {
		dist[i] = -1
		if players[i] > 0 && walkable[i] {
			dist[i] = 0
			queue = append(queue, int32(i))
		}
	}
	for k := 0; k < len(queue); k++ {
		i := int(queue[k])
		if dist[i] >= PathRange-1 {
			continue
		}
		x := i % S.X
		z := (i / S.X) % S.Z
		y := i / (S.X * S.Z)
		for _, m := range walk {
			ny, nz, nx := y+m.dy, z+m.dz, x+m.dx
			if ny < 0 || ny >= S.Y || nz < 0 || nz >= S.Z || nx < 0 || nx >= S.X {
				continue
			}
			j := c.idx(ny, nz, nx)
			if walkable[j] && dist[j] < 0 {
				dist[j] = dist[i] + 1
				queue = append(queue, int32(j))
			}
		}
	}
	pr := plane(OutPath)
	for i := 0; i < N; i++ {
		if dist[i] >= 0 {
			pr[i] = byte(PathRange - int(dist[i]))
		}
	}
	return out, nil
}
