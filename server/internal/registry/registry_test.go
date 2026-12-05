package registry

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// commands パケットの番号が、公式データの番号と一致すること(バージョンの取り違え防止)。
func TestCommandsPacketID(t *testing.T) {
	want := vanilla.Packet("play", "clientbound", "commands")
	for lv := 0; lv <= 4; lv++ {
		b := CommandsBody(lv)
		if len(b) == 0 || int32(b[0]) != want {
			t.Fatalf("レベル %d の commands の先頭の番号 = %v, 公式 = %d", lv, b[:1], want)
		}
		if f := CommandsPacket(lv); len(f) <= len(b) {
			t.Fatalf("レベル %d の枠に長さが付いていない", lv)
		}
	}
}
