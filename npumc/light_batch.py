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
  occx/occy/occz : 形による光の遮り(バニラの useShapeForLightOcclusion)。
            occx[セル] = 1 なら、そのセルと「x が +1 のセル」の間は面の形が塞いでいて光が通れない(y, z も同様)。
            向きによらず同じ(行きも帰りも塞ぐ)。値は 0/1。区画の外側のふちの +側は使われない。

出力: blk_out, sky_out(中の 16×16×16 だけが意味を持つ)
"""
import torch

from .ops import DIM_X, DIM_Y, DIM_Z, above, shift

SIZE = 18
ITERS = 16  # 1 回の呼び出しで進める回数(足りなければサーバーが次の tick にもう一度流す)

INPUT_NAMES = ["emit", "atten", "skydown", "blk_in", "sky_in", "occx", "occy", "occz"]
OUTPUT_NAMES = ["blk_out", "sky_out"]


class LightBatchModel(torch.nn.Module):
    def forward(self, emit, atten, skydown, blk_in, sky_in, occx, occy, occz):
        # 通れる(1)/通れない(0)。p = +側のセルとの間、m = -側のセルとの間(-側のセルの p と同じ辺)
        px, py, pz = 1.0 - occx, 1.0 - occy, 1.0 - occz
        mx, my, mz = shift(px, DIM_X, 1), shift(py, DIM_Y, 1), shift(pz, DIM_Z, 1)

        def nmax(t):
            """通れる辺だけを通った 6 近傍の最大値。"""
            m = torch.maximum(shift(t, DIM_X, -1) * px, shift(t, DIM_X, 1) * mx)
            m = torch.maximum(m, torch.maximum(shift(t, DIM_Z, -1) * pz, shift(t, DIM_Z, 1) * mz))
            return torch.maximum(m, torch.maximum(shift(t, DIM_Y, -1) * py, shift(t, DIM_Y, 1) * my))

        # 空の光を減らさず真下へ通せるセル(減衰 0 で、上との辺が塞がれていない)
        down = 15.0 * skydown * py
        blk_src = torch.maximum(emit, blk_in)
        blk = blk_src
        sky = sky_in
        for _ in range(ITERS):
            blk = torch.maximum(blk_src, torch.relu(nmax(blk) - atten))
            # 空の光: 普通の伝播 + 上が 15 で空の光を通すセルなら 15 のまま落ちる
            down15 = down * torch.relu(above(sky) - 14.0)
            sky = torch.maximum(torch.maximum(sky_in, torch.relu(nmax(sky) - atten)), down15)
        return blk, sky
