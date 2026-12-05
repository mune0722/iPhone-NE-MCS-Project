"""答え合わせ用の「普通の」実装(numpy + BFS + セルごとのループ)。

テンソル版とは書き方を変えてある(キューでの幅優先探索、柱ごとの走査など)。
両方が一致すれば、テンソル版の書き換えが正しいと言える。
"""
from collections import deque

import numpy as np

from . import blocks
from .tick import CROP_GROWTH_K, CROP_MIN_LIGHT, PATH_RANGE

N6 = [(1, 0, 0), (-1, 0, 0), (0, 1, 0), (0, -1, 0), (0, 0, 1), (0, 0, -1)]
N4 = [(0, 1, 0), (0, -1, 0), (0, 0, 1), (0, 0, -1)]
WALK = [(dy, dz, dx) for dy in (-1, 0, 1) for (_, dz, dx) in N4]


def props(block_id):
    t = np.array(blocks.table(), dtype=np.int32)
    ids = block_id.astype(np.int32)
    return {name: t[i][ids] for i, name in enumerate(blocks.PROPS)}


def bfs_levels(src, atten, moves):
    """バケツ式の幅優先: 高いレベルから順に近傍へ (レベル - 減衰) を配る。atten >= 1 前提。"""
    lv = src.astype(np.int32).copy()
    Y, Z, X = lv.shape
    for level in range(int(lv.max()), 0, -1):
        for y, z, x in np.argwhere(lv == level):
            for dy, dz, dx in moves:
                ny, nz, nx = y + dy, z + dz, x + dx
                if 0 <= ny < Y and 0 <= nz < Z and 0 <= nx < X:
                    c = level - atten[ny, nz, nx]
                    if c > lv[ny, nz, nx]:
                        lv[ny, nz, nx] = c
    return lv


def neighbors_any(mask, moves):
    Y, Z, X = mask.shape
    out = np.zeros_like(mask)
    for y, z, x in np.argwhere(mask > 0):
        for dy, dz, dx in moves:
            ny, nz, nx = y + dy, z + dz, x + dx
            if 0 <= ny < Y and 0 <= nz < Z and 0 <= nx < X:
                out[ny, nz, nx] = 1
    return out


def tick(block_id, water, crop_age, rand, players):
    p = props(block_id)
    Y, Z, X = block_id.shape

    # レッドストーン
    dust = p["is_dust"]
    rs_src = 15 * dust * neighbors_any(p["is_rsblock"], N6)
    rs_atten = np.where(dust > 0, 1, 99)
    power = bfs_levels(rs_src, rs_atten, N4) * dust
    lamp_lit = p["is_lamp"] * np.clip(
        neighbors_any((power > 0).astype(np.int32), N6) + neighbors_any(p["is_rsblock"], N6), 0, 1)

    # 水の整理
    w = np.where(p["flowable"] > 0, water.astype(np.int32), 0)
    w = np.where(p["is_water_src"] > 0, 8, w)
    has_water = ((w > 0) & (p["flowable"] > 0)).astype(np.int32)

    # 光
    opa = p["opacity"] + has_water
    atten = np.clip(opa, 1, 15)
    block_light = bfs_levels(p["emission"] + 15 * lamp_lit, atten, N6)
    sky_direct = np.zeros_like(opa)
    for z in range(Z):
        for x in range(X):
            acc = 0
            for y in range(Y - 1, -1, -1):
                acc += opa[y, z, x]
                sky_direct[y, z, x] = max(0, 15 - acc)
    sky_light = bfs_levels(sky_direct, atten, N6)

    # 作物
    light = np.maximum(block_light, sky_light)
    wheat = p["is_wheat"]
    grow = (wheat > 0) & (light >= CROP_MIN_LIGHT) & (rand.astype(np.int32) < CROP_GROWTH_K)
    crop_next = np.where(wheat > 0, np.minimum(crop_age.astype(np.int32) + grow, 7), 0)

    # 水の流れ
    solid = p["solid"]
    water_next = np.zeros_like(w)
    for y, z, x in np.ndindex(Y, Z, X):
        if p["is_water_src"][y, z, x]:
            water_next[y, z, x] = 8
            continue
        if not p["flowable"][y, z, x]:
            continue
        best = 8 if (y + 1 < Y and w[y + 1, z, x] > 0) else 0
        for _, dz, dx in N4:
            nz, nx = z + dz, x + dx
            if 0 <= nz < Z and 0 <= nx < X:
                supported = solid[y - 1, nz, nx] if y > 0 else 1
                if supported:
                    best = max(best, w[y, nz, nx] - 1)
        water_next[y, z, x] = best

    # 経路の距離場(普通のBFS)
    passable = 1 - solid
    walkable = np.zeros_like(solid)
    for y, z, x in np.ndindex(Y, Z, X):
        up = passable[y + 1, z, x] if y + 1 < Y else 1
        down = solid[y - 1, z, x] if y > 0 else 1
        walkable[y, z, x] = passable[y, z, x] * up * down
    dist = np.full((Y, Z, X), -1, dtype=np.int32)
    q = deque()
    for y, z, x in np.argwhere((players > 0) & (walkable > 0)):
        dist[y, z, x] = 0
        q.append((y, z, x))
    while q:
        y, z, x = q.popleft()
        if dist[y, z, x] >= PATH_RANGE - 1:
            continue
        for dy, dz, dx in WALK:
            ny, nz, nx = y + dy, z + dz, x + dx
            if 0 <= ny < Y and 0 <= nz < Z and 0 <= nx < X and walkable[ny, nz, nx] and dist[ny, nz, nx] < 0:
                dist[ny, nz, nx] = dist[y, z, x] + 1
                q.append((ny, nz, nx))
    reach = np.where(dist >= 0, PATH_RANGE - dist, 0)

    return block_light, sky_light, power, lamp_lit, water_next, crop_next, reach
