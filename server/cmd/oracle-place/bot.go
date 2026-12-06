package main

import (
	"bufio"
	"crypto/md5"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// Update はバニラが送ってきたブロックの変化(絶対座標)。
type Update struct {
	X, Y, Z int
	State   uint16
}

// Bot はバニラに入って、ブロックを置いて、変化を記録するクライアント。
type Bot struct {
	c       net.Conn
	r       *bufio.Reader
	mu      sync.Mutex
	updates []Update
	ackSeq  int32
	seq     int32
	ids     map[int32]string
	ready   chan struct{}
	tpID    int32
}

var dbg = os.Getenv("DBG") != ""

func offlineUUID(name string) [16]byte {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return h
}

func (b *Bot) send(phase, name string, f func(w *proto.W)) {
	w := proto.NewPacket(vanilla.Packet(phase, "serverbound", name))
	if f != nil {
		f(w)
	}
	b.c.Write(w.Frame())
}

func Connect(addr, user string) (*Bot, error) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	b := &Bot{c: c, r: bufio.NewReaderSize(c, 1<<20), ready: make(chan struct{}), ids: map[int32]string{}}
	host, _, _ := net.SplitHostPort(addr)
	hs := proto.NewPacket(0)
	hs.VarInt(vanilla.ProtocolVersion)
	hs.String(host)
	hs.U16(25565)
	hs.VarInt(2)
	c.Write(hs.Frame())
	b.send("login", "hello", func(w *proto.W) { w.String(user); w.UUID(offlineUUID(user)) })
	go b.loop()
	select {
	case <-b.ready:
	case <-time.After(20 * time.Second):
		return nil, fmt.Errorf("参加がタイムアウト")
	}
	return b, nil
}

func (b *Bot) loop() {
	phase := "login"
	names := func(p string) map[int32]string {
		if m, ok := b.ids[0]; ok && m == "" {
		}
		m := map[int32]string{}
		for n, id := range vanilla.Packets[p]["clientbound"] {
			m[id] = strings.TrimPrefix(n, "minecraft:")
		}
		return m
	}
	tbl := map[string]map[int32]string{}
	for _, p := range []string{"login", "configuration", "play"} {
		tbl[p] = names(p)
	}
	opened := false
	for {
		frame, err := proto.ReadFrame(b.r)
		if err != nil {
			return
		}
		pr := proto.NewR(frame)
		id := pr.VarInt()
		name := tbl[phase][id]
		body := pr.Rest()
		pr = proto.NewR(body)
		if dbg && (strings.Contains(name, "block") || strings.Contains(name, "ack") || name == "disconnect") {
			fmt.Printf("  [%s] %s (%d bytes)\n", time.Now().Format("05.000"), name, len(body))
		}
		switch phase + "/" + name {
		case "login/login_finished":
			b.send("login", "login_acknowledged", nil)
			phase = "configuration"
		case "configuration/select_known_packs":
			b.send("configuration", "select_known_packs", func(w *proto.W) {
				w.VarInt(1)
				w.String("minecraft")
				w.String("core")
				w.String(vanilla.Version)
			})
		case "configuration/keep_alive":
			b.send("configuration", "keep_alive", func(w *proto.W) { w.Write(body) })
		case "configuration/ping":
			b.send("configuration", "pong", func(w *proto.W) { w.Write(body) })
		case "configuration/finish_configuration":
			b.send("configuration", "finish_configuration", nil)
			phase = "play"
		case "play/keep_alive":
			b.send("play", "keep_alive", func(w *proto.W) { w.Write(body) })
		case "play/ping":
			b.send("play", "pong", func(w *proto.W) { w.Write(body) })
		case "play/player_position":
			br := proto.NewR(body)
			tp := br.VarInt()
			x, y, z := br.F64(), br.F64(), br.F64()
			br.F64()
			br.F64()
			br.F64()
			yaw, pitch := br.F32(), br.F32()
			b.send("play", "accept_teleportation", func(w *proto.W) {
				w.VarInt(tp)
				w.F64(x)
				w.F64(y)
				w.F64(z)
				w.F32(yaw)
				w.F32(pitch)
			})
			if !opened {
				opened = true
				close(b.ready)
			}
		case "play/chunk_batch_finished":
			b.send("play", "chunk_batch_received", func(w *proto.W) { w.F32(64) })
		case "play/block_update":
			x, y, z := pr.Position()
			st := pr.VarInt()
			b.mu.Lock()
			b.updates = append(b.updates, Update{x, y, z, uint16(st)})
			b.mu.Unlock()
		case "play/section_blocks_update":
			sp := pr.I64()
			sx, sy, sz := int(sp>>42), int(sp<<44>>44), int(sp<<22>>42)
			n := int(pr.VarInt())
			b.mu.Lock()
			for i := 0; i < n; i++ {
				v := readVarLong(pr)
				st := uint16(v >> 12)
				lx, lz, ly := int(v>>8&15), int(v>>4&15), int(v&15)
				b.updates = append(b.updates, Update{sx*16 + lx, sy*16 + ly, sz*16 + lz, st})
			}
			b.mu.Unlock()
		case "play/block_changed_ack":
			s := pr.VarInt()
			b.mu.Lock()
			b.ackSeq = s
			b.mu.Unlock()
		case "play/disconnect", "login/login_disconnect":
			fmt.Printf("切断された: %q\n", body)
		}
	}
}

func readVarLong(r *proto.R) int64 {
	var v int64
	for i := 0; i < 10; i++ {
		c := r.U8()
		v |= int64(c&0x7f) << (7 * i)
		if c&0x80 == 0 {
			break
		}
	}
	return v
}

func (b *Bot) Reset() {
	b.mu.Lock()
	b.updates = nil
	b.mu.Unlock()
}

func (b *Bot) Rot(yaw, pitch float32) {
	b.send("play", "move_player_rot", func(w *proto.W) { w.F32(yaw); w.F32(pitch); w.U8(0) })
}

func (b *Bot) Sneak(on bool) {
	b.send("play", "player_input", func(w *proto.W) {
		if on {
			w.U8(32)
		} else {
			w.U8(0)
		}
	})
}

func (b *Bot) Hold(item int32) {
	b.send("play", "set_creative_mode_slot", func(w *proto.W) {
		w.I16(36)
		w.VarInt(1)
		w.VarInt(item)
		w.VarInt(0)
		w.VarInt(0)
	})
}

// Use は use_item_on を送り、ack と、その後の少しの間のブロック変化を集める。
func (b *Bot) Use(x, y, z, face int, cx, cy, cz float32, wait time.Duration) []Update {
	b.seq++
	if dbg {
		fmt.Printf("  [%s] USE seq=%d\n", time.Now().Format("05.000"), b.seq)
	}
	seq := b.seq
	b.send("play", "use_item_on", func(w *proto.W) {
		w.VarInt(0)
		w.Position(x, y, z)
		w.VarInt(int32(face))
		w.F32(cx)
		w.F32(cy)
		w.F32(cz)
		w.Bool(false)
		w.Bool(false)
		w.VarInt(seq)
	})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		b.mu.Lock()
		ok := b.ackSeq >= seq
		b.mu.Unlock()
		if ok {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	time.Sleep(wait)
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Update(nil), b.updates...)
}

// Collect は、いままでに集めたブロック変化を返す。
func (b *Bot) Collect() []Update {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Update(nil), b.updates...)
}
