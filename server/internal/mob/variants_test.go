package mob

import "testing"

type soundRec struct {
	nullSink
	names []string
}

func (s *soundRec) Sound(m *Mob, n string, v, p float32) { s.names = append(s.names, n) }

// 変種・音の変種は NBT で往復し、音は変種と年齢で変わる。
func TestVariantsAndSounds(t *testing.T) {
	w := &testWorld{flatWorld: newFlat()}
	m := New(Pig, w, 1, 1)
	m.SetVariant("cold")
	m.SoundVariant = "mini"
	if m.hurtSound() != "minecraft:entity.pig_mini.hurt" {
		t.Fatal(m.hurtSound())
	}
	m.Age = -100
	if m.deathSound() != "minecraft:entity.baby_pig.death" {
		t.Fatal(m.deathSound())
	}
	n := m.ToNBT()
	m2 := New(Pig, w, 2, 2)
	m2.FromNBT(n)
	if m2.GetVariant() != "cold" || m2.SoundVariant != "mini" {
		t.Fatal(m2.GetVariant(), m2.SoundVariant)
	}
	m2.UpdateData()
	if m2.Data.Get(DataVariant) != int32(0) || m2.Data.Get(DataSoundVariant) != int32(2) {
		t.Fatal(m2.Data.Get(DataVariant), m2.Data.Get(DataSoundVariant))
	}
	// 環境音は 1 分に数回鳴る
	rec := &soundRec{}
	c := New(Cow, w, 3, 3)
	c.S = rec
	for i := 0; i < 1200; i++ {
		c.ambientSoundTick()
	}
	if len(rec.names) < 3 || rec.names[0] != "minecraft:entity.cow.ambient" {
		t.Fatal(rec.names)
	}
	if SelectVariant(true, false) != "cold" || SelectVariant(false, true) != "warm" || SelectVariant(false, false) != "temperate" {
		t.Fatal("変種の選び方")
	}
}

// 歩くと 1 ブロックぶん(0.6 倍の距離で 1)ごとに足音(音量 0.15)が鳴る。
func TestStepSound(t *testing.T) {
	w := &testWorld{flatWorld: newFlat()}
	m := New(Pig, w, 1, 1)
	rec := &soundRec{}
	m.S = rec
	m.SetPos(0.5, 64, 0.5)
	m.OnGround = true
	for i := 0; i < 20; i++ {
		m.MoveSelf(Vec3{0.2, -0.0784, 0})
	}
	n := 0
	for _, s := range rec.names {
		if s == "minecraft:entity.pig.step" {
			n++
		}
	}
	// 移動 4 ブロック × 0.6 = 2.4 → nextStep 1 と 2 を越えて 2 回
	if n != 2 {
		t.Fatal(n, rec.names)
	}
}
