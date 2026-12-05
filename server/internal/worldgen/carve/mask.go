package carve

import "math/bits"

// Mask は CarvingMask(チャンク内 x,z と y の範囲の「彫った印」)。
// 添字は CarvingMask.getIndex と同じ (y - minY) + (z + (x << 4)) * height。
type Mask struct {
	MinY, MaxY, Height int32
	bits               []uint64
}

// NewMask は generateCarvers の CarvingMask(minGenY + 1 〜 minGenY + genDepth - 1 - 7)。
func NewMask() *Mask {
	minY := int32(MinGenY + 1)
	maxY := int32(MinGenY + GenDepth - 1 - 7)
	h := maxY - minY + 1
	return &Mask{MinY: minY, MaxY: maxY, Height: h, bits: make([]uint64, (256*int(h)+63)/64)}
}

func (m *Mask) index(x, y, z int32) int { return int(y-m.MinY) + int(z+x<<4)*int(m.Height) }

// Carve は CarverOutput.carve(x, y, z)(x,z はチャンク内 0..15、y は絶対座標)。
func (m *Mask) Carve(x, y, z int32) {
	i := m.index(x, y, z)
	m.bits[i>>6] |= 1 << (uint(i) & 63)
}

// Has は印があるか。
func (m *Mask) Has(x, y, z int32) bool {
	i := m.index(x, y, z)
	return m.bits[i>>6]&(1<<(uint(i)&63)) != 0
}

// Empty は CarvingMask.isEmpty。
func (m *Mask) Empty() bool {
	for _, w := range m.bits {
		if w != 0 {
			return false
		}
	}
	return true
}

// Count は印の数。
func (m *Mask) Count() int {
	n := 0
	for _, w := range m.bits {
		n += bits.OnesCount64(w)
	}
	return n
}

// Visit は CarvingMask.visit と同じ順(列は x → z、列の中は y の小さい区間から)に、
// 連続する印の区間(y0 <= y1、両端を含む)ごとに fn(x, z, y0, y1) を呼ぶ。
func (m *Mask) Visit(fn func(x, z, y0, y1 int32)) {
	h := int(m.Height)
	for col := 0; col < 256; col++ {
		base := col * h
		y := 0
		for y < h {
			i := base + y
			if m.bits[i>>6]&(1<<(uint(i)&63)) == 0 {
				y++
				continue
			}
			s := y
			for y < h {
				j := base + y
				if m.bits[j>>6]&(1<<(uint(j)&63)) == 0 {
					break
				}
				y++
			}
			fn(int32(col>>4), int32(col&15), int32(s)+m.MinY, int32(y-1)+m.MinY)
		}
	}
}
