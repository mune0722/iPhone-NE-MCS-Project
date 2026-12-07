package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
)

// スコアボードとスポーン地点とタグの保存。
// scoreboard.dat はバニラの ScoreboardSaveData.Packed と同じ形(Objectives / PlayerScores / DisplaySlots / Teams)。
// スポーン地点はバニラでは level.dat の spawn だが、level.dat を書かないので data/minecraft/ne_world_spawn.dat に持つ。

func msgOf(v any) command.Msg {
	m, _ := v.(map[string]any)
	return m
}

func strOf(d map[string]any, k string) string { s, _ := d[k].(string); return s }
func byteOf(d map[string]any, k string, def bool) bool {
	if v, ok := d[k].(int8); ok {
		return v != 0
	}
	return def
}

func (s *Server) loadScoreboard() {
	if s.cfg.WorldDir == "" {
		return
	}
	d := readDat(dataPath(s.cfg.WorldDir, "scoreboard"))
	if d == nil {
		return
	}
	sb := s.sb
	for _, v := range listOf(d["Objectives"]) {
		o, _ := v.(map[string]any)
		if o == nil {
			continue
		}
		ob := &command.Objective{Name: strOf(o, "Name"), Criteria: strOf(o, "CriteriaName"), RenderType: strOf(o, "RenderType"),
			AutoUpdate: byteOf(o, "display_auto_update", false), DisplayName: msgOf(o["DisplayName"]), NumberFmt: msgOf(o["format"])}
		if ob.RenderType == "" {
			ob.RenderType = "integer"
		}
		sb.AddObjective(ob)
	}
	for _, v := range listOf(d["PlayerScores"]) {
		e, _ := v.(map[string]any)
		if e == nil {
			continue
		}
		name, obj := strOf(e, "Name"), strOf(e, "Objective")
		if sb.Objectives[obj] == nil {
			continue
		}
		val, _ := e["Score"].(int32)
		sb.Set(name, obj, val)
		sc := sb.Scores[name][obj]
		sc.Locked = byteOf(e, "Locked", true)
		sc.Display = msgOf(e["display"])
		sc.NumberFmt = msgOf(e["number_format"])
	}
	for _, v := range listOf(d["Teams"]) {
		e, _ := v.(map[string]any)
		if e == nil {
			continue
		}
		t := &command.Team{Name: strOf(e, "Name"), DisplayName: msgOf(e["DisplayName"]), Color: strOf(e, "TeamColor"),
			FriendlyFire: byteOf(e, "AllowFriendlyFire", true), SeeInvisibles: byteOf(e, "SeeFriendlyInvisibles", true),
			Prefix: msgOf(e["MemberNamePrefix"]), Suffix: msgOf(e["MemberNameSuffix"]),
			NametagVis: strOf(e, "NameTagVisibility"), DeathMsgVis: strOf(e, "DeathMessageVisibility"), Collision: strOf(e, "CollisionRule")}
		if t.Color == "" {
			t.Color = "reset"
		}
		sb.AddTeam(t)
		for _, p := range listOf(e["Players"]) {
			if n, ok := p.(string); ok {
				sb.JoinTeam(n, t.Name)
			}
		}
	}
	if slots, ok := d["DisplaySlots"].(map[string]any); ok {
		for k, v := range slots {
			if n, ok := v.(string); ok && sb.Objectives[n] != nil {
				sb.Slots[k] = n
			}
		}
	}
	sb.Dirty = false
}

func listOf(v any) []any { l, _ := v.([]any); return l }

func (s *Server) saveScoreboard() {
	if s.cfg.WorldDir == "" || !s.sb.Dirty {
		return
	}
	sb := s.sb
	objs := []any{}
	for _, o := range sb.ObjectiveList() {
		m := map[string]any{"Name": o.Name, "CriteriaName": o.Criteria, "RenderType": o.RenderType, "display_auto_update": boolByte(o.AutoUpdate)}
		if o.DisplayName != nil {
			m["DisplayName"] = map[string]any(o.DisplayName)
		} else {
			m["DisplayName"] = map[string]any{"text": o.Name}
		}
		if o.NumberFmt != nil {
			m["format"] = map[string]any(o.NumberFmt)
		}
		objs = append(objs, m)
	}
	scores := []any{}
	for _, h := range sb.Holders() {
		for _, o := range sb.ObjectiveList() {
			sc := sb.Scores[h][o.Name]
			if sc == nil {
				continue
			}
			m := map[string]any{"Name": h, "Objective": o.Name, "Score": sc.Value, "Locked": boolByte(sc.Locked)}
			if sc.Display != nil {
				m["display"] = map[string]any(sc.Display)
			}
			if sc.NumberFmt != nil {
				m["number_format"] = map[string]any(sc.NumberFmt)
			}
			scores = append(scores, m)
		}
	}
	teams := []any{}
	for _, t := range sb.TeamList() {
		m := map[string]any{"Name": t.Name, "TeamColor": t.Color, "AllowFriendlyFire": boolByte(t.FriendlyFire),
			"SeeFriendlyInvisibles": boolByte(t.SeeInvisibles), "NameTagVisibility": t.NametagVis,
			"DeathMessageVisibility": t.DeathMsgVis, "CollisionRule": t.Collision}
		if t.DisplayName != nil {
			m["DisplayName"] = map[string]any(t.DisplayName)
		} else {
			m["DisplayName"] = map[string]any{"text": t.Name}
		}
		if t.Prefix != nil {
			m["MemberNamePrefix"] = map[string]any(t.Prefix)
		}
		if t.Suffix != nil {
			m["MemberNameSuffix"] = map[string]any(t.Suffix)
		}
		ps := []any{}
		for _, p := range t.MembersInOrder() {
			ps = append(ps, p)
		}
		m["Players"] = ps
		teams = append(teams, m)
	}
	slots := map[string]any{}
	for k, v := range sb.Slots {
		slots[k] = v
	}
	data := map[string]any{"Objectives": objs, "PlayerScores": scores, "Teams": teams, "DisplaySlots": slots}
	if err := writeDat(dataPath(s.cfg.WorldDir, "scoreboard"), data); err != nil {
		s.Logs.Err("スコアボードの保存に失敗: %v", err)
		return
	}
	sb.Dirty = false
}

func (s *Server) loadSpawn() {
	if s.cfg.WorldDir == "" {
		return
	}
	d := readDat(dataPath(s.cfg.WorldDir, "ne_world_spawn"))
	if d == nil {
		return
	}
	pos, _ := d["pos"].([]int32)
	if len(pos) != 3 {
		return
	}
	yaw, _ := d["yaw"].(float32)
	pitch, _ := d["pitch"].(float32)
	s.spawn = &worldSpawn{int(pos[0]), int(pos[1]), int(pos[2]), yaw, pitch}
}

func (s *Server) saveSpawn() {
	if s.cfg.WorldDir == "" || s.spawn == nil {
		return
	}
	sp := s.spawn
	if err := writeDat(dataPath(s.cfg.WorldDir, "ne_world_spawn"), map[string]any{
		"dimension": "minecraft:overworld", "pos": []int32{int32(sp.x), int32(sp.y), int32(sp.z)}, "yaw": sp.yaw, "pitch": sp.pitch}); err != nil {
		s.Logs.Err("スポーン地点の保存に失敗: %v", err)
	}
}

// saveWorldExtras は保存するコマンド関連のデータをまとめて書く。
func (s *Server) saveWorldExtras() {
	s.saveRules()
	s.saveScoreboard()
	s.saveSpawn()
	s.saveBorder()
	s.saveForced()
	s.saveTimers()
}

// scheduled_events.dat は TimerQueue.Packed(events のリスト)。
func (s *Server) saveTimers() {
	if s.cfg.WorldDir == "" {
		return
	}
	if err := writeDat(dataPath(s.cfg.WorldDir, "scheduled_events"), map[string]any{"events": command.Timers.Pack()}); err != nil {
		s.Logs.Err("予約された関数の保存に失敗: %v", err)
	}
}

func (s *Server) loadTimers() {
	d := readDat(dataPath(s.cfg.WorldDir, "scheduled_events"))
	l, _ := d["events"].([]any)
	command.Timers.Unpack(l)
}
