package proto

// 1.21.4 のパケットID(minecraft-data の protocol.json から)。

// ステータス
const (
	StatusInfo = 0x00
	StatusPing = 0x01
)

// ログイン
const (
	LoginDisconnect = 0x00
	LoginSuccess    = 0x02
	SLoginStart     = 0x00
	SLoginAck       = 0x03
)

// 設定フェーズ
const (
	CfgFinish       = 0x03
	CfgKeepAlive    = 0x04
	CfgFeatureFlags = 0x0C
	CfgKnownPacks   = 0x0E

	SCfgFinish     = 0x03
	SCfgKeepAlive  = 0x04
	SCfgKnownPacks = 0x07
)

// プレイ(サーバー → クライアント)
const (
	PSpawnEntity        = 0x01
	PAckDigging         = 0x05
	PBlockChange        = 0x09
	PChunkBatchDone     = 0x0C
	PChunkBatchStart    = 0x0D
	PKick               = 0x1D
	PGameState          = 0x23
	PKeepAlive          = 0x27
	PMapChunk           = 0x28
	PUpdateLight        = 0x2B
	PLogin              = 0x2C
	PAbilities          = 0x3A
	PPlayerRemove       = 0x3F
	PPlayerInfo         = 0x40
	PPosition           = 0x42
	PEntityDestroy      = 0x47
	PEntityHeadRot      = 0x4D
	PMultiBlockChange   = 0x4E
	PViewPosition       = 0x58
	PSpawnPosition      = 0x5B
	PUpdateHealth       = 0x62
	PUpdateTime         = 0x6B
	PSystemChat         = 0x73
	PEntityTeleport     = 0x77
	PWindowItems        = 0x13
	PSyncEntityPosition = 0x20
)

// プレイ(クライアント → サーバー)
const (
	SPTeleportConfirm = 0x00
	SPChatCommand     = 0x05
	SPChatMessage     = 0x07
	SPKeepAlive       = 0x1A
	SPPosition        = 0x1C
	SPPositionLook    = 0x1D
	SPLook            = 0x1E
	SPFlying          = 0x1F
	SPDig             = 0x27
	SPHeldItem        = 0x33
	SPCreativeSlot    = 0x36
	SPPlace           = 0x3C
)
