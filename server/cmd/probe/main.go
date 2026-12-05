// probe はサーバー(バニラでも自作でも)にクライアントとしてつなぎ、受け取ったパケットを記録する。
// バニラが何をどの形式で送ってくるかを調べたり、自作サーバーの動作確認に使う。
//
//	go run ./cmd/probe -addr 127.0.0.1:25566 -out /tmp/capture -seconds 8
package main

import (
	"bufio"
	"crypto/md5"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

func names(phase, dir string) map[int32]string {
	m := map[int32]string{}
	for n, id := range vanilla.Packets[phase][dir] {
		m[id] = n[len("minecraft:"):]
	}
	return m
}

func offlineUUID(name string) [16]byte {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return h
}

func main() {
	addr := flag.String("addr", "127.0.0.1:25565", "接続先")
	out := flag.String("out", "", "記録先のディレクトリ(空なら記録しない)")
	secs := flag.Int("seconds", 8, "プレイ中に何秒記録するか")
	user := flag.String("name", "Probe", "名前")
	walk := flag.Float64("walk", 0, "プレイ中に東(+x)へ毎秒何ブロック歩くか(チャンクの送受信の確認用)")
	flag.Parse()

	c, err := net.Dial("tcp", *addr)
	if err != nil {
		fmt.Println("接続できません:", err)
		os.Exit(1)
	}
	r := bufio.NewReaderSize(c, 1<<20)
	send := func(phase, name string, f func(w *proto.W)) {
		w := proto.NewPacket(vanilla.Packet(phase, "serverbound", name))
		if f != nil {
			f(w)
		}
		c.Write(w.Frame())
	}
	host, _, _ := net.SplitHostPort(*addr)
	hs := proto.NewPacket(0)
	hs.VarInt(vanilla.ProtocolVersion)
	hs.String(host)
	hs.U16(25565)
	hs.VarInt(2)
	c.Write(hs.Frame())
	send("login", "hello", func(w *proto.W) { w.String(*user); w.UUID(offlineUUID(*user)) })

	if *out != "" {
		os.MkdirAll(*out, 0o755)
	}
	phase := "login"
	seq := 0
	counts := map[string]int{}
	var deadline time.Time
	var px, py, pz float64
	var walking bool
	lastMove := time.Now()
	for {
		if walking && time.Since(lastMove) > 50*time.Millisecond {
			px += *walk * time.Since(lastMove).Seconds()
			lastMove = time.Now()
			send("play", "move_player_pos", func(w *proto.W) { w.F64(px); w.F64(py); w.F64(pz); w.U8(1) })
		}
		if !deadline.IsZero() {
			c.SetReadDeadline(deadline)
		}
		frame, err := proto.ReadFrame(r)
		if err != nil {
			break
		}
		pr := proto.NewR(frame)
		id := pr.VarInt()
		name := names(phase, "clientbound")[id]
		if name == "" {
			name = fmt.Sprintf("unknown_%02x", id)
		}
		seq++
		counts[phase+"/"+name]++
		if *out != "" {
			os.WriteFile(filepath.Join(*out, fmt.Sprintf("%05d_%s_%s.bin", seq, phase, name)), frame, 0o644)
		}
		body := pr.Rest()
		switch phase + "/" + name {
		case "login/login_finished":
			send("login", "login_acknowledged", nil)
			phase = "configuration"
		case "configuration/select_known_packs":
			send("configuration", "select_known_packs", func(w *proto.W) {
				w.VarInt(1)
				w.String("minecraft")
				w.String("core")
				w.String(vanilla.Version)
			})
		case "configuration/keep_alive":
			send("configuration", "keep_alive", func(w *proto.W) { w.Write(body) })
		case "configuration/ping":
			send("configuration", "pong", func(w *proto.W) { w.Write(body) })
		case "configuration/finish_configuration":
			send("configuration", "finish_configuration", nil)
			phase = "play"
			deadline = time.Now().Add(time.Duration(*secs) * time.Second)
		case "play/keep_alive":
			send("play", "keep_alive", func(w *proto.W) { w.Write(body) })
		case "play/ping":
			send("play", "pong", func(w *proto.W) { w.Write(body) })
		case "play/player_position":
			// 26.3: 確認には位置と向きも付ける
			br := proto.NewR(body)
			tp := br.VarInt()
			x, y, z := br.F64(), br.F64(), br.F64()
			br.F64()
			br.F64()
			br.F64()
			yaw, pitch := br.F32(), br.F32()
			px, py, pz = x, y, z
			walking = *walk > 0
			send("play", "accept_teleportation", func(w *proto.W) {
				w.VarInt(tp)
				w.F64(x)
				w.F64(y)
				w.F64(z)
				w.F32(yaw)
				w.F32(pitch)
			})
		case "play/chunk_batch_finished":
			send("play", "chunk_batch_received", func(w *proto.W) { w.F32(64) })
		case "play/disconnect", "login/login_disconnect", "configuration/disconnect":
			fmt.Printf("切断された: %q\n", body)
		}
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%-45s %d\n", k, counts[k])
	}
}
