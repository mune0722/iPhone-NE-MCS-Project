package server

import (
	"math"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
)

func rideSetup(t *testing.T) (*Server, *Player, cmdEnv) {
	s := New(Config{Port: 0, Seed: 1, ViewDistance: 8}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1000, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{}), chunks: map[[2]int]bool{{0, 0}: true}}
	p.joined = true
	p.x, p.y, p.z = 0.5, 70, 0.5
	s.players[1000] = p
	s.level.Get(0, 0, 0)
	return s, p, cmdEnv{s}
}

// プレイヤーが豚に乗る: 位置は豚の位置 + 乗る点 − 乗る側の点、しゃがむと降りる。
func TestRidePigPlayer(t *testing.T) {
	s, p, env := rideSetup(t)
	m := s.summonMob("minecraft:pig", 0.5, 70, 0.5)
	pig := cmdMob{s, m}
	if !env.StartRiding(cmdPlayer{p}, pig, true, true) {
		t.Fatal("乗れない")
	}
	if env.Vehicle(cmdPlayer{p}) == nil || env.Vehicle(cmdPlayer{p}).ID() != m.ID {
		t.Fatal("vehicle")
	}
	s.tickMobs()
	wantY := m.Y + 0.8687499761581421 - 0.6
	if math.Abs(p.y-wantY) > 1e-9 {
		t.Fatalf("y %v want %v", p.y, wantY)
	}
	// 2 体目(force)は後ろに付く
	m2 := s.summonMob("minecraft:pig", 0.5, 70, 0.5)
	env.StartRiding(cmdMob{s, m2}, pig, true, true)
	if got := s.ride.pas[m.ID]; len(got) != 2 || got[0] != p.eid {
		t.Fatal("順", got)
	}
	p.sneak = true
	s.tickMobs()
	if env.Vehicle(cmdPlayer{p}) != nil {
		t.Fatal("降りない")
	}
	var _ command.Rider = env
}

// Passengers を含めて保存し、読み直すと乗せ直される。
func TestRidePassengersNBT(t *testing.T) {
	s, _, env := rideSetup(t)
	a := s.summonMob("minecraft:pig", 0.5, 70, 0.5)
	b := s.summonMob("minecraft:cow", 0.5, 70, 0.5)
	env.StartRiding(cmdMob{s, b}, cmdMob{s, a}, true, false)
	nbt := s.mobToNBT(a)
	ps, _ := nbt["Passengers"].([]any)
	if len(ps) != 1 {
		t.Fatal("Passengers", nbt["Passengers"])
	}
	root := s.loadMobRecursive(nbt, a.T)
	if len(s.ride.pas[root.ID]) != 1 {
		t.Fatal("乗っていない")
	}
}
