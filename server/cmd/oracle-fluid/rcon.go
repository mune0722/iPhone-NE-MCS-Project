package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"
)

// rcon は Source RCON の最小のクライアント(バニラのサーバーにコマンドを送る)。
type rcon struct {
	c  net.Conn
	id int32
}

func dialRcon(addr, pass string) (*rcon, error) {
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	r := &rcon{c: c}
	if _, err := r.send(3, pass); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *rcon) Close() { r.c.Close() }

func (r *rcon) send(typ int32, body string) (string, error) {
	r.id++
	b := make([]byte, 0, 14+len(body))
	b = binary.LittleEndian.AppendUint32(b, uint32(10+len(body)))
	b = binary.LittleEndian.AppendUint32(b, uint32(r.id))
	b = binary.LittleEndian.AppendUint32(b, uint32(typ))
	b = append(b, body...)
	b = append(b, 0, 0)
	r.c.SetDeadline(time.Now().Add(60 * time.Second))
	if _, err := r.c.Write(b); err != nil {
		return "", err
	}
	var hdr [4]byte
	if _, err := io.ReadFull(r.c, hdr[:]); err != nil {
		return "", err
	}
	n := binary.LittleEndian.Uint32(hdr[:])
	data := make([]byte, n)
	if _, err := io.ReadFull(r.c, data); err != nil {
		return "", err
	}
	if int32(binary.LittleEndian.Uint32(data[:4])) == -1 {
		return "", fmt.Errorf("rcon の認証に失敗")
	}
	return string(data[8 : len(data)-2]), nil
}

// Cmd はコマンドを1つ送って、返事を返す。
func (r *rcon) Cmd(cmd string) (string, error) { return r.send(2, cmd) }
