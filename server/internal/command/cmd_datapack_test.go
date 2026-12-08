package command

import "testing"

func TestDatapackCommands(t *testing.T) {
	env := newTestEnv()
	for _, c := range []struct{ cmd, want string }{
		{"datapack list enabled", "There are 1 data pack(s) enabled: [vanilla (built-in)]"},
		{"datapack list available", "There are no more data packs available"},
		{"datapack enable vanilla", "Pack 'vanilla' is already enabled!"},
		{"datapack enable trade_rebalance", "Pack 'trade_rebalance' cannot be enabled, since required flags are not enabled in this world: minecraft:trade_rebalance!"},
		{"datapack disable trade_rebalance", "Pack 'trade_rebalance' is not enabled!"},
		{"datapack enable nope", "Unknown data pack 'nope'"},
	} {
		env.out = nil
		src := NewSource(env, nil, "Rcon")
		RunAt(env, src, c.cmd)
		if got := rconOutput(env.out); got != c.want {
			t.Errorf("%s: %q want %q", c.cmd, got, c.want)
		}
	}
}
