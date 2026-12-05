"""区画バッチ方式の光の計算(NE 用)。

1 区画 = 16×16×16 に、周り 1 ブロックのふち(隣の区画の今の光)を付けた 18×18×18。
これを B 個まとめて 1 回で計算する。今の光の値から出発して ITERS 回だけ増やす(値は減らない)。
今の値が本当の値以下(光を消すときはサーバー側でリセットする)なら、変化がなくなるまで繰り返すと本当の値に収束する。

入力(すべて [B, 18, 18, 18]、[バッチ, y, z, x]、値は 0〜15 の整数):
  emit    : ブロックの発光
  atten   : 光の減り方 = max(1, バニラの lightDampening)
  skydown : 空の光をそのまま下に通すブロックなら 1(バニラの propagatesSkylightDown)
  blk_in  : ブロックの光の今の値(ふちは隣の区画の値)
  sky_in  : 空の光の今の値(ふちは隣の区画の値、ワールドの上は 15)

出力: blk_out, sky_out(中の 16×16×16 だけが意味を持つ)
"""
import torch

from .ops import DIM_Y, above, nmax6

SIZE = 18
ITERS = 16  # 1 回の呼び出しで進める回数(足りなければサーバーが次の tick にもう一度流す)

INPUT_NAMES = ["emit", "atten", "skydown", "blk_in", "sky_in"]
OUTPUT_NAMES = ["blk_out", "sky_out"]


class LightBatchModel(torch.nn.Module):
    def forward(self, emit, atten, skydown, blk_in, sky_in):
        blk_src = torch.maximum(emit, blk_in)
        blk = blk_src
        sky = sky_in
        for _ in range(ITERS):
            blk = torch.maximum(blk_src, torch.relu(nmax6(blk) - atten))
            # 空の光: 普通の伝播 + 上が 15 で空の光を通すブロックなら 15 のまま落ちる
            down15 = 15.0 * skydown * torch.relu(above(sky) - 14.0)
            sky = torch.maximum(torch.maximum(sky_in, torch.relu(nmax6(sky) - atten)), down15)
        return blk, sky
