package server

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
)

// opEntry は ops.json の 1 件(バニラと同じ形)。
type opEntry struct {
	UUID   string `json:"uuid"`
	Name   string `json:"name"`
	Level  int    `json:"level"`
	Bypass bool   `json:"bypassesPlayerLimit"`
}

func uuidString(u [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}

// offlineUUID はオフラインモードの UUID(名前から決まる)。
func offlineUUID(name string) [16]byte {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return h
}

// loadOps は ops.json を読む(無ければ空)。
func (s *Server) loadOps() error {
	s.ops = nil
	b, err := os.ReadFile(s.cfg.OpsFile)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, &s.ops)
}

func (s *Server) saveOps() error {
	b, err := json.MarshalIndent(s.ops, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.cfg.OpsFile, append(b, '\n'), 0o644)
}

// opLevelOf は UUID の権限レベル(OP でなければ 0)。
func (s *Server) opLevelOf(u [16]byte) int {
	id := uuidString(u)
	for _, e := range s.ops {
		if strings.EqualFold(e.UUID, id) {
			return e.Level
		}
	}
	return 0
}

// setOp は OP を付ける(on)か外す。変わったら true。オンラインなら権限と木を更新する。
func (s *Server) setOp(name string, u [16]byte, on bool) bool {
	id := uuidString(u)
	idx := -1
	for i, e := range s.ops {
		if strings.EqualFold(e.UUID, id) {
			idx = i
			break
		}
	}
	level := 0
	if on {
		if idx >= 0 {
			return false
		}
		level = s.cfg.OpLevel
		s.ops = append(s.ops, opEntry{UUID: id, Name: name, Level: level})
	} else {
		if idx < 0 {
			return false
		}
		s.ops = append(s.ops[:idx], s.ops[idx+1:]...)
	}
	if err := s.saveOps(); err != nil {
		s.Logs.Err("ops.json の保存に失敗: %v", err)
	}
	for _, p := range s.players {
		if p.joined && p.uuid == u {
			p.opLevel = level
			p.send(registry.CommandsPacket(level))
			p.sendEntityEvent(24 + level)
		}
	}
	return true
}
