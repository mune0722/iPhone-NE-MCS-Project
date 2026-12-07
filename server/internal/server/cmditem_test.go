package server

import (
	"strings"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
)

func runCmds(t *testing.T, s *Server, cmds ...string) []string {
	var out []string
	s.Logs.Echo = func(e LogEntry) {
		if !strings.HasPrefix(e.Msg, "> ") {
			out = append(out, e.Msg)
		}
	}
	var res []string
	for _, c := range cmds {
		out = nil
		command.Run(cmdEnv{s}, nil, c)
		res = append(res, strings.Join(out, " | "))
	}
	return res
}

func TestItemCommandBlock(t *testing.T) {
	s := New(Config{Port: 0, Seed: 12345, WorldDir: t.TempDir()}, nil, 32)
	for x := -3; x <= 3; x++ {
		for z := -3; z <= 3; z++ {
			s.level.Column(x, z)
		}
	}
	cmds := []string{
		"forceload add 0 0",
		"setblock 0 100 0 chest",
		"item replace block 0 100 0 container.0 with diamond 5",
		"item replace block 0 100 0 container.1 with stone",
		"item replace block 0 100 0 container.0 with diamond 5",
		"item replace block 0 100 0 container.* with apple 3",
		"item fill block 0 100 0 container.* with apple 3",
		"item replace block 0 100 1 container.0 with apple",
		"item replace block 0 100 0 container.50 with apple",
		"item modify block 0 100 0 container.* {function:\"set_count\",count:7}",
		"data get block 0 100 0 Items[0]",
		"item replace block 0 100 0 container.2 from block 0 100 0 container.0",
		"item override block 0 100 0 container.3 with stone[custom_name='\"hi\"']",
		"data get block 0 100 0 Items[3]",
		"item replace block 0 100 0 foo with stone",
	}
	for i, r := range runCmds(t, s, cmds...) {
		t.Logf("%s\n   => %s", cmds[i], r)
	}
}

func TestLootCommand(t *testing.T) {
	s := New(Config{Port: 0, Seed: 12345, WorldDir: t.TempDir()}, nil, 32)
	for x := -3; x <= 3; x++ {
		for z := -3; z <= 3; z++ {
			s.level.Column(x, z)
		}
	}
	cmds := []string{
		"setblock 96 100 -32 chest",
		"setblock 96 101 -32 stone",
		"setblock 96 102 -32 diamond_ore",
		"loot insert 96 100 -32 mine 96 101 -32",
		"loot insert 96 100 -32 mine 96 102 -32 mainhand",
		"loot insert 96 100 -32 mine 96 102 -32",
		"loot insert 96 100 -32 loot minecraft:chests/simple_dungeon",
		"loot insert 96 100 -32 loot minecraft:chests/nope",
		"loot replace block 96 100 -32 container.5 3 mine 96 101 -32",
		"loot replace block 96 100 -32 container.50 mine 96 101 -32",
		"loot spawn 96 100 -32 mine 96 101 -32",
		"loot give @a mine 96 101 -32",
		"loot insert 96 105 -32 mine 96 101 -32",
		"summon pig 96 100 -32",
		"loot spawn 96 100 -32 kill @e[type=pig,limit=1]",
		"loot spawn 96 100 -32 fish minecraft:gameplay/fishing 96 100 -32",
		"data get block 96 100 -32 Items",
	}
	for i, r := range runCmds(t, s, cmds...) {
		t.Logf("%s\n   => %s", cmds[i], r)
	}
}
