"""ワールドの1tickを丸ごと1つのモデルにしたもの(NPUで1回呼ぶだけで全部進む)。

入力(すべて [1, Y, Z, X]、値は整数を float で表現):
  block_id   : ブロックID(blocks.py のパレット)
  water      : 水の強さ 0〜8(8=水源/落下中、7〜1=流れ、0=なし)
  crop_age   : 小麦の成長段階 0〜7
  rand       : 乱数 0〜255(CPU側で生成。ランダムティック用)
  players    : プレイヤーの足元位置 0/1

出力(同じ形):
  block_light, sky_light : 光レベル 0〜15
  redstone               : レッドストーンダストの信号 0〜15
  lamp_lit               : ランプ点灯 0/1
  water_next             : 次のtickの水
  crop_next              : 次のtickの小麦
  path_reach             : プレイヤーへの近さ(PATH_RANGE - 距離)。モブはこれが増える方へ進む

入出力はすべて 0〜255 の整数(アプリとは uint8 でやり取りする)。fp16 でも誤差は出ない。
"""
import torch
import torch.nn.functional as F

from . import blocks
from .ops import (above, below, clamp01, ge_int, nmax4, nmax6, nmax_walk,
                  propagate, suffix_sum_y)

LIGHT_ITERS = 15
REDSTONE_ITERS = 15
PATH_RANGE = 32           # 経路の距離場を何ブロック先まで広げるか
CROP_GROWTH_K = 16        # rand(0〜255) がこれ未満なら1段成長(確率 16/256)
CROP_MIN_LIGHT = 9

OUTPUT_NAMES = ["block_light", "sky_light", "redstone", "lamp_lit",
                "water_next", "crop_next", "path_reach"]
INPUT_NAMES = ["block_id", "water", "crop_age", "rand", "players"]


class TickModel(torch.nn.Module):
    def __init__(self, shape, path_range=PATH_RANGE):
        """shape: ワールドの大きさ (Y, Z, X)。Core ML に渡す形は固定にする。"""
        super().__init__()
        self.shape = tuple(int(v) for v in shape)
        self.height = self.shape[0]
        self.path_range = path_range
        k = torch.arange(blocks.NUM_BLOCKS, dtype=torch.float32)
        self.register_buffer("kvec", k.reshape(1, -1, 1, 1))
        t = torch.tensor(blocks.table(), dtype=torch.float32)
        self.register_buffer("table", t.reshape(blocks.NUM_PROPS, blocks.NUM_BLOCKS, 1, 1))

    # ブロックID → 性質(表引きを one-hot × 1x1畳み込みで)
    def lookup(self, block_id):
        # [1, Y, Z, X] → [1, 1, Y*Z, X] にして 1x1畳み込みで表引き、また戻す
        idf = torch.flatten(block_id, 1, 2).unsqueeze(1)
        onehot = torch.relu(1.0 - torch.abs(idf - self.kvec))
        props = F.conv2d(onehot, self.table)
        return [props[:, i:i + 1].reshape(1, *self.shape) for i in range(blocks.NUM_PROPS)]

    def forward(self, block_id, water, crop_age, rand, players):
        (opacity, emission, solid, flowable, is_rsblock, is_dust, is_lamp,
         is_wheat, is_water_src) = self.lookup(block_id)

        # --- レッドストーン(ダストの信号伝播とランプ点灯) ---
        rs_src = 15.0 * is_dust * nmax6(is_rsblock)
        power = rs_src
        for _ in range(REDSTONE_ITERS):
            power = torch.maximum(rs_src, torch.relu(nmax4(power) - 1.0)) * is_dust
        powered = clamp01(power)
        lamp_lit = is_lamp * clamp01(nmax6(powered) + nmax6(is_rsblock))

        # --- 水の状態をきれいにする(空気以外の場所の水は無視、水源は8) ---
        w = torch.maximum(water * flowable, 8.0 * is_water_src)
        has_water = clamp01(w) * flowable

        # --- 光 ---
        opa = opacity + has_water                    # 水の中は減衰+1
        atten = torch.clamp(opa, 1.0, 15.0)
        block_light = propagate(emission + 15.0 * lamp_lit, atten, LIGHT_ITERS)
        sky_direct = torch.relu(15.0 - suffix_sum_y(opa, self.height))
        sky_light = propagate(sky_direct, atten, LIGHT_ITERS)

        # --- 作物(ランダムティック) ---
        light = torch.maximum(block_light, sky_light)
        grow = is_wheat * ge_int(light, CROP_MIN_LIGHT) * clamp01(CROP_GROWTH_K - rand)
        crop_next = torch.clamp(crop_age + grow, max=7.0) * is_wheat

        # --- 水の流れ(1tick分) ---
        support = below(solid, fill=1.0)             # 真下が固体なら横に広がれる
        falling = 8.0 * clamp01(above(w))
        spread = torch.relu(nmax4(w * support) - 1.0)
        water_next = 8.0 * is_water_src + flowable * torch.maximum(falling, spread)

        # --- 経路探索用の距離場 ---
        passable = 1.0 - solid
        walkable = passable * above(passable, fill=1.0) * below(solid, fill=1.0)
        r = float(self.path_range)
        target = r * players * walkable
        reach = target
        for _ in range(self.path_range):
            reach = torch.maximum(target, torch.relu(nmax_walk(reach) - 1.0)) * walkable

        return block_light, sky_light, power, lamp_lit, water_next, crop_next, reach
