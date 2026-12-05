"""検証用のブロックパレットと性質テーブル。

ブロックID → 性質 の変換もNPU上でやる(one-hot × 1x1畳み込み = 表引き)。
ここで定義した表がそのままモデルの重みになる。
"""

# (ID, 名前, 不透明度, 発光, 固体, 水が流れ込める(=空気), 種別フラグ)
AIR = 0
STONE = 1
DIRT = 2
GRASS = 3
GLASS = 4
LEAVES = 5
TORCH = 6
GLOWSTONE = 7
REDSTONE_BLOCK = 8
REDSTONE_DUST = 9
REDSTONE_LAMP = 10
WHEAT = 11
FARMLAND = 12
WATER_SOURCE = 13

NAMES = [
    "air", "stone", "dirt", "grass", "glass", "leaves", "torch", "glowstone",
    "redstone_block", "redstone_dust", "redstone_lamp", "wheat", "farmland",
    "water_source",
]
NUM_BLOCKS = len(NAMES)

# 性質の並び(モデル内の出力チャンネル順)
PROPS = [
    "opacity",   # 光の減衰(0〜15)
    "emission",  # 発光(0〜15)。点灯ランプは動的に+15
    "solid",     # 固体(歩けない・水を支える)
    "flowable",  # 水が流れ込める(空気だけ)
    "is_rsblock",
    "is_dust",
    "is_lamp",
    "is_wheat",
    "is_water_src",
]
NUM_PROPS = len(PROPS)

_T = {
    #                opa  emi sol flow
    AIR:            (0,   0,  0,  1),
    STONE:          (15,  0,  1,  0),
    DIRT:           (15,  0,  1,  0),
    GRASS:          (15,  0,  1,  0),
    GLASS:          (0,   0,  1,  0),
    LEAVES:         (1,   0,  1,  0),
    TORCH:          (0,  14,  0,  0),
    GLOWSTONE:      (15, 15,  1,  0),
    REDSTONE_BLOCK: (15,  0,  1,  0),
    REDSTONE_DUST:  (0,   0,  0,  0),
    REDSTONE_LAMP:  (15,  0,  1,  0),
    WHEAT:          (0,   0,  0,  0),
    FARMLAND:       (15,  0,  1,  0),
    WATER_SOURCE:   (1,   0,  0,  0),
}


def table():
    """[NUM_PROPS][NUM_BLOCKS] の性質表を返す。"""
    t = [[0.0] * NUM_BLOCKS for _ in range(NUM_PROPS)]
    for bid in range(NUM_BLOCKS):
        opa, emi, sol, flow = _T[bid]
        t[0][bid] = opa
        t[1][bid] = emi
        t[2][bid] = sol
        t[3][bid] = flow
    t[4][REDSTONE_BLOCK] = 1
    t[5][REDSTONE_DUST] = 1
    t[6][REDSTONE_LAMP] = 1
    t[7][WHEAT] = 1
    t[8][WATER_SOURCE] = 1
    return t
