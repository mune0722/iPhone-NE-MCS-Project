package server

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/advancement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 進捗(PlayerAdvancements)のサーバー側: 参加・保存・パケット・達成の報酬と告知・トリガー。

var pUpdateAdvancements = vanilla.Packet("play", "clientbound", "update_advancements")

func (c cmdPlayer) Advancements() *advancement.Player { return c.p.adv }

func (s *Server) advancementPath(p *Player) string {
	return filepath.Join(s.cfg.WorldDir, "advancements", uuidString(p.uuid)+".json")
}

// initAdvancements は参加時(PlayerAdvancements の作成と読み込み)。
func (s *Server) initAdvancements(p *Player) {
	p.adv = advancement.NewPlayer(advancement.Default(), advancement.Listener{
		Rewards: func(a *advancement.Advancement) { s.grantAdvancementRewards(p, a) },
		Announce: func(a *advancement.Advancement) {
			if s.rules.Bool("show_advancement_messages") {
				s.announceAdvancement(p, a)
			}
		},
	})
	if s.cfg.WorldDir != "" {
		if b, err := os.ReadFile(s.advancementPath(p)); err == nil {
			if err := p.adv.Unmarshal(b); err != nil {
				s.Logs.Err("%s の進捗を読めません: %v", p.name, err)
			}
		}
	}
	p.adv.InitVisibility()
	p.advSig = nil
}

func (s *Server) saveAdvancements(p *Player) {
	if s.cfg.WorldDir == "" || p.adv == nil {
		return
	}
	path := s.advancementPath(p)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.Logs.Err("進捗の保存に失敗: %v", err)
		return
	}
	if err := os.WriteFile(path, p.adv.Marshal(5023), 0o644); err != nil {
		s.Logs.Err("%s の進捗の保存に失敗: %v", p.name, err)
	}
}

// announceAdvancement は AdvancementType.createAnnouncement を全員に(PlayerList.broadcastSystemMessage)。
func (s *Server) announceAdvancement(p *Player, a *advancement.Advancement) {
	m := command.Translate("chat.type.advancement."+a.Display.TypeName(), cmdPlayer{p}.DisplayName(), command.AdvancementName(a))
	s.broadcast(systemChat(m))
}

// grantAdvancementRewards は AdvancementRewards.grant(経験値・レシピ)。ロットテーブルと関数は未対応。
func (s *Server) grantAdvancementRewards(p *Player, a *advancement.Advancement) {
	r := a.Rewards
	if r.Experience != 0 {
		s.giveExperiencePoints(p, int32(r.Experience))
	}
	if len(r.Recipes) > 0 {
		s.awardRecipes(p, r.Recipes)
	}
}

// tickAdvancements は ServerPlayer.tick のうち進捗の分(トリガーの判定と flushDirty)。
func (s *Server) tickAdvancements(p *Player) {
	if p.adv == nil {
		return
	}
	s.checkInventoryChanged(p)
	s.trigger(p, "minecraft:tick", nil)
	s.flushAdvancements(p)
}

func (s *Server) flushAdvancements(p *Player) {
	u := p.adv.Flush()
	if u == nil {
		return
	}
	p.send(updateAdvancementsPacket(u, true))
}

func writeIdent(pk *proto.W, id string) { pk.String(id) }

func updateAdvancementsPacket(u *advancement.Update, show bool) []byte {
	pk := proto.NewPacket(pUpdateAdvancements)
	pk.Bool(u.Reset)
	pk.VarInt(int32(len(u.Added)))
	for _, n := range u.Added {
		a := n.Adv
		writeIdent(pk, a.ID)
		pk.Bool(a.Parent != "")
		if a.Parent != "" {
			writeIdent(pk, a.Parent)
		}
		pk.Bool(a.Display != nil)
		if d := a.Display; d != nil {
			pk.Write(command.Encode(d.Title))
			pk.Write(command.Encode(d.Description))
			pk.VarInt(item.ID(d.Icon.ID))
			cnt := d.Icon.Count
			if cnt == 0 {
				cnt = 1
			}
			pk.VarInt(cnt)
			pk.VarInt(0) // DataComponentPatch(追加 0・削除 0。部品つきのアイコンは未対応)
			pk.VarInt(0)
			pk.VarInt(int32(d.Type()))
			flags := int32(0)
			if d.Background != "" {
				flags |= 1
			}
			if d.Toast() {
				flags |= 2
			}
			if d.Hidden {
				flags |= 4
			}
			pk.I32(flags)
			if d.Background != "" {
				writeIdent(pk, d.Background)
			}
		}
		pk.VarInt(int32(len(a.Requirements)))
		for _, g := range a.Requirements {
			pk.VarInt(int32(len(g)))
			for _, c := range g {
				pk.String(c)
			}
		}
		pk.Bool(a.Telemetry)
		pk.F32(n.X)
		pk.F32(n.Y)
	}
	pk.VarInt(int32(len(u.Removed)))
	for _, id := range u.Removed {
		writeIdent(pk, id)
	}
	pk.VarInt(int32(len(u.Progress)))
	for id, pr := range u.Progress {
		writeIdent(pk, id)
		pk.VarInt(int32(len(pr.Criteria)))
		for c, t := range pr.Criteria {
			pk.String(c)
			pk.Bool(t != nil)
			if t != nil {
				pk.I64(t.UnixMilli())
			}
		}
	}
	pk.Bool(show)
	return pk.Frame()
}

// --- トリガー ---

type advCrit struct {
	adv  *advancement.Advancement
	name string
	cond map[string]any
}

var advByTrigger map[string][]advCrit

func advIndex() map[string][]advCrit {
	if advByTrigger == nil {
		advByTrigger = map[string][]advCrit{}
		for _, n := range advancement.Default().All {
			for _, name := range n.Adv.Order {
				c := n.Adv.Criteria[name]
				advByTrigger[c.Trigger] = append(advByTrigger[c.Trigger], advCrit{n.Adv, name, c.Conditions})
			}
		}
	}
	return advByTrigger
}

// trigger は CriterionTrigger.trigger の共通部: この種類の未達成の基準のうち match が通ったものを達成させる。
func (s *Server) trigger(p *Player, trig string, match func(cond map[string]any) bool) {
	if p.adv == nil {
		return
	}
	for _, c := range advIndex()[trig] {
		pr := p.adv.GetOrStart(c.adv)
		if pr.IsDone() || pr.Done(c.name) {
			continue
		}
		if match == nil || match(c.cond) {
			p.adv.Award(c.adv, c.name)
		}
	}
}

// triggerRecipeUnlocked は RecipeUnlockedTrigger。
func (s *Server) triggerRecipeUnlocked(p *Player, recipe string) {
	s.trigger(p, "minecraft:recipe_unlocked", func(cond map[string]any) bool {
		r, _ := cond["recipes"].(string)
		return r == recipe
	})
}

// --- inventory_changed ---

type invSlot struct{ id, n int32 }

func (s *Server) checkInventoryChanged(p *Player) {
	cur := make([]invSlot, len(p.inv))
	for i, st := range p.inv {
		cur[i] = invSlot{st.id, st.n}
		if st.empty() {
			cur[i] = invSlot{}
		}
	}
	if p.advSig == nil {
		p.advSig = cur
		s.fireInventoryChanged(p, cur, nil)
		return
	}
	var changed []int
	for i := range cur {
		if cur[i] != p.advSig[i] {
			changed = append(changed, i)
		}
	}
	p.advSig = cur
	if len(changed) > 0 {
		s.fireInventoryChanged(p, cur, changed)
	}
}

// fireInventoryChanged は InventoryChangeTrigger.matches:条件の items が 1 つなら変わったスタック、
// 複数なら持ち物全体で(各条件を満たすスタックがあるか)調べる。slots 条件のあるものは未対応。
func (s *Server) fireInventoryChanged(p *Player, cur []invSlot, changed []int) {
	s.trigger(p, "minecraft:inventory_changed", func(cond map[string]any) bool {
		for k := range cond {
			if k != "items" && k != "player" {
				return false
			}
		}
		items, _ := cond["items"].([]any)
		if len(items) == 0 {
			return changed != nil || true
		}
		if len(items) == 1 {
			for _, i := range changed {
				if cur[i].n > 0 && itemPredicate(items[0], cur[i]) {
					return true
				}
			}
			if changed == nil { // 参加直後の全体確認
				for _, st := range cur {
					if st.n > 0 && itemPredicate(items[0], st) {
						return true
					}
				}
			}
			return false
		}
		left := append([]any(nil), items...)
		for _, st := range cur {
			if st.n == 0 {
				continue
			}
			var rest []any
			for _, pr := range left {
				if !itemPredicate(pr, st) {
					rest = append(rest, pr)
				}
			}
			left = rest
			if len(left) == 0 {
				return true
			}
		}
		return false
	})
}

// itemPredicate は ItemPredicate の items と count(components・predicates のあるものは満たさないとして false)。
func itemPredicate(pr any, st invSlot) bool {
	m, _ := pr.(map[string]any)
	for k := range m {
		if k != "items" && k != "count" {
			return false
		}
	}
	if v, ok := m["items"]; ok {
		match := false
		test := func(name string) {
			if strings.HasPrefix(name, "#") {
				if item.InTag(name[1:], st.id) {
					match = true
				}
			} else if item.ID(name) == st.id && st.id != 0 {
				match = true
			}
		}
		switch x := v.(type) {
		case string:
			test(x)
		case []any:
			for _, e := range x {
				if n, ok := e.(string); ok {
					test(n)
				}
			}
		}
		if !match {
			return false
		}
	}
	if v, ok := m["count"]; ok {
		switch x := v.(type) {
		case float64:
			return float64(st.n) == x
		case map[string]any:
			if mn, ok := x["min"].(float64); ok && float64(st.n) < mn {
				return false
			}
			if mx, ok := x["max"].(float64); ok && float64(st.n) > mx {
				return false
			}
		}
	}
	return true
}

var _ = time.Now
