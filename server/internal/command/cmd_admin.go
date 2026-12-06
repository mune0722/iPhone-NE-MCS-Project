package command

import (
	"fmt"
	"regexp"
	"strings"
)

// BanInfo は banlist に出る 1 件。
type BanInfo struct {
	Name   Msg // 表示名(プレイヤーなら名前、IP ならその文字列)
	Source string
	Reason Msg
}

// Admin はサーバーの運用に関わる操作(BAN・ホワイトリスト・保存・停止)。
type Admin interface {
	// BanPlayer は BAN する(すでに BAN 済みなら false)。reason は空ならバニラの既定の理由。
	BanPlayer(p Profile, source, reason string) bool
	PardonPlayer(name string) bool
	BanIP(ip, source, reason string) bool
	PardonIP(ip string) bool
	IsIPBanned(ip string) bool
	IsPlayerBanned(name string) bool
	BanList(ips, players bool) []BanInfo
	// ReasonOf は BAN の理由のコンポーネント(なければ既定)。
	Whitelist() Whitelist
	SaveAll(flush bool) bool
	// SetSaving は自動保存の入り切り。変わったなら true。
	SetSaving(on bool) bool
	Stop()
}

// Whitelist はホワイトリスト。
type Whitelist interface {
	Enabled() bool
	SetEnabled(on bool)
	Add(p Profile) bool
	Remove(p Profile) bool
	Names() []string
	Reload()
}

var ipPattern = regexp.MustCompile(`^(?:(?:25[0-5]|2[0-4]\d|[01]?\d?\d)(?:\.(?:25[0-5]|2[0-4]\d|[01]?\d?\d)){3})$`)

// IPOf はプレイヤーの接続元 IP(取れる実装だけ)。
type IPOf interface{ IP() string }

func defaultReason() Msg { return translate("multiplayer.disconnect.banned.reason.default") }

func reasonOpt(c *Ctx, name string) (string, error) {
	if !c.Has(name) {
		return "", nil
	}
	m, err := c.Arg(name).(*MessageArg).Resolve(c.Src, c.Src.Perm >= 2)
	if err != nil {
		return "", err
	}
	return plainText(m), nil
}

// plainText はコンポーネントを平文にする(Component.getString)。
func plainText(m any) string {
	switch v := m.(type) {
	case string:
		return v
	case Msg:
		var b strings.Builder
		if t, ok := v["text"].(string); ok {
			b.WriteString(t)
		}
		if ex, ok := v["extra"].([]any); ok {
			for _, e := range ex {
				b.WriteString(plainText(e))
			}
		}
		return b.String()
	}
	return fmt.Sprint(m)
}

func init() {
	// --- op / deop ---
	opCmd := func(on bool) func(c *Ctx) (int, error) {
		return func(c *Ctx) (int, error) {
			ps, err := c.Profiles("targets")
			if err != nil {
				return 0, err
			}
			n := 0
			for _, p := range ps {
				if c.Src.Env.Op(p.Name, on) {
					n++
					key := "commands.op.success"
					if !on {
						key = "commands.deop.success"
					}
					c.Src.SendSuccess(translate(key, text(p.Name)), true)
				}
			}
			if n == 0 {
				if on {
					return 0, fail("commands.op.failed")
				}
				return 0, fail("commands.deop.failed")
			}
			return n, nil
		}
	}
	register("op <targets>", opCmd(true))
	register("deop <targets>", opCmd(false))

	// --- kick ---
	kick := func(c *Ctx, hasReason bool) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		reason := translate("multiplayer.disconnect.kicked")
		if hasReason {
			m, err := c.Arg("reason").(*MessageArg).Resolve(c.Src, c.Src.Perm >= 2)
			if err != nil {
				return 0, err
			}
			reason = m
		}
		for _, p := range ps {
			if k, ok := p.(Kickable); ok {
				k.Kick(reason)
			}
			c.Src.SendSuccess(translate("commands.kick.success", p.DisplayName(), reason), true)
		}
		return len(ps), nil
	}
	register("kick <targets>", func(c *Ctx) (int, error) { return kick(c, false) })
	register("kick <targets> <reason>", func(c *Ctx) (int, error) { return kick(c, true) })

	// --- ban ---
	ban := func(c *Ctx) (int, error) {
		ps, err := c.Profiles("targets")
		if err != nil {
			return 0, err
		}
		reason, err := reasonOpt(c, "reason")
		if err != nil {
			return 0, err
		}
		adm := c.Src.Env.Admin()
		n := 0
		for _, p := range ps {
			if !adm.BanPlayer(p, c.Src.TextName(), reason) {
				continue
			}
			n++
			rc := defaultReason()
			if reason != "" {
				rc = text(reason)
			}
			c.Src.SendSuccess(translate("commands.ban.success", text(p.Name), rc), true)
			if pl := c.Src.Env.PlayerByName(p.Name); pl != nil {
				if k, ok := pl.(Kickable); ok {
					k.Kick(translate("multiplayer.disconnect.banned.reason", rc))
				}
			}
		}
		if n == 0 {
			return 0, fail("commands.ban.failed")
		}
		return n, nil
	}
	register("ban <targets>", ban)
	register("ban <targets> <reason>", ban)

	banIP := func(c *Ctx) (int, error) {
		target := c.Str("target")
		reason, err := reasonOpt(c, "reason")
		if err != nil {
			return 0, err
		}
		ip := target
		if !ipPattern.MatchString(target) {
			p := c.Src.Env.PlayerByName(target)
			ipo, ok := p.(IPOf)
			if p == nil || !ok {
				return 0, fail("commands.banip.invalid")
			}
			ip = ipo.IP()
		}
		adm := c.Src.Env.Admin()
		if !adm.BanIP(ip, c.Src.TextName(), reason) {
			return 0, fail("commands.banip.failed")
		}
		rc := defaultReason()
		if reason != "" {
			rc = text(reason)
		}
		var same []Entity
		for _, p := range c.Src.Env.Players() {
			if ipo, ok := p.(IPOf); ok && ipo.IP() == ip {
				same = append(same, p)
			}
		}
		c.Src.SendSuccess(translate("commands.banip.success", text(ip), rc), true)
		if len(same) > 0 {
			c.Src.SendSuccess(translate("commands.banip.info", int32(len(same)), joinNames(same)), true)
		}
		for _, p := range same {
			if k, ok := p.(Kickable); ok {
				k.Kick(translate("multiplayer.disconnect.ip_banned"))
			}
		}
		return len(same), nil
	}
	register("ban-ip <target>", banIP)
	register("ban-ip <target> <reason>", banIP)

	register("pardon <targets>", func(c *Ctx) (int, error) {
		ps, err := c.Profiles("targets")
		if err != nil {
			return 0, err
		}
		n := 0
		for _, p := range ps {
			if c.Src.Env.Admin().PardonPlayer(p.Name) {
				n++
				c.Src.SendSuccess(translate("commands.pardon.success", text(p.Name)), true)
			}
		}
		if n == 0 {
			return 0, fail("commands.pardon.failed")
		}
		return n, nil
	})
	register("pardon-ip <target>", func(c *Ctx) (int, error) {
		t := c.Str("target")
		if !ipPattern.MatchString(t) {
			return 0, fail("commands.pardonip.invalid")
		}
		if !c.Src.Env.Admin().PardonIP(t) {
			return 0, fail("commands.pardonip.failed")
		}
		c.Src.SendSuccess(translate("commands.pardonip.success", text(t)), true)
		return 1, nil
	})
	banlist := func(ips, players bool) func(c *Ctx) (int, error) {
		return func(c *Ctx) (int, error) {
			list := c.Src.Env.Admin().BanList(ips, players)
			if len(list) == 0 {
				c.Src.SendSuccess(translate("commands.banlist.none"), false)
				return 0, nil
			}
			c.Src.SendSuccess(translate("commands.banlist.list", int32(len(list))), false)
			for _, e := range list {
				c.Src.SendSuccess(translate("commands.banlist.entry", e.Name, text(e.Source), e.Reason), false)
			}
			return len(list), nil
		}
	}
	register("banlist", banlist(true, true))
	register("banlist ips", banlist(true, false))
	register("banlist players", banlist(false, true))

	// --- whitelist ---
	register("whitelist on", func(c *Ctx) (int, error) {
		wl := c.Src.Env.Admin().Whitelist()
		if wl.Enabled() {
			return 0, fail("commands.whitelist.alreadyOn")
		}
		wl.SetEnabled(true)
		c.Src.SendSuccess(translate("commands.whitelist.enabled"), true)
		return 1, nil
	})
	register("whitelist off", func(c *Ctx) (int, error) {
		wl := c.Src.Env.Admin().Whitelist()
		if !wl.Enabled() {
			return 0, fail("commands.whitelist.alreadyOff")
		}
		wl.SetEnabled(false)
		c.Src.SendSuccess(translate("commands.whitelist.disabled"), true)
		return 1, nil
	})
	register("whitelist list", func(c *Ctx) (int, error) {
		names := c.Src.Env.Admin().Whitelist().Names()
		if len(names) == 0 {
			c.Src.SendSuccess(translate("commands.whitelist.none"), false)
		} else {
			c.Src.SendSuccess(translate("commands.whitelist.list", int32(len(names)), strings.Join(names, ", ")), false)
		}
		return len(names), nil
	})
	register("whitelist reload", func(c *Ctx) (int, error) {
		c.Src.Env.Admin().Whitelist().Reload()
		c.Src.SendSuccess(translate("commands.whitelist.reloaded"), true)
		return 1, nil
	})
	register("whitelist add <targets>", func(c *Ctx) (int, error) {
		ps, err := c.Profiles("targets")
		if err != nil {
			return 0, err
		}
		n := 0
		for _, p := range ps {
			if c.Src.Env.Admin().Whitelist().Add(p) {
				n++
				c.Src.SendSuccess(translate("commands.whitelist.add.success", text(p.Name)), true)
			}
		}
		if n == 0 {
			return 0, fail("commands.whitelist.add.failed")
		}
		return n, nil
	})
	register("whitelist remove <targets>", func(c *Ctx) (int, error) {
		ps, err := c.Profiles("targets")
		if err != nil {
			return 0, err
		}
		n := 0
		for _, p := range ps {
			if c.Src.Env.Admin().Whitelist().Remove(p) {
				n++
				c.Src.SendSuccess(translate("commands.whitelist.remove.success", text(p.Name)), true)
			}
		}
		if n == 0 {
			return 0, fail("commands.whitelist.remove.failed")
		}
		return n, nil
	})

	// --- save-* / stop ---
	register("save-all", func(c *Ctx) (int, error) { return saveAll(c, false) })
	register("save-all flush", func(c *Ctx) (int, error) { return saveAll(c, true) })
	register("save-off", func(c *Ctx) (int, error) {
		if !c.Src.Env.Admin().SetSaving(false) {
			return 0, fail("commands.save.alreadyOff")
		}
		c.Src.SendSuccess(translate("commands.save.disabled"), true)
		return 1, nil
	})
	register("save-on", func(c *Ctx) (int, error) {
		if !c.Src.Env.Admin().SetSaving(true) {
			return 0, fail("commands.save.alreadyOn")
		}
		c.Src.SendSuccess(translate("commands.save.enabled"), true)
		return 1, nil
	})
	register("stop", func(c *Ctx) (int, error) {
		c.Src.SendSuccess(translate("commands.stop.stopping"), true)
		c.Src.Env.Admin().Stop()
		return 1, nil
	})
}

func saveAll(c *Ctx, flush bool) (int, error) {
	c.Src.SendSuccess(translate("commands.save.saving"), false)
	if !c.Src.Env.Admin().SaveAll(flush) {
		return 0, fail("commands.save.failed")
	}
	c.Src.SendSuccess(translate("commands.save.success"), true)
	return 1, nil
}
