package command

import (
	"math"
	"strings"
)

// 座標引数(WorldCoordinates / LocalCoordinates)。

type worldCoord struct {
	relative bool
	value    float64
}

func (c worldCoord) get(base float64) float64 {
	if c.relative {
		return base + c.value
	}
	return c.value
}

// Coordinates は vec3 / block_pos / vec2 / column_pos / rotation の引数。
type Coordinates struct {
	local   bool
	x, y, z worldCoord // local のときは left, up, forward
}

func isRelative(r *Reader) bool {
	if r.CanRead() && r.Peek() == '~' {
		r.Skip()
		return true
	}
	return false
}

func parseCoordInt(r *Reader) (worldCoord, *SyntaxError) {
	if r.CanRead() && r.Peek() == '^' {
		return worldCoord{}, r.Err("argument.pos.mixed")
	}
	if !r.CanRead() {
		return worldCoord{}, r.Err("argument.pos.missing.int")
	}
	rel := isRelative(r)
	var v float64
	if r.CanRead() && r.Peek() != ' ' {
		if rel {
			d, err := r.ReadDouble()
			if err != nil {
				return worldCoord{}, err
			}
			v = d
		} else {
			i, err := r.ReadInt()
			if err != nil {
				return worldCoord{}, err
			}
			v = float64(i)
		}
	}
	return worldCoord{rel, v}, nil
}

func parseCoordDouble(r *Reader, center bool) (worldCoord, *SyntaxError) {
	if r.CanRead() && r.Peek() == '^' {
		return worldCoord{}, r.Err("argument.pos.mixed")
	}
	if !r.CanRead() {
		return worldCoord{}, r.Err("argument.pos.missing.double")
	}
	start := r.Pos
	rel := isRelative(r)
	var v float64
	if r.CanRead() && r.Peek() != ' ' {
		d, err := r.ReadDouble()
		if err != nil {
			return worldCoord{}, err
		}
		v = d
	}
	if !rel && center && !strings.Contains(r.In[start:r.Pos], ".") {
		v += 0.5
	}
	return worldCoord{rel, v}, nil
}

func parseLocal(r *Reader) (*Coordinates, *SyntaxError) {
	start := r.Pos
	var c [3]worldCoord
	for i := 0; i < 3; i++ {
		if i > 0 {
			if !r.CanRead() || r.Peek() != ' ' {
				r.Pos = start
				return nil, r.Err("argument.pos3d.incomplete")
			}
			r.Skip()
		}
		if !r.CanRead() || r.Peek() != '^' {
			r.Pos = start
			return nil, r.Err("argument.pos.mixed")
		}
		r.Skip()
		var v float64
		if r.CanRead() && r.Peek() != ' ' {
			d, err := r.ReadDouble()
			if err != nil {
				return nil, err
			}
			v = d
		}
		c[i] = worldCoord{true, v}
	}
	return &Coordinates{local: true, x: c[0], y: c[1], z: c[2]}, nil
}

func parseVec3(r *Reader, center bool) (*Coordinates, *SyntaxError) {
	if r.CanRead() && r.Peek() == '^' {
		return parseLocal(r)
	}
	start := r.Pos
	x, err := parseCoordDouble(r, center)
	if err != nil {
		return nil, err
	}
	if !r.CanRead() || r.Peek() != ' ' {
		r.Pos = start
		return nil, r.Err("argument.pos3d.incomplete")
	}
	r.Skip()
	y, err := parseCoordDouble(r, false)
	if err != nil {
		return nil, err
	}
	if !r.CanRead() || r.Peek() != ' ' {
		r.Pos = start
		return nil, r.Err("argument.pos3d.incomplete")
	}
	r.Skip()
	z, err := parseCoordDouble(r, center)
	if err != nil {
		return nil, err
	}
	return &Coordinates{x: x, y: y, z: z}, nil
}

func parseBlockPos(r *Reader) (*Coordinates, *SyntaxError) {
	if r.CanRead() && r.Peek() == '^' {
		return parseLocal(r)
	}
	start := r.Pos
	x, err := parseCoordInt(r)
	if err != nil {
		return nil, err
	}
	if !r.CanRead() || r.Peek() != ' ' {
		r.Pos = start
		return nil, r.Err("argument.pos3d.incomplete")
	}
	r.Skip()
	y, err := parseCoordInt(r)
	if err != nil {
		return nil, err
	}
	if !r.CanRead() || r.Peek() != ' ' {
		r.Pos = start
		return nil, r.Err("argument.pos3d.incomplete")
	}
	r.Skip()
	z, err := parseCoordInt(r)
	if err != nil {
		return nil, err
	}
	return &Coordinates{x: x, y: y, z: z}, nil
}

func parseVec2(r *Reader, center bool) (*Coordinates, *SyntaxError) {
	start := r.Pos
	x, err := parseCoordDouble(r, center)
	if err != nil {
		return nil, err
	}
	if !r.CanRead() || r.Peek() != ' ' {
		r.Pos = start
		return nil, r.Err("argument.pos2d.incomplete")
	}
	r.Skip()
	z, err := parseCoordDouble(r, center)
	if err != nil {
		return nil, err
	}
	return &Coordinates{x: x, z: z, y: worldCoord{true, 0}}, nil
}

func parseColumnPos(r *Reader) (*Coordinates, *SyntaxError) {
	start := r.Pos
	x, err := parseCoordInt(r)
	if err != nil {
		return nil, err
	}
	if !r.CanRead() || r.Peek() != ' ' {
		r.Pos = start
		return nil, r.Err("argument.pos2d.incomplete")
	}
	r.Skip()
	z, err := parseCoordInt(r)
	if err != nil {
		return nil, err
	}
	return &Coordinates{x: x, z: z, y: worldCoord{true, 0}}, nil
}

// parseRotation は yaw pitch の順(RotationArgument)。
func parseRotation(r *Reader) (*Coordinates, *SyntaxError) {
	start := r.Pos
	yaw, err := parseCoordDouble(r, false)
	if err != nil {
		return nil, err
	}
	if !r.CanRead() || r.Peek() != ' ' {
		r.Pos = start
		return nil, r.Err("argument.rotation.incomplete")
	}
	r.Skip()
	pitch, err := parseCoordDouble(r, false)
	if err != nil {
		return nil, err
	}
	return &Coordinates{x: yaw, y: pitch}, nil
}

// Position は getPosition(source)。
func (c *Coordinates) Position(s *Source) Vec3 {
	if c.local {
		return c.localPos(s)
	}
	return Vec3{c.x.get(s.Pos.X), c.y.get(s.Pos.Y), c.z.get(s.Pos.Z)}
}

func (c *Coordinates) localPos(s *Source) Vec3 {
	a := s.AnchorPos()
	const rad = math.Pi / 180
	yCos := math.Cos(float64(float32(float64(s.Yaw)+90)) * rad)
	ySin := math.Sin(float64(float32(float64(s.Yaw)+90)) * rad)
	xCos := math.Cos(float64(-s.Pitch) * rad)
	xSin := math.Sin(float64(-s.Pitch) * rad)
	xCosAlt := math.Cos(float64(-s.Pitch+90) * rad)
	xSinAlt := math.Sin(float64(-s.Pitch+90) * rad)
	f := Vec3{yCos * xCos, xSin, ySin * xCos}
	u := Vec3{yCos * xCosAlt, xSinAlt, ySin * xCosAlt}
	l := Vec3{-(f.Y*u.Z - f.Z*u.Y), -(f.Z*u.X - f.X*u.Z), -(f.X*u.Y - f.Y*u.X)}
	xx, yy, zz := c.x.value, c.y.value, c.z.value
	return Vec3{a.X + l.X*xx + u.X*yy + f.X*zz, a.Y + l.Y*xx + u.Y*yy + f.Y*zz, a.Z + l.Z*xx + u.Z*yy + f.Z*zz}
}

// BlockPos は getBlockPos(floor)。
func (c *Coordinates) BlockPos(s *Source) [3]int {
	p := c.Position(s)
	return [3]int{int(math.Floor(p.X)), int(math.Floor(p.Y)), int(math.Floor(p.Z))}
}

// Rotation は (pitch, yaw) ではなく (yaw, pitch)(getRotation: 相対はソースの向きから、wrapDegrees)。
func (c *Coordinates) Rotation(s *Source) (yaw, pitch float32) {
	return float32(wrapDegrees(c.x.get(float64(s.Yaw)))), float32(wrapDegrees(c.y.get(float64(s.Pitch))))
}

func (c *Coordinates) IsXRelative() bool { return c.x.relative }
func (c *Coordinates) IsYRelative() bool { return c.y.relative }
func (c *Coordinates) IsZRelative() bool { return c.z.relative }
func (c *Coordinates) IsLocal() bool     { return c.local }

func wrapDegrees(v float64) float64 {
	d := math.Mod(v, 360)
	if d >= 180 {
		d -= 360
	}
	if d < -180 {
		d += 360
	}
	return d
}
