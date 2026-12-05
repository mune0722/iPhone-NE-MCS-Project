package server

import (
	"bufio"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

type Player struct {
	s    *Server
	conn net.Conn
	r    *bufio.Reader
	name string
	uuid [16]byte
	addr string
	eid  int32

	// tick ループの中だけで触る
	x, y, z    float64
	yaw, pitch float32
	onGround   bool
	moved      bool
	joined     bool
	held       int
	gamemode   int // 0 サバイバル / 1 クリエイティブ / 2 アドベンチャー / 3 スペクテイター
	hotbar     [9]int32
	tpID       int32

	// 送ったチャンクと、これから送るチャンク
	chunks       map[[2]int]bool
	centerX      int
	centerZ      int
	queue        [][2]int
	needRecenter bool

	out       chan []byte
	closeOnce sync.Once
	closed    chan struct{}
	kaID      atomic.Int64
	kaSent    atomic.Int64
	ping      atomic.Int64
}

func newPlayer(s *Server, c net.Conn, r *bufio.Reader, name string, uuid [16]byte) *Player {
	return &Player{
		s: s, conn: c, r: r, name: name, uuid: uuid, gamemode: 1,
		out: make(chan []byte, 8192), closed: make(chan struct{}),
		hotbar: [9]int32{itemID("stone"), itemID("oak_planks"), itemID("glass"), itemID("torch"),
			itemID("redstone"), itemID("redstone_block"), itemID("redstone_lamp"), itemID("oak_stairs"), itemID("water_bucket")},
		chunks: map[[2]int]bool{},
	}
}

func (p *Player) writeNow(b []byte) { p.conn.Write(b) }

// expect は指定IDのパケットが来るまで読む(それ以外は読み捨て)。
func (p *Player) expect(id int32, f func(*proto.R)) error {
	for i := 0; i < 64; i++ {
		frame, err := proto.ReadFrame(p.r)
		if err != nil {
			return err
		}
		r := proto.NewR(frame)
		got := r.VarInt()
		if got == proto.SCfgKeepAlive && id != proto.SCfgKeepAlive && id != proto.SLoginAck {
			continue
		}
		if got == id {
			if f != nil {
				f(r)
			}
			return r.Err
		}
	}
	return fmt.Errorf("パケット 0x%02X が来ない", id)
}

func (p *Player) startWriter() {
	go func() {
		w := bufio.NewWriterSize(p.conn, 256<<10)
		for {
			select {
			case b := <-p.out:
				w.Write(b)
				// 溜まっている分をまとめて書く
				for more := true; more; {
					select {
					case b2 := <-p.out:
						w.Write(b2)
					default:
						more = false
					}
				}
				if err := w.Flush(); err != nil {
					p.close()
					return
				}
			case <-p.closed:
				return
			}
		}
	}()
}

func (p *Player) send(b []byte) {
	select {
	case p.out <- b:
	case <-p.closed:
	default:
		p.s.Logs.Warn("%s への送信が詰まったので切断します", p.name)
		p.close()
	}
}

func (p *Player) close() {
	p.closeOnce.Do(func() {
		close(p.closed)
		p.conn.Close()
	})
}

func (p *Player) systemMsg(msg, color string) {
	pk := proto.NewPacket(proto.PSystemChat)
	pk.TextNBTColor(msg, color)
	pk.Bool(false)
	p.send(pk.Frame())
}

func (p *Player) teleport() {
	p.tpID++
	pk := proto.NewPacket(proto.PPosition)
	pk.VarInt(p.tpID)
	pk.F64(p.x)
	pk.F64(p.y)
	pk.F64(p.z)
	pk.F64(0)
	pk.F64(0)
	pk.F64(0)
	pk.F32(p.yaw)
	pk.F32(p.pitch)
	pk.U32(0)
	p.send(pk.Frame())
}

func (p *Player) keepAlive() {
	id := time.Now().UnixNano()
	p.kaID.Store(id)
	p.kaSent.Store(id)
	pk := proto.NewPacket(proto.PKeepAlive)
	pk.I64(id)
	p.send(pk.Frame())
}

func writeSlot(pk *proto.W, item int32, count int32) {
	if item == 0 || count == 0 {
		pk.VarInt(0)
		return
	}
	pk.VarInt(count)
	pk.VarInt(item)
	pk.VarInt(0)
	pk.VarInt(0)
}

func (p *Player) sendInventory() {
	pk := proto.NewPacket(proto.PWindowItems)
	pk.VarInt(0)
	pk.VarInt(0)
	pk.VarInt(46)
	extra := map[int]int32{9: itemID("glowstone"), 10: itemID("oak_leaves"), 11: itemID("grass_block"), 12: itemID("diamond_hoe"),
		13: itemID("oak_log"), 14: itemID("cobblestone"), 15: itemID("sand"), 16: itemID("lava_bucket"), 17: itemID("white_wool")}
	for slot := 0; slot < 46; slot++ {
		switch {
		case slot >= 36 && slot <= 44:
			writeSlot(pk, p.hotbar[slot-36], 1)
		case extra[slot] != 0:
			writeSlot(pk, extra[slot], 1)
		default:
			writeSlot(pk, 0, 0)
		}
	}
	writeSlot(pk, 0, 0)
	p.send(pk.Frame())
}

// readLoop はプレイ中のパケットを読み、処理を tick ループに渡す。
func (p *Player) readLoop() {
	s := p.s
	defer func() {
		p.close()
		s.enqueue(func() { s.leave(p) })
	}()
	for {
		p.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		frame, err := proto.ReadFrame(p.r)
		if err != nil {
			return
		}
		r := proto.NewR(frame)
		id := r.VarInt()
		switch id {
		case proto.SPPosition:
			x, y, z := r.F64(), r.F64(), r.F64()
			g := r.U8()&1 != 0
			s.enqueue(func() { p.x, p.y, p.z, p.onGround, p.moved = x, y, z, g, true })
		case proto.SPPositionLook:
			x, y, z := r.F64(), r.F64(), r.F64()
			yaw, pitch := r.F32(), r.F32()
			g := r.U8()&1 != 0
			s.enqueue(func() {
				p.x, p.y, p.z, p.yaw, p.pitch, p.onGround, p.moved = x, y, z, yaw, pitch, g, true
			})
		case proto.SPLook:
			yaw, pitch := r.F32(), r.F32()
			s.enqueue(func() { p.yaw, p.pitch, p.moved = yaw, pitch, true })
		case proto.SPKeepAlive:
			if v := r.I64(); v == p.kaID.Load() {
				p.ping.Store(time.Since(time.Unix(0, p.kaSent.Load())).Milliseconds())
			}
		case proto.SPDig:
			status := r.VarInt()
			x, y, z := r.Position()
			r.I8()
			seq := r.VarInt()
			s.enqueue(func() {
				if status == 0 || status == 2 {
					s.dig(p, x, y, z)
				}
				ack := proto.NewPacket(proto.PAckDigging)
				ack.VarInt(seq)
				p.send(ack.Frame())
			})
		case proto.SPPlace:
			r.VarInt()
			x, y, z := r.Position()
			face := int(r.VarInt())
			r.F32()
			r.F32()
			r.F32()
			r.Bool()
			r.Bool()
			seq := r.VarInt()
			s.enqueue(func() {
				s.place(p, x, y, z, face)
				ack := proto.NewPacket(proto.PAckDigging)
				ack.VarInt(seq)
				p.send(ack.Frame())
			})
		case proto.SPHeldItem:
			slot := int(r.I16())
			if slot >= 0 && slot < 9 {
				s.enqueue(func() { p.held = slot })
			}
		case proto.SPCreativeSlot:
			slot := int(r.I16())
			count := r.VarInt()
			var item int32
			if count > 0 {
				item = r.VarInt()
			}
			if slot >= 36 && slot <= 44 {
				s.enqueue(func() { p.hotbar[slot-36] = item })
			}
		case proto.SPChatMessage:
			msg := r.String()
			s.enqueue(func() {
				s.Logs.Info("<%s> %s", p.name, msg)
				s.chat(fmt.Sprintf("<%s> %s", p.name, msg), "white")
			})
		case proto.SPChatCommand:
			cmd := r.String()
			s.enqueue(func() { s.command(p, cmd) })
		}
	}
}
