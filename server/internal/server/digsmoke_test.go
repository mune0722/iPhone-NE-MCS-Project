package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// サーバーの tick がクライアントより遅れていても、壊し終わったら壊れる(hasDelayedDestroy)。
func TestDigDelayed(t *testing.T) {
	s := New(Config{Port: 0, Seed: 12345}, nil, 32)
	sx, sz := s.level.Spawn()
	y := s.level.Height(sx, sz) - 1
	p := &Player{s: s, sv: newSurvival(), eid: 999, name: "T", out: make(chan []byte, 100000), closed: make(chan struct{}), gamemode: 0}
	p.joined, p.onGround = true, true
	s.players[999] = p
	before := blockstate.States[s.level.Get(sx, y, sz)].Block
	s.digAction(p, 0, sx, y, sz)
	s.tick += 2 // クライアントは壊し終えたが、サーバーは 2 tick しか進んでいない
	s.digAction(p, 2, sx, y, sz)
	if blockstate.States[s.level.Get(sx, y, sz)].Air {
		t.Fatal("早すぎる")
	}
	for i := 0; i < 100 && !blockstate.States[s.level.Get(sx, y, sz)].Air; i++ {
		s.tick++
		s.tickSurvival(p)
	}
	if !blockstate.States[s.level.Get(sx, y, sz)].Air {
		t.Fatal(before, "が壊れない")
	}
}
