package mob

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

type seaWorld struct {
	*testWorld
	water uint16
}

func (w *seaWorld) State(x, y, z int) (uint16, bool) {
	if y >= 64 && y <= 66 {
		return w.water, true
	}
	return w.testWorld.State(x, y, z)
}

// 水深 3 の海に出した羊は FloatGoal で水面に浮く(足元が固い目標が ±7 の高さにないと散歩の行き先は決まらない)。
func TestSheepInSea(t *testing.T) {
	wid, _ := blockstate.ID("minecraft:water", map[string]string{"level": "0"})
	w := &seaWorld{testWorld: &testWorld{flatWorld: newFlat()}, water: uint16(wid)}
	m := New(Sheep, w, 1, 5)
	m.S = nullSink{}
	m.SetPos(0.5, 64, 0.5)
	for i := 0; i < 400; i++ {
		w.time++
		m.Tick()
	}
	if m.Y < 66 {
		t.Fatalf("浮かない: y=%.2f", m.Y)
	}
}
