"""ANE(Neural Engine)向けの基本演算。

ワールドは [1, Y, Z, X] のテンソル(Yをチャンネルに畳み込む)。
使う演算は slice / concat / max / min / relu / 四則 / abs / 1x1 conv だけに絞る。
(gather、比較演算、動的な形、ループはモデルに入れない)
"""
import torch

DIM_Y, DIM_Z, DIM_X = 1, 2, 3


def _sl(dim, start, stop):
    idx = [slice(None)] * 4
    idx[dim] = slice(start, stop)
    return tuple(idx)


def shift(t, dim, k, fill=0.0):
    """out[i] = t[i - k] (dim方向)。はみ出た所は fill。

    k = +1 → 1つ手前(添字の小さい側)の値が来る。Yなら「下の値」。
    k = -1 → 1つ先の値が来る。Yなら「上の値」。
    形をテンソルから読まない(Core ML 変換で動的な形が混ざらないように)。
    """
    if k == 0:
        return t
    a = abs(k)
    pad = t[_sl(dim, 0, a)] * 0.0 + float(fill)
    if k > 0:
        return torch.cat([pad, t[_sl(dim, None, -a)]], dim=dim)
    return torch.cat([t[_sl(dim, a, None)], pad], dim=dim)


def below(t, fill=0.0):
    """各セルに「1つ下」の値を持ってくる。"""
    return shift(t, DIM_Y, 1, fill)


def above(t, fill=0.0):
    """各セルに「1つ上」の値を持ってくる。"""
    return shift(t, DIM_Y, -1, fill)


def nmax4(t):
    """水平4近傍の最大値。"""
    m = torch.maximum(shift(t, DIM_Z, 1), shift(t, DIM_Z, -1))
    m = torch.maximum(m, shift(t, DIM_X, 1))
    return torch.maximum(m, shift(t, DIM_X, -1))


def nmax6(t):
    """上下左右前後の6近傍の最大値。"""
    m = nmax4(t)
    m = torch.maximum(m, shift(t, DIM_Y, 1))
    return torch.maximum(m, shift(t, DIM_Y, -1))


def nmax_walk(t):
    """歩行移動の12近傍(水平4方向 × 段差 -1/0/+1)の最大値。"""
    m = nmax4(t)
    m = torch.maximum(m, nmax4(shift(t, DIM_Y, 1)))
    return torch.maximum(m, nmax4(shift(t, DIM_Y, -1)))


def clamp01(t):
    return torch.clamp(t, 0.0, 1.0)


def ge_int(t, threshold):
    """整数値テンソル t について (t >= threshold) を 0/1 で返す。比較演算を使わない。"""
    return clamp01(t - (threshold - 1))


def propagate(source, atten, iters=15):
    """減衰付き最大値伝播: L = max(source, 近傍最大 - atten) を iters 回。

    光(ブロックライト・スカイライト)の本体。atten >= 1 なら 15 回で収束する。
    """
    level = source
    for _ in range(iters):
        level = torch.maximum(source, torch.relu(nmax6(level) - atten))
    return level


def suffix_sum_y(t, n, cap=15.0):
    """上から自分までの合計(Y方向の累積和)を、倍々シフトで計算する。cap で頭打ち。"""
    s = t
    step = 1
    while step < n:
        s = torch.clamp(s + shift(s, DIM_Y, -step), max=cap)
        step *= 2
    return s
