package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

func advSetup(t *testing.T) (*Server, *Player) {
	s := New(Config{Port: 0, Seed: 1, ViewDistance: 8}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1000, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{}), chunks: map[[2]int]bool{{0, 0}: true}}
	s.players[1000] = p
	s.initAdvancements(p)
	p.joined = true
	return s, p
}

func TestAdvancementTriggerAndCommand(t *testing.T) {
	s, p := advSetup(t)
	s.tickAdvancements(p)
	for len(p.out) > 0 {
		<-p.out
	}
	// 作業台を持つと story/root が達成される
	p.inv[36] = stack{id: item.ID("minecraft:crafting_table"), n: 1}
	s.tickAdvancements(p)
	pr := p.adv.Progress("minecraft:story/root")
	if pr == nil || !pr.IsDone() {
		t.Fatal("story/root が達成されない")
	}
	if len(p.out) == 0 {
		t.Fatal("update_advancements が送られない")
	}
	// /advancement revoke / grant
	command.Run(cmdEnv{s}, nil, "advancement revoke T only minecraft:story/root")
	if p.adv.GetOrStart(p.adv.Tree.Nodes["minecraft:story/root"].Adv).IsDone() {
		t.Fatal("revoke")
	}
	command.Run(cmdEnv{s}, nil, "advancement grant T from minecraft:story/root")
	if !p.adv.GetOrStart(p.adv.Tree.Nodes["minecraft:story/mine_stone"].Adv).IsDone() {
		t.Fatal("grant from")
	}
}
