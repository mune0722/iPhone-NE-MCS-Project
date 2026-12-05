package lightnet

import (
	"math/rand"
	"os"
	"testing"
)

// LIGHT_FIXTURE にパスを指定すると、ランダムな入力と CPU 版の出力を書き出す
// (Python の NE 用モデルと同じ計算か、tests/test_light_batch.py で確かめる)。
func TestWriteFixture(t *testing.T) {
	path := os.Getenv("LIGHT_FIXTURE")
	if path == "" {
		t.Skip()
	}
	const b = 4
	r := rand.New(rand.NewSource(3))
	in := make([]byte, b*Cells*NumIn)
	for i := 0; i < b; i++ {
		for c := 0; c < Cells; c++ {
			x, y, z := c%Size, c/(Size*Size), (c/Size)%Size
			edge := x == 0 || x == Size-1 || y == 0 || y == Size-1 || z == 0 || z == Size-1
			p := func(k int) *byte { return &in[(k*b+i)*Cells+c] }
			solid := r.Intn(4) == 0
			*p(InAtten) = 1
			*p(InSkyDown) = 1
			if solid {
				*p(InAtten) = byte(1 + r.Intn(15))
				*p(InSkyDown) = 0
			}
			for k := InOccX; k <= InOccZ; k++ {
				if r.Intn(5) == 0 { // 形で塞がれた辺(きれいに 3 軸ばらばらに)
					*p(k) = 1
				}
			}
			if r.Intn(60) == 0 {
				*p(InEmit) = byte(r.Intn(16))
			}
			if edge {
				*p(InBlk) = byte(r.Intn(16))
				*p(InSky) = byte(r.Intn(16))
				if y == Size-1 && r.Intn(2) == 0 {
					*p(InSky) = 15
				}
			}
		}
	}
	out, err := CPU{}.Tick(in)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, append(in, out...), 0o644)
}
