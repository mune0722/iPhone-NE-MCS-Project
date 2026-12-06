package structure

// Rotation は block.Rotation(NONE, CLOCKWISE_90, CLOCKWISE_180, COUNTERCLOCKWISE_90)。
type Rotation int

const (
	RotNone Rotation = iota
	RotCW90
	RotCW180
	RotCCW90
)

var rotNames = [...]string{"NONE", "CLOCKWISE_90", "CLOCKWISE_180", "COUNTERCLOCKWISE_90"}

func (r Rotation) String() string { return rotNames[r] }

// Transform は StructureTemplate.transform(pos, NONE, rotation, 軸 0,0)(原点を軸にした回転)。
func (r Rotation) Transform(x, y, z int32) (int32, int32, int32) {
	switch r {
	case RotCW90:
		return -z, y, x
	case RotCW180:
		return -x, y, -z
	case RotCCW90:
		return z, y, -x
	}
	return x, y, z
}

// Direction は net.minecraft.core.Direction(DOWN, UP, NORTH, SOUTH, WEST, EAST の順)。
type Direction int

const (
	Down Direction = iota
	Up
	North
	South
	West
	East
)

var dirNames = [...]string{"down", "up", "north", "south", "west", "east"}
var dirStep = [...][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

func (d Direction) Opposite() Direction {
	switch d {
	case Down:
		return Up
	case Up:
		return Down
	case North:
		return South
	case South:
		return North
	case West:
		return East
	}
	return West
}

func dirByName(s string) Direction {
	for i, n := range dirNames {
		if n == s {
			return Direction(i)
		}
	}
	panic("structure: 知らない向き " + s)
}

// Rotate は水平の向きを Y 軸まわりに回す(上下はそのまま)。
func (d Direction) Rotate(r Rotation) Direction {
	if d == Up || d == Down {
		return d
	}
	cw := map[Direction]Direction{North: East, East: South, South: West, West: North}
	for i := Rotation(0); i < r; i++ {
		d = cw[d]
	}
	return d
}

// BBox は BoundingBox(両端を含む)。
type BBox struct{ MinX, MinY, MinZ, MaxX, MaxY, MaxZ int32 }

func (b BBox) Moved(dx, dy, dz int32) BBox {
	return BBox{b.MinX + dx, b.MinY + dy, b.MinZ + dz, b.MaxX + dx, b.MaxY + dy, b.MaxZ + dz}
}

func (b BBox) IsInside(x, y, z int32) bool {
	return x >= b.MinX && x <= b.MaxX && y >= b.MinY && y <= b.MaxY && z >= b.MinZ && z <= b.MaxZ
}

// Encapsulate は点を含むように広げる(BoundingBox.encapsulate(BlockPos))。
func (b *BBox) Encapsulate(x, y, z int32) {
	b.MinX, b.MinY, b.MinZ = min(b.MinX, x), min(b.MinY, y), min(b.MinZ, z)
	b.MaxX, b.MaxY, b.MaxZ = max(b.MaxX, x), max(b.MaxY, y), max(b.MaxZ, z)
}

func (b BBox) YSpan() int32 { return b.MaxY - b.MinY + 1 }

func (b BBox) Intersects(o BBox) bool {
	return b.MaxX >= o.MinX && b.MinX <= o.MaxX && b.MaxZ >= o.MinZ && b.MinZ <= o.MaxZ && b.MaxY >= o.MinY && b.MinY <= o.MaxY
}

// IntersectsXZ は BoundingBox.intersects(minX, minZ, maxX, maxZ)。
func (b BBox) IntersectsXZ(x0, z0, x1, z1 int32) bool {
	return b.MaxX >= x0 && b.MinX <= x1 && b.MaxZ >= z0 && b.MinZ <= z1
}

func (b BBox) Ints() []int32 { return []int32{b.MinX, b.MinY, b.MinZ, b.MaxX, b.MaxY, b.MaxZ} }
