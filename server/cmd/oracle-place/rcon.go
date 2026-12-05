package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"
)

// Rcon は最小の RCON クライアント。
type Rcon struct{ c net.Conn }

func rpkt(id, t int32, body string) []byte {
	b := make([]byte, 0, 14+len(body))
	b = binary.LittleEndian.AppendUint32(b, uint32(10+len(body)))
	b = binary.LittleEndian.AppendUint32(b, uint32(id))
	b = binary.LittleEndian.AppendUint32(b, uint32(t))
	b = append(b, body...)
	return append(b, 0, 0)
}

func (r *Rcon) read() (string, error) {
	var n [4]byte
	if _, err := io.ReadFull(r.c, n[:]); err != nil {
		return "", err
	}
	buf := make([]byte, binary.LittleEndian.Uint32(n[:]))
	if _, err := io.ReadFull(r.c, buf); err != nil {
		return "", err
	}
	return string(buf[8 : len(buf)-2]), nil
}

func DialRcon(addr, pass string) (*Rcon, error) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	r := &Rcon{c}
	c.Write(rpkt(1, 3, pass))
	if _, err := r.read(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Rcon) Cmd(s string) string {
	t := time.Now()
	r.c.Write(rpkt(2, 2, s))
	out, _ := r.read()
	if dbg {
		fmt.Printf("  [%s] rcon %.3fs %s -> %s\n", time.Now().Format("05.000"), time.Since(t).Seconds(), s, out)
	}
	return out
}
