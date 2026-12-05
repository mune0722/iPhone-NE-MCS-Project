package level

import (
	"testing"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

func TestGenerateSaveLoad(t *testing.T) {
	dir := t.TempDir()
	l := New(dir, 42)
	t0 := time.Now()
	for cz := -3; cz <= 3; cz++ {
		for cx := -3; cx <= 3; cx++ {
			l.Column(cx, cz)
		}
	}
	t.Logf("49 チャンクの生成+光: %v", time.Since(t0))
	torch, _ := blockstate.ID("minecraft:torch", nil)
	h := l.Height(5, 5)
	l.Set(5, h+1, 5, uint16(torch))
	settle(t, l)
	c := l.Column(0, 0)
	s := c.Sections[(h+1+64)>>4]
	if _, b := s.Light(5, h+1, 5); b != 14 {
		t.Fatalf("松明の光 %d", b)
	}
	if n, err := l.SaveAll(); err != nil || n != 49 {
		t.Fatal(n, err)
	}
	// 読み直し
	l2 := New(dir, 42)
	if l2.Get(5, h+1, 5) != uint16(torch) || l2.Loaded != 1 || l2.Generated != 0 {
		t.Fatalf("読み直し: %d loaded=%d gen=%d", l2.Get(5, h+1, 5), l2.Loaded, l2.Generated)
	}
	if err := l2.Unload(func(cx, cz int) bool { return false }); err != nil || l2.Count() != 0 {
		t.Fatal("Unload")
	}
}
