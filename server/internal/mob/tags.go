package mob

import "strings"

// inTag はタグに入っているか。name は "minecraft:" 付きでも付かなくてもよい。
func inTag(kind, tag, name string) bool {
	name = strings.TrimPrefix(name, "minecraft:")
	return tagData[kind][tag][name]
}

func isFence(b string) bool     { return inTag("block", "fences", b) }
func isFenceGate(b string) bool { return inTag("block", "fence_gates", b) }
func isWall(b string) bool      { return inTag("block", "walls", b) }
func isDoor(b string) bool      { return inTag("block", "doors", b) }
func isTrapdoor(b string) bool  { return inTag("block", "trapdoors", b) }
func isClimbable(b string) bool { return inTag("block", "climbable", b) }
func isLeaves(b string) bool    { return inTag("block", "leaves", b) }
func isRail(b string) bool      { return inTag("block", "rails", b) }
func isFireBlock(b string) bool { return inTag("block", "fire", b) }
func isCampfire(b string) bool  { return inTag("block", "campfires", b) }

// DamageIs はダメージの種類のタグ(is_fire など)。
func damageIs(tag, typ string) bool { return inTag("damage_type", tag, typ) }

// DamageIs は damageIs の公開版(サーバー側のダメージ計算が使う)。
func DamageIs(tag, typ string) bool { return inTag("damage_type", tag, typ) }

// ItemIn はアイテムのタグ(sheep_food など)。
func ItemIn(tag, item string) bool { return inTag("item", tag, item) }
