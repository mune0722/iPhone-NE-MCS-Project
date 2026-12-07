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
	s.level.Column(0, 0)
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
