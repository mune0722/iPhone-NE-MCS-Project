package chunk

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

func TestSetGet(t *testing.T) {
	c := New(3, -2)
	stone, _ := blockstate.ID("minecraft:stone", nil)
	water, _ := blockstate.ID("minecraft:water", map[string]string{"level": "0"})
	c.Set(1, -64, 2, uint16(stone))
	c.Set(15, 319, 15, uint16(water))
	if c.Get(1, -64, 2) != uint16(stone) || c.Get(15, 319, 15) != uint16(water) || c.Get(0, 0, 0) != 0 {
		t.Fatal("読み書き")
	}
	if c.Sections[0].NonAir != 1 {
		t.Fatal("NonAir")
	}
	c.Set(1, -64, 2, 0)
	if c.Sections[0].NonAir != 0 {
		t.Fatal("NonAir 戻らない")
	}
	s := c.Sections[0]
	s.SetLight(3, -60, 4, 12, 7)
	if a, b := s.Light(3, -60, 4); a != 12 || b != 7 {
		t.Fatal("光")
	}
}

// パレットを読み戻して元と一致するか(色々な数の種類で)
func TestPaletteRoundTrip(t *testing.T) {
	for _, kinds := range []int{1, 2, 16, 17, 256, 257, 4096} {
		vals := make([]uint16, 4096)
		for i := range vals {
			vals[i] = uint16((i % kinds) * 7)
		}
		w := &proto.W{}
		writePaletted(w, vals, 4, 8, stateBits)
		r := bufio.NewReader(bytes.NewReader(w.Bytes()))
		got := readPaletted(t, r, 4096)
		for i := range vals {
			if got[i] != vals[i] {
				t.Fatalf("種類 %d: %d 番目が違う %d != %d", kinds, i, got[i], vals[i])
			}
		}
	}
}

func readPaletted(t *testing.T, r *bufio.Reader, n int) []uint16 {
	vi := func() int {
		v, s := 0, 0
		for {
			b, _ := r.ReadByte()
			v |= int(b&0x7f) << s
			s += 7
			if b&0x80 == 0 {
				return v
			}
		}
	}
	bits, _ := r.ReadByte()
	out := make([]uint16, n)
	if bits == 0 {
		v := vi()
		for i := range out {
			out[i] = uint16(v)
		}
		return out
	}
	var pal []int
	if bits <= 8 {
		k := vi()
		for i := 0; i < k; i++ {
			pal = append(pal, vi())
		}
	}
	per := 64 / int(bits)
	for l := 0; l < (n+per-1)/per; l++ {
		var b [8]byte
		io.ReadFull(r, b[:])
		var word uint64
		for _, x := range b {
			word = word<<8 | uint64(x)
		}
		for k := 0; k < per && l*per+k < n; k++ {
			v := int(word>>uint(k*int(bits))) & (1<<bits - 1)
			if pal != nil {
				v = pal[v]
			}
			out[l*per+k] = uint16(v)
		}
	}
	return out
}

// CHUNK_OUT にディレクトリを指定すると、バニラのデコーダーで確かめる用にパケットを書き出す。
func TestWriteForVanillaCheck(t *testing.T) {
	dir := os.Getenv("CHUNK_OUT")
	if dir == "" {
		t.Skip()
	}
	c := New(0, 0)
	n := 0
	for y := -64; y < 100; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				N := len(blockstate.States)
				c.Set(x, y, z, uint16(((x*31+y*7+z*13+n)%N+N)%N))
				n++
			}
		}
	}
	os.MkdirAll(dir, 0o755)
	frame := c.Packet(proto.PMapChunk, 41)
	// 枠(長さ)を外して書く
	r := bufio.NewReader(bytes.NewReader(frame))
	body, _ := proto.ReadFrame(r)
	os.WriteFile(dir+"/00001_play_level_chunk_with_light.bin", body, 0o644)
}
