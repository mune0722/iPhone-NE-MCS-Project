package proto

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"

// 26.3 のパケット番号(公式の packets.json から起動時に引く)。
var (
	cb = func(phase, name string) int32 { return vanilla.Packet(phase, "clientbound", name) }
	sb = func(phase, name string) int32 { return vanilla.Packet(phase, "serverbound", name) }
)

// ステータス
var (
	StatusInfo = cb("status", "status_response")
	StatusPing = cb("status", "pong_response")
)

// ログイン
var (
	LoginDisconnect = cb("login", "login_disconnect")
	LoginSuccess    = cb("login", "login_finished")
	SLoginStart     = sb("login", "hello")
	SLoginAck       = sb("login", "login_acknowledged")
)

// 設定フェーズ
var (
	CfgFinish     = cb("configuration", "finish_configuration")
	CfgKnownPacks = cb("configuration", "select_known_packs")

	SCfgFinish     = sb("configuration", "finish_configuration")
	SCfgKeepAlive  = sb("configuration", "keep_alive")
	SCfgKnownPacks = sb("configuration", "select_known_packs")
)

// プレイ(サーバー → クライアント)
var (
	PSpawnEntity      = cb("play", "add_entity")
	PDisguisedChat    = cb("play", "disguised_chat")
	PEntityEvent      = cb("play", "entity_event")
	PAckDigging       = cb("play", "block_changed_ack")
	PBlockChange      = cb("play", "block_update")
	PChunkBatchDone   = cb("play", "chunk_batch_finished")
	PChunkBatchStart  = cb("play", "chunk_batch_start")
	PKick             = cb("play", "disconnect")
	PGameState        = cb("play", "game_event")
	PKeepAlive        = cb("play", "keep_alive")
	PMapChunk         = cb("play", "level_chunk_with_light")
	PUpdateLight      = cb("play", "light_update")
	PLogin            = cb("play", "login")
	PAbilities        = cb("play", "player_abilities")
	PPlayerRemove     = cb("play", "player_info_remove")
	PPlayerInfo       = cb("play", "player_info_update")
	PPosition         = cb("play", "player_position")
	PEntityDestroy    = cb("play", "remove_entities")
	PEntityHeadRot    = cb("play", "rotate_head")
	PMultiBlockChange = cb("play", "section_blocks_update")
	PViewPosition     = cb("play", "set_chunk_cache_center")
	PForgetChunk      = cb("play", "forget_level_chunk")
	PSpawnPosition    = cb("play", "set_default_spawn_position")
	PSystemChat       = cb("play", "system_chat")
	PBossEvent        = cb("play", "boss_event")
	PEntityTeleport   = cb("play", "teleport_entity")
	PWindowItems      = cb("play", "container_set_content")
	PUpdateHealth     = cb("play", "set_health")
	PHeldSlot         = cb("play", "set_held_slot")
)

// プレイ(クライアント → サーバー)
var (
	SPTeleportConfirm = sb("play", "accept_teleportation")
	SPChatCommand     = sb("play", "chat_command")
	SPChatMessage     = sb("play", "chat")
	SPKeepAlive       = sb("play", "keep_alive")
	SPPosition        = sb("play", "move_player_pos")
	SPPositionLook    = sb("play", "move_player_pos_rot")
	SPLook            = sb("play", "move_player_rot")
	SPInput           = sb("play", "player_input")
	SPFlying          = sb("play", "move_player_status_only")
	SPDig             = sb("play", "player_action")
	SPHeldItem        = sb("play", "set_carried_item")
	SPCreativeSlot    = sb("play", "set_creative_mode_slot")
	SPPlace           = sb("play", "use_item_on")
)
