package server

import (
	"math"
	"os"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var (
	pInitBorder   = vanilla.Packet("play", "clientbound", "initialize_border")
	pBorderCenter = vanilla.Packet("play", "clientbound", "set_border_center")
	pBorderSize   = vanilla.Packet("play", "clientbound", "set_border_size")
	pBorderLerp   = vanilla.Packet("play", "clientbound", "set_border_lerp_size")
	pBorderDelay  = vanilla.Packet("play", "clientbound", "set_border_warning_delay")
	pBorderDist   = vanilla.Packet("play", "clientbound", "set_border_warning_distance")
)

const (
	borderMaxSize = 5.9999968e7
	borderAbsMax  = 29999984
)

// border は WorldBorder(静的な大きさか、ゲーム時刻に沿って直線で変わる大きさ)。
type border struct {
	cx, cz     float64
	size       float64 // 静的な大きさ(動いている間は lerpFrom)
	lerpTo     float64
	lerpStart  int64 // lerpSizeBetween に渡されたゲーム時刻
	lerpDur    int64 // 0 なら静的
	damage     float64
	buffer     float64 // safe_zone
	warnBlocks int32
	warnTime   int32 // tick
}

func newBorder() *border {
	return &border{size: borderMaxSize, lerpTo: borderMaxSize, damage: 0.2, buffer: 5, warnBlocks: 5, warnTime: 300}
}

func (b *border) moving(now int64) bool { return b.lerpDur > 0 && now < b.lerpStart+b.lerpDur }

// getSize は MovingBorderExtent.calculateSize(Mth.lerp(進み, 元, 先))。
func (b *border) getSize(now int64) float64 {
	if !b.moving(now) {
		if b.lerpDur > 0 {
			return b.lerpTo
		}
		return b.size
	}
	t := float64(now-b.lerpStart) / float64(b.lerpDur)
	return b.size + (b.lerpTo-b.size)*t
}

func (b *border) lerpTime(now int64) int64 {
	if !b.moving(now) {
		return 0
	}
	return b.lerpStart + b.lerpDur - now
}

func (b *border) lerpTarget(now int64) float64 {
	if b.lerpDur > 0 {
		return b.lerpTo
	}
	return b.size
}

// settle は動きが終わった境界を静的にする(StaticBorderExtent への update)。
func (b *border) settle(now int64) {
	if b.lerpDur > 0 && now >= b.lerpStart+b.lerpDur {
		b.size, b.lerpDur = b.lerpTo, 0
	}
}

func (b *border) minX(now int64) float64 { return b.cx - b.getSize(now)/2 }
func (b *border) maxX(now int64) float64 { return b.cx + b.getSize(now)/2 }
func (b *border) minZ(now int64) float64 { return b.cz - b.getSize(now)/2 }
func (b *border) maxZ(now int64) float64 { return b.cz + b.getSize(now)/2 }

// 実際の範囲は ±最大座標で打ち切られる(WorldBorder.getMinX など)。
func clampAbs(v float64) float64 { return math.Max(-borderAbsMax, math.Min(borderAbsMax, v)) }

func (b *border) initPacket(now int64) []byte {
	pk := proto.NewPacket(pInitBorder)
	pk.F64(b.cx)
	pk.F64(b.cz)
	pk.F64(b.getSize(now))
	pk.F64(b.lerpTarget(now))
	pk.VarLong(b.lerpTime(now))
	pk.VarInt(borderAbsMax)
	pk.VarInt(b.warnBlocks)
	pk.VarInt(b.warnTime)
	return pk.Frame()
}

// borderTick は 1 tick の境界処理(動きの終了と、外にいるプレイヤーへのダメージ)。
func (s *Server) borderTick() {
	b := s.border
	now := s.world.gameTime
	b.settle(now)
	for _, p := range s.players {
		if !p.joined || p.sv.dead {
			continue
		}
		// AABB が境界内か(幅 0.6)
		const hw = 0.3
		if p.x-hw >= b.minX(now) && p.x+hw <= b.maxX(now) && p.z-hw >= b.minZ(now) && p.z+hw <= b.maxZ(now) {
			continue
		}
		d := math.Min(math.Min(p.x-b.minX(now), b.maxX(now)-p.x), math.Min(p.z-b.minZ(now), b.maxZ(now)-p.z))
		d -= b.buffer
		if d < 0 && b.damage > 0 {
			s.hurt(p, "minecraft:outside_border", float32(math.Max(1, math.Floor(-d*b.damage))))
		}
	}
}

// --- command.Border ---

type cmdBorder struct{ s *Server }

func (c cmdBorder) now() int64             { return c.s.world.gameTime }
func (c cmdBorder) Size() float64          { return c.s.border.getSize(c.now()) }
func (c cmdBorder) LerpTime() int64        { return c.s.border.lerpTime(c.now()) }
func (c cmdBorder) Center() (x, z float64) { return c.s.border.cx, c.s.border.cz }
func (c cmdBorder) Damage() float64        { return c.s.border.damage }
func (c cmdBorder) Buffer() float64        { return c.s.border.buffer }
func (c cmdBorder) WarningTime() int       { return int(c.s.border.warnTime) }
func (c cmdBorder) WarningBlocks() int     { return int(c.s.border.warnBlocks) }

func (c cmdBorder) SetCenter(x, z float64) {
	b := c.s.border
	b.cx, b.cz = x, z
	pk := proto.NewPacket(pBorderCenter)
	pk.F64(x)
	pk.F64(z)
	c.s.broadcastJoined(pk.Frame())
}

func (c cmdBorder) SetSize(size float64) {
	b := c.s.border
	b.size, b.lerpTo, b.lerpDur = size, size, 0
	pk := proto.NewPacket(pBorderSize)
	pk.F64(size)
	c.s.broadcastJoined(pk.Frame())
}

func (c cmdBorder) LerpSize(from, to float64, ticks int64) {
	b := c.s.border
	b.size, b.lerpTo, b.lerpStart, b.lerpDur = from, to, c.now(), ticks
	pk := proto.NewPacket(pBorderLerp)
	pk.F64(from)
	pk.F64(to)
	pk.VarLong(ticks)
	c.s.broadcastJoined(pk.Frame())
}

func (c cmdBorder) SetDamage(v float64) { c.s.border.damage = v }
func (c cmdBorder) SetBuffer(v float64) { c.s.border.buffer = v }

func (c cmdBorder) SetWarningTime(t int) {
	c.s.border.warnTime = int32(t)
	pk := proto.NewPacket(pBorderDelay)
	pk.VarInt(int32(t))
	c.s.broadcastJoined(pk.Frame())
}

func (c cmdBorder) SetWarningBlocks(n int) {
	c.s.border.warnBlocks = int32(n)
	pk := proto.NewPacket(pBorderDist)
	pk.VarInt(int32(n))
	c.s.broadcastJoined(pk.Frame())
}

// --- 保存 ---

func (s *Server) loadBorder() {
	if s.cfg.WorldDir == "" {
		return
	}
	d := readDat(dataPath(s.cfg.WorldDir, "ne_world_border"))
	if d == nil {
		return
	}
	b := s.border
	f := func(k string, dst *float64) {
		if v, ok := d[k].(float64); ok {
			*dst = v
		}
	}
	f("center_x", &b.cx)
	f("center_z", &b.cz)
	f("size", &b.size)
	f("damage_per_block", &b.damage)
	f("safe_zone", &b.buffer)
	b.lerpTo = b.size
	if v, ok := d["lerp_target"].(float64); ok {
		b.lerpTo = v
	}
	if v, ok := d["lerp_time"].(int64); ok && v > 0 { // 残りの tick で再開する
		b.lerpStart, b.lerpDur = s.world.gameTime, v
	}
	if v, ok := d["warning_blocks"].(int32); ok {
		b.warnBlocks = v
	}
	if v, ok := d["warning_time"].(int32); ok {
		b.warnTime = v
	}
}

func (s *Server) saveBorder() {
	if s.cfg.WorldDir == "" {
		return
	}
	b, now := s.border, s.world.gameTime
	if err := writeDat(dataPath(s.cfg.WorldDir, "ne_world_border"), map[string]any{
		"center_x": b.cx, "center_z": b.cz, "size": b.getSize(now), "lerp_target": b.lerpTarget(now),
		"lerp_time": b.lerpTime(now), "damage_per_block": b.damage, "safe_zone": b.buffer,
		"warning_blocks": b.warnBlocks, "warning_time": b.warnTime}); err != nil {
		s.Logs.Err("ワールドボーダーの保存に失敗: %v", err)
	}
}

// --- 強制読み込みチャンク(/forceload) ---

func packChunk(cx, cz int) int64 { return int64(uint32(int32(cx))) | int64(int32(cz))<<32 }

func (c cmdWorld) ForceChunk(dim string, cx, cz int, forced bool) bool {
	m := c.s.forced[dim]
	k := packChunk(cx, cz)
	if m[k] == forced {
		return false
	}
	if forced {
		if m == nil {
			m = map[int64]bool{}
			c.s.forced[dim] = m
		}
		m[k] = true
		if dim == "minecraft:overworld" {
			c.s.level.Request(cx, cz)
		}
	} else {
		delete(m, k)
	}
	return true
}

func (c cmdWorld) ForcedChunks(dim string) []int64 {
	var out []int64
	for k := range c.s.forced[dim] {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// 保存先はバニラと同じ data/minecraft/chunk_tickets.dat(TicketStorage.CODEC: tickets = [{chunk_pos:[I;x,z], type, level, ticks_left}])。
// FORCED は TicketType(timeout 0, flags 15)で level は ChunkLevel.byStatus(ENTITY_TICKING) = 31(ChunkMap.FORCED_TICKET_LEVEL)。
// ticks_left は既定値 0 なので書かない(optionalFieldOf の既定値省略)。
const forcedTicketLevel = 31

func (s *Server) loadForced() {
	if s.cfg.WorldDir == "" {
		return
	}
	d := readDat(dataPath(s.cfg.WorldDir, "chunk_tickets"))
	list, _ := d["tickets"].([]any)
	for _, v := range list {
		t, _ := v.(map[string]any)
		pos, _ := t["chunk_pos"].([]int32)
		if typ, _ := t["type"].(string); typ == "minecraft:forced" && len(pos) == 2 {
			m := s.forced["minecraft:overworld"]
			if m == nil {
				m = map[int64]bool{}
				s.forced["minecraft:overworld"] = m
			}
			m[packChunk(int(pos[0]), int(pos[1]))] = true
			continue
		}
		s.otherTickets = append(s.otherTickets, v) // 他の種類のチケットはそのまま保存し直す
	}
	// 旧形式(独自の ne_forced_chunks.dat)からの移行
	old := dataPath(s.cfg.WorldDir, "ne_forced_chunks")
	if od := readDat(old); od != nil {
		for dim, v := range od {
			if l, ok := v.([]int64); ok {
				m := s.forced[dim]
				if m == nil {
					m = map[int64]bool{}
					s.forced[dim] = m
				}
				for _, k := range l {
					m[k] = true
				}
			}
		}
		s.saveForced()
		os.Remove(old)
	}
}

func (s *Server) saveForced() {
	if s.cfg.WorldDir == "" {
		return
	}
	keys := make([]int64, 0, len(s.forced["minecraft:overworld"]))
	for k := range s.forced["minecraft:overworld"] {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	list := make([]any, 0, len(keys)+len(s.otherTickets))
	for _, k := range keys {
		list = append(list, map[string]any{
			"chunk_pos": []int32{int32(k), int32(k >> 32)},
			"type":      "minecraft:forced",
			"level":     int32(forcedTicketLevel),
		})
	}
	list = append(list, s.otherTickets...)
	if len(list) == 0 && !fileExists(dataPath(s.cfg.WorldDir, "chunk_tickets")) {
		return
	}
	if err := writeDat(dataPath(s.cfg.WorldDir, "chunk_tickets"), map[string]any{"tickets": list}); err != nil {
		s.Logs.Err("強制読み込みチャンクの保存に失敗: %v", err)
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// ensureForcedLoaded は強制読み込みチャンクを常にメモリに置く(FORCED チケット = ENTITY_TICKING)。
func (s *Server) ensureForcedLoaded() {
	for k := range s.forced["minecraft:overworld"] {
		cx, cz := int(int32(k)), int(int32(k>>32))
		if s.level.Peek(cx, cz) == nil {
			s.level.Request(cx, cz)
		}
	}
}
