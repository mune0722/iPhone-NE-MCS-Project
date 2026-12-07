package server

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
)

// /data 用のつなぎ(コマンドストレージ・ブロックエンティティ・プレイヤー)。

func (c cmdPlayer) EntityNBT() map[string]any { return c.p.s.playerNBT(c.p) }

// --- コマンドストレージ(data/command_storage_<namespace>.dat) ---

func (s *Server) storagePath(ns string) string {
	return filepath.Join(s.cfg.WorldDir, "data", "command_storage_"+ns+".dat")
}

func splitStorageID(id string) (string, string) {
	if i := strings.IndexByte(id, ':'); i >= 0 {
		return id[:i], id[i+1:]
	}
	return "minecraft", id
}

func (s *Server) storageContents(ns string) map[string]any {
	if s.cmdStorage == nil {
		s.cmdStorage = map[string]map[string]any{}
	}
	if m, ok := s.cmdStorage[ns]; ok {
		return m
	}
	m := map[string]any{}
	if s.cfg.WorldDir != "" {
		if d := readDat(s.storagePath(ns)); d != nil {
			if c, ok := d["contents"].(map[string]any); ok {
				m = c
			}
		}
	}
	s.cmdStorage[ns] = m
	return m
}

func (c cmdWorld) Storage(id string) map[string]any {
	ns, p := splitStorageID(id)
	m, _ := c.s.storageContents(ns)[p].(map[string]any)
	return m
}

func (c cmdWorld) SetStorage(id string, v map[string]any) {
	ns, p := splitStorageID(id)
	cont := c.s.storageContents(ns)
	cont[p] = v
	if c.s.cfg.WorldDir == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(c.s.storagePath(ns)), 0o755)
	_ = writeRoot(c.s.storagePath(ns), map[string]any{
		"data":        map[string]any{"contents": cont},
		"DataVersion": int32(5023),
	})
}

// --- ブロックエンティティ ---

func (c cmdWorld) BlockEntityNBT(x, y, z int) (map[string]any, bool) {
	s := c.s
	k := [3]int{x, y, z}
	if ct := s.containers[k]; ct != nil {
		s.saveContainer(ct)
	}
	d := s.beData(x, y, z)
	if d == nil {
		if blockstate.BlockEntityType(s.level.Get(x, y, z)) == "" {
			return nil, false
		}
		d = map[string]any{"id": blockstate.BlockEntityType(s.level.Get(x, y, z))}
	}
	out := map[string]any{}
	for kk, v := range d {
		out[kk] = v
	}
	out["x"], out["y"], out["z"] = int32(x), int32(y), int32(z)
	return out, true
}

func (c cmdWorld) SetBlockEntityNBT(x, y, z int, m map[string]any) {
	s := c.s
	m["x"], m["y"], m["z"] = int32(x), int32(y), int32(z)
	s.level.Column(x>>4, z>>4).SetBlockEntity(x, y, z, m)
	k := [3]int{x, y, z}
	if ct := s.containers[k]; ct != nil {
		for i := range ct.items {
			ct.items[i] = stack{}
		}
		if list, ok := m["Items"].([]any); ok {
			for _, e := range list {
				em, _ := e.(map[string]any)
				if slot, ok := em["Slot"].(int8); ok && int(slot) >= 0 && int(slot) < len(ct.items) {
					ct.items[slot] = nbtStack(em)
				}
			}
		}
	}
}

var (
	_ command.StorageAccess     = cmdWorld{}
	_ command.BlockEntityAccess = cmdWorld{}
	_ command.EntityNBT         = cmdPlayer{}
)
