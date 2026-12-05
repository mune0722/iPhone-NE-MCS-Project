package engine

import (
	"encoding/binary"
	"os"
	"testing"
)

// Python の参照実装の出力(tools/gen_fixtures.py)と完全一致するか。
func TestCPUMatchesReference(t *testing.T) {
	names := []string{"Block", "Sky", "Redstone", "Lamp", "Water", "Crop", "Path"}
	for _, f := range []string{"testdata/natural.bin", "testdata/chaos.bin"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := Shape{int(binary.LittleEndian.Uint16(b[0:])), int(binary.LittleEndian.Uint16(b[2:])), int(binary.LittleEndian.Uint16(b[4:]))}
		n := s.N()
		in := b[6 : 6+n*NumIn]
		want := b[6+n*NumIn:]
		got, err := NewCPU(s).Tick(in)
		if err != nil {
			t.Fatal(err)
		}
		for k := 0; k < NumOut; k++ {
			bad := 0
			for i := 0; i < n; i++ {
				if got[k*n+i] != want[k*n+i] {
					bad++
				}
			}
			if bad > 0 {
				t.Errorf("%s %s: %dセル不一致", f, names[k], bad)
			}
		}
	}
}

func BenchmarkCPU(b *testing.B) {
	raw, _ := os.ReadFile("testdata/natural.bin")
	s := Shape{64, 48, 48}
	in := raw[6 : 6+s.N()*NumIn]
	e := NewCPU(s)
	for i := 0; i < b.N; i++ {
		e.Tick(in)
	}
}
