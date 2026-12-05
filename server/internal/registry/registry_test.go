package registry

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// commands パケットの番号が、公式データの番号と一致すること(バージョンの取り違え防止)。
func TestCommandsPacketID(t *testing.T) {
	want := vanilla.Packet("play", "clientbound", "commands")
	if len(Commands) == 0 || int32(Commands[0]) != want {
		t.Fatalf("commands の先頭の番号 = %v, 公式 = %d", Commands[:1], want)
	}
	if len(CommandsPacket) <= len(Commands) {
		t.Fatalf("枠に長さが付いていない")
	}
}
