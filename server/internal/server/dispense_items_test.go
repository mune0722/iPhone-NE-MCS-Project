package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

func dispTestSetup(t *testing.T, facing string, st stack) (*Server, *container) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	id, ok := blockstate.ID("minecraft:dispenser", map[string]string{"facing": facing, "triggered": "false"})
	if !ok {
		t.Fatal("dispenser")
	}
	for x := -2; x <= 2; x++ {
		for z := -2; z <= 2; z++ {
			for y := 198; y <= 203; y++ {
				s.level.Set(x, y, z, 0)
			}
		}
	}
	s.level.Set(0, 200, 0, uint16(id))
	c := s.openContainer(0, 200, 0, 9)
	c.items[0] = st
	return s, c
}

func TestDispenseWaterBucket(t *testing.T) {
	s, c := dispTestSetup(t, "east", stack{id: itemID("water_bucket"), n: 1})
	s.dispenseFrom(0, 200, 0)
	c = s.openContainer(0, 200, 0, 9)
	if s.level.Get(1, 200, 0) != uint16(stWater) {
		t.Fatal("水が置かれない", s.level.Get(1, 200, 0))
	}
	if c.items[0].id != itemID("bucket") || c.items[0].n != 1 {
		t.Fatal("空のバケツにならない", c.items[0])
	}
	// 空のバケツで汲む
	c = s.openContainer(0, 200, 0, 9)
	s.dispenseFrom(0, 200, 0)
	c = s.openContainer(0, 200, 0, 9)
	if s.level.Get(1, 200, 0) != 0 || c.items[0].id != itemID("water_bucket") {
		t.Fatal("汲めない", s.level.Get(1, 200, 0), c.items[0])
	}
}

func TestDispenseBucketStackRemainder(t *testing.T) {
	s, c := dispTestSetup(t, "east", stack{id: itemID("lava_bucket"), n: 2}) // 実際は積めないが、余りを入れる分岐の確認
	c.items[1] = stack{id: itemID("bucket"), n: 3}
	d := &dispenseCtx{c: c, slot: 0, x: 0, y: 200, z: 0, dir: 5, step: [3]int{1, 0, 0}}
	cur := c.items[0]
	if h, ok := s.dispenseBehavior(d, &cur); !h || !ok {
		t.Fatal(h, ok)
	}
	if s.level.Get(1, 200, 0) != uint16(stLava) || cur.n != 1 || c.items[1].n != 4 {
		t.Fatal(s.level.Get(1, 200, 0), cur, c.items[1])
	}
}

func TestDispenseFlintAndSteel(t *testing.T) {
	s, c := dispTestSetup(t, "east", stack{id: itemID("flint_and_steel"), n: 1})
	s.level.Set(1, 199, 0, uint16(blockstate.States[stateIDOf("minecraft:stone")].ID))
	s.dispenseFrom(0, 200, 0)
	c = s.openContainer(0, 200, 0, 9)
	if stateName(s.level.Get(1, 200, 0)) != "fire" {
		t.Fatal("火がつかない", stateName(s.level.Get(1, 200, 0)))
	}
	if c.items[0].dmg != 1 {
		t.Fatal("耐久が減らない", c.items[0])
	}
}

func stateIDOf(name string) int32 {
	id, _ := blockstate.ID(name, nil)
	return id
}

func TestDispenseSpawnEgg(t *testing.T) {
	s, c := dispTestSetup(t, "east", stack{id: itemID("cow_spawn_egg"), n: 2})
	s.dispenseFrom(0, 200, 0)
	c = s.openContainer(0, 200, 0, 9)
	if len(s.mh.ents) != 1 || c.items[0].n != 1 {
		t.Fatal(len(s.mh.ents), c.items[0])
	}
}
