package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
)

// BAN 一覧とホワイトリスト(バニラと同じ JSON の形。ファイルはワールドの 1 つ上(サーバーのフォルダ)ではなく OpsFile と同じ場所)。

type banEntry struct {
	UUID    string `json:"uuid,omitempty"`
	Name    string `json:"name,omitempty"`
	IP      string `json:"ip,omitempty"`
	Created string `json:"created"`
	Source  string `json:"source"`
	Expires string `json:"expires"`
	Reason  string `json:"reason"`
}

type wlEntry struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

type access struct {
	dir     string
	players []banEntry
	ips     []banEntry
	white   []wlEntry
	enabled bool
}

func newAccess(dir string) *access {
	a := &access{dir: dir}
	a.reload()
	return a
}

func (a *access) file(n string) string { return filepath.Join(a.dir, n) }

func loadJSON(path string, v any) {
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, v)
	}
}

func saveJSON(path string, v any) {
	if b, err := json.MarshalIndent(v, "", "  "); err == nil {
		_ = os.WriteFile(path, append(b, '\n'), 0o644)
	}
}

func (a *access) reload() {
	a.players, a.ips, a.white = nil, nil, nil
	loadJSON(a.file("banned-players.json"), &a.players)
	loadJSON(a.file("banned-ips.json"), &a.ips)
	loadJSON(a.file("whitelist.json"), &a.white)
}

func banTime() string { return time.Now().Format("2006-01-02 15:04:05 -0700") }

func (a *access) playerBan(u [16]byte) *banEntry {
	id := uuidString(u)
	for i := range a.players {
		if strings.EqualFold(a.players[i].UUID, id) {
			return &a.players[i]
		}
	}
	return nil
}

func (a *access) ipBan(ip string) *banEntry {
	for i := range a.ips {
		if a.ips[i].IP == ip {
			return &a.ips[i]
		}
	}
	return nil
}

func (a *access) whitelisted(u [16]byte) bool {
	id := uuidString(u)
	for _, w := range a.white {
		if strings.EqualFold(w.UUID, id) {
			return true
		}
	}
	return false
}

// cmdAdmin は command.Admin。
type cmdAdmin struct{ s *Server }

func (c cmdAdmin) a() *access { return c.s.access }

func (c cmdAdmin) BanPlayer(p command.Profile, source, reason string) bool {
	a := c.a()
	if a.playerBan(p.UUID) != nil {
		return false
	}
	if reason == "" {
		reason = "Banned by an operator."
	}
	a.players = append(a.players, banEntry{UUID: uuidString(p.UUID), Name: p.Name, Created: banTime(), Source: source, Expires: "forever", Reason: reason})
	saveJSON(a.file("banned-players.json"), a.players)
	return true
}

func (c cmdAdmin) PardonPlayer(name string) bool {
	a := c.a()
	for i, b := range a.players {
		if strings.EqualFold(b.Name, name) {
			a.players = append(a.players[:i], a.players[i+1:]...)
			saveJSON(a.file("banned-players.json"), a.players)
			return true
		}
	}
	return false
}

func (c cmdAdmin) BanIP(ip, source, reason string) bool {
	a := c.a()
	if a.ipBan(ip) != nil {
		return false
	}
	if reason == "" {
		reason = "Banned by an operator."
	}
	a.ips = append(a.ips, banEntry{IP: ip, Created: banTime(), Source: source, Expires: "forever", Reason: reason})
	saveJSON(a.file("banned-ips.json"), a.ips)
	return true
}

func (c cmdAdmin) PardonIP(ip string) bool {
	a := c.a()
	for i, b := range a.ips {
		if b.IP == ip {
			a.ips = append(a.ips[:i], a.ips[i+1:]...)
			saveJSON(a.file("banned-ips.json"), a.ips)
			return true
		}
	}
	return false
}

func (c cmdAdmin) IsIPBanned(ip string) bool { return c.a().ipBan(ip) != nil }

func (c cmdAdmin) IsPlayerBanned(name string) bool {
	for _, b := range c.a().players {
		if strings.EqualFold(b.Name, name) {
			return true
		}
	}
	return false
}

func (c cmdAdmin) BanList(ips, players bool) []command.BanInfo {
	var out []command.BanInfo
	a := c.a()
	if ips {
		for _, b := range a.ips {
			out = append(out, command.BanInfo{Name: command.Msg{"text": b.IP}, Source: b.Source, Reason: command.Msg{"text": b.Reason}})
		}
	}
	if players {
		for _, b := range a.players {
			out = append(out, command.BanInfo{Name: command.Msg{"text": b.Name}, Source: b.Source, Reason: command.Msg{"text": b.Reason}})
		}
	}
	return out
}

func (c cmdAdmin) Whitelist() command.Whitelist { return cmdWhitelist{c.s} }

func (c cmdAdmin) SaveAll(flush bool) bool {
	s := c.s
	s.saveAllPlayers()
	if err := s.world.save(s.cfg.WorldDir); err != nil {
		s.Logs.Err("時計・天気の保存に失敗: %v", err)
		return false
	}
	s.saveWorldExtras()
	s.saveMobs(nil)
	if _, err := s.level.SaveAll(); err != nil {
		s.Logs.Err("ワールドの保存に失敗: %v", err)
		return false
	}
	return true
}

func (c cmdAdmin) SetSaving(on bool) bool {
	if c.s.noSave == !on {
		return false
	}
	c.s.noSave = !on
	return true
}

// Stop は tick ループの中から呼ばれるので別 goroutine で止める。
func (c cmdAdmin) Stop() { go c.s.Stop() }

type cmdWhitelist struct{ s *Server }

func (w cmdWhitelist) Enabled() bool      { return w.s.access.enabled }
func (w cmdWhitelist) SetEnabled(on bool) { w.s.access.enabled = on }

func (w cmdWhitelist) Add(p command.Profile) bool {
	a := w.s.access
	if a.whitelisted(p.UUID) {
		return false
	}
	a.white = append(a.white, wlEntry{UUID: uuidString(p.UUID), Name: p.Name})
	saveJSON(a.file("whitelist.json"), a.white)
	return true
}

func (w cmdWhitelist) Remove(p command.Profile) bool {
	a := w.s.access
	id := uuidString(p.UUID)
	for i, e := range a.white {
		if strings.EqualFold(e.UUID, id) {
			a.white = append(a.white[:i], a.white[i+1:]...)
			saveJSON(a.file("whitelist.json"), a.white)
			return true
		}
	}
	return false
}

func (w cmdWhitelist) Names() []string {
	var out []string
	for _, e := range w.s.access.white {
		out = append(out, e.Name)
	}
	return out
}

func (w cmdWhitelist) Reload() { w.s.access.reload() }

// loginDenied はログインを断る理由(なければ nil)。バニラの PlayerList.canPlayerLogin。
func (s *Server) loginDenied(name string, u [16]byte, addr string) command.Msg {
	a := s.access
	if b := a.playerBan(u); b != nil {
		m := command.Msg{"translate": "multiplayer.disconnect.banned.reason", "with": []any{command.Msg{"text": b.Reason}}}
		return m
	}
	ip := addr
	if i := strings.LastIndexByte(ip, ':'); i >= 0 {
		ip = ip[:i]
	}
	if b := a.ipBan(ip); b != nil {
		return command.Msg{"translate": "multiplayer.disconnect.banned_ip.reason", "with": []any{command.Msg{"text": b.Reason}}}
	}
	if a.enabled && s.opLevelOf(u) == 0 && !a.whitelisted(u) {
		return command.Msg{"translate": "multiplayer.disconnect.not_whitelisted"}
	}
	return nil
}
