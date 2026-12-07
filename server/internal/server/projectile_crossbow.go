package server

import (
	"math"
	mrand "math/rand/v2"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
)

// 弩(CrossbowItem)。装填は使っている間の onUseTick(充填が 100% になったとき)に tryLoadProjectiles。撃つのは装填済みで右クリックしたとき。
// 装填した弾は stack.chg("minecraft:arrow" のコンマ区切り。回収できない弾は末尾に ~)。
// 未対応: 花火ロケット(FireworkRocketEntity がない)。

const intangibleMark = "~"

// crossbowChargeDuration は CrossbowItem.getChargeDuration(1.25 秒 + クイックチャージ(−0.25/レベル)、floor(× 20))。
func crossbowChargeDuration(weapon stack) int {
	t := float32(1.25)
	if lv := enchLevel(weapon.ench, "minecraft:quick_charge"); lv > 0 {
		t += float32(linear(-0.25, -0.25, lv))
	}
	return int(math.Floor(float64(t * 20)))
}

// chargingSounds は CrossbowItem.getChargingSounds(クイックチャージは開始音が段階ごと、途中の音なし)。
func chargingSounds(weapon stack) (start, mid, end string) {
	if lv := enchLevel(weapon.ench, "minecraft:quick_charge"); lv > 0 {
		return "minecraft:item.crossbow.quick_charge_" + string(rune('0'+min(lv, 3))), "", "minecraft:item.crossbow.loading_end"
	}
	return "minecraft:item.crossbow.loading_start", "minecraft:item.crossbow.loading_middle", "minecraft:item.crossbow.loading_end"
}

func (s *Server) crossbowSound(p *Player, name string, vol, pitch float32) {
	if name != "" {
		s.playSound(name, soundPlayers, p.x, p.y, p.z, vol, pitch)
	}
}

// useCrossbow は CrossbowItem.use:装填済みなら撃ち、そうでなければ弾があるとき使い始める。
func (s *Server) useCrossbow(p *Player, slot int, st stack) {
	if st.chg != "" {
		s.crossbowPerformShooting(p, slot, 3.15, 1.0)
		return
	}
	if _, ammo := s.getProjectile(p, st); !ammo.empty() {
		p.sv.useSlot, p.sv.useLeft = slot, maxUseDuration
		p.sv.startSound, p.sv.midSound = false, false
	}
}

// crossbowTick は CrossbowItem.onUseTick(充填の割合に応じた音と、100% で装填)。
func (s *Server) crossbowTick(p *Player, slot int) {
	st := p.inv[slot]
	f := float32(maxUseDuration-p.sv.useLeft) / float32(crossbowChargeDuration(st))
	start, mid, end := chargingSounds(st)
	if f < 0.2 {
		p.sv.startSound, p.sv.midSound = false, false
	}
	if f >= 0.2 && !p.sv.startSound {
		p.sv.startSound = true
		s.crossbowSound(p, start, 0.5, 1.0)
	}
	if f >= 0.5 && !p.sv.midSound {
		p.sv.midSound = true
		s.crossbowSound(p, mid, 0.5, 1.0)
	}
	if f >= 1.0 && st.chg == "" && s.crossbowTryLoad(p, slot) {
		s.crossbowSound(p, end, 1.0, 1.0/(mrand.Float32()*0.5+1.0)+0.2)
	}
}

// crossbowTryLoad は tryLoadProjectiles(draw した弾を CHARGED_PROJECTILES に入れる)。
func (s *Server) crossbowTryLoad(p *Player, slot int) bool {
	weapon := p.inv[slot]
	aslot, ammo := s.getProjectile(p, weapon)
	list := s.drawAmmo(p, weapon, aslot, ammo)
	if len(list) == 0 {
		return false
	}
	var names []string
	for _, pi := range list {
		n := itemNames[pi.st.id]
		if pi.intangible {
			n += intangibleMark
		}
		names = append(names, n)
	}
	p.inv[slot].chg = strings.Join(names, ",")
	p.sendInventory()
	return true
}

// crossbowRelease は CrossbowItem.releaseUsing(離しても何も起きない。装填は使っている間に済んでいる)。
func (s *Server) crossbowRelease(p *Player, slot, left int) {}

// crossbowPerformShooting は performShooting(装填を空にして撃つ。会心はプレイヤーなら常に)。
func (s *Server) crossbowPerformShooting(p *Player, slot int, power, uncertainty float32) {
	weapon := p.inv[slot]
	if weapon.chg == "" {
		return
	}
	var projs []projectileItem
	for _, n := range chargedList(weapon.chg) {
		intang := strings.HasSuffix(n, intangibleMark)
		projs = append(projs, projectileItem{stack{id: item.ID(strings.TrimSuffix(n, intangibleMark)), n: 1}, intang})
	}
	p.inv[slot].chg = ""
	s.shootCrossbow(p, slot, projs, power, uncertainty)
	p.sendInventory()
}

// shootCrossbow は ProjectileWeaponItem.shoot(弩版の shootProjectile: 視線の向きを up 軸まわりに angle 度回し、Projectile.shoot)。
func (s *Server) shootCrossbow(p *Player, slot int, projs []projectileItem, power, uncertainty float32) {
	weapon := p.inv[slot]
	spread := float32(0)
	if lv := enchLevel(weapon.ench, "minecraft:multishot"); lv > 0 {
		spread = float32(linear(10, 10, lv))
	}
	var step float32
	if len(projs) != 1 {
		step = 2 * spread / float32(len(projs)-1)
	}
	first := float32((len(projs)-1)%2) * step / 2
	sign := float32(1)
	for i, pi := range projs {
		if pi.st.empty() {
			continue
		}
		angle := first + sign*float32((i+1)/2)*step
		sign = -sign
		a := s.newArrowFor(p, pi, weapon, true) // ProjectileWeaponItem.createProjectile(crit = shooter is Player)
		a.Sound = "minecraft:item.crossbow.hit"
		dir := rotateAboutUp(p, angle)
		s.projShoot(a, float64(dir[0]), float64(dir[1]), float64(dir[2]), power, uncertainty)
		s.spawnArrow(a)
		s.applyOnProjectileSpawned(a, weapon)
		s.crossbowSound(p, "minecraft:item.crossbow.shoot", 1.0, crossbowShotPitch(i))
		s.hurtAndBreak(p, slot, 1)
		if p.inv[slot].empty() {
			break
		}
	}
}

// crossbowShotPitch は CrossbowItem.getShotPitch(最初の 1 発は 1.0、あとは奇数番目が高め)。
func crossbowShotPitch(i int) float32 {
	if i == 0 {
		return 1.0
	}
	base := float32(0.43)
	if i&1 == 1 {
		base = 0.63
	}
	return base + 1.0/(mrand.Float32()*0.5+1.8)
}

// viewVector は Entity.calculateViewVector(xRot, yRot)(Mth の sin/cos の表を使う)。
func viewVector(xRot, yRot float32) [3]float32 {
	f := xRot * rad
	g := -yRot * rad
	h, i := mob.Cos(float64(g)), mob.Sin(float64(g))
	j, k := mob.Cos(float64(f)), mob.Sin(float64(f))
	return [3]float32{float32(float64(i * j)), float32(float64(-k)), float32(float64(h * j))}
}

// rotateAboutUp は視線の向きを、頭の上向き(getUpVector)を軸に angle 度回したもの(JOML Quaternionf.setAngleAxis → Vector3f.rotate)。
func rotateAboutUp(p *Player, angle float32) [3]float32 {
	view := viewVector(p.pitch, p.yaw)
	up := viewVector(p.pitch-90, p.yaw)
	// Quaternionf.setAngleAxis(angle, x, y, z)
	ang := float64(angle * rad)
	sn := math.Sin(ang * 0.5)
	inv := 1.0 / math.Sqrt(float64(up[0])*float64(up[0])+float64(up[1])*float64(up[1])+float64(up[2])*float64(up[2]))
	qx, qy, qz := float32(float64(up[0])*inv*sn), float32(float64(up[1])*inv*sn), float32(float64(up[2])*inv*sn)
	qw := float32(math.Cos(ang * 0.5))
	// Quaternionf.transform(Vector3f)
	fma := func(a, b, c float32) float32 { return float32(float64(a)*float64(b) + float64(c)) }
	w2, x2, y2, z2 := qw*qw, qx*qx, qy*qy, qz*qz
	zw, xy, xz, yw, yz, xw := qz*qw, qx*qy, qx*qz, qy*qw, qy*qz, qx*qw
	k := 1.0 / (w2 + x2 + y2 + z2)
	x, y, z := view[0], view[1], view[2]
	return [3]float32{
		fma((x2-y2-z2+w2)*k, x, fma(2*(xy-zw)*k, y, 2*(xz+yw)*k*z)),
		fma(2*(xy+zw)*k, x, fma((y2-x2-z2+w2)*k, y, 2*(yz-xw)*k*z)),
		fma(2*(xz-yw)*k, x, fma(2*(yz+xw)*k, y, (z2-x2-y2+w2)*k*z)),
	}
}

var _ = entity.KindArrow
