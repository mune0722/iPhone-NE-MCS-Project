"""テスト用のワールド生成。"""
import numpy as np

from . import blocks as B


def natural(shape, seed=0):
    """地形・洞窟・松明・レッドストーン回路・畑・水・プレイヤーがあるそれっぽいワールド。"""
    Y, Z, X = shape
    rng = np.random.default_rng(seed)
    ids = np.zeros(shape, dtype=np.int32)

    # 地形(なめらかな高さマップ)
    zz, xx = np.meshgrid(np.arange(Z), np.arange(X), indexing="ij")
    h = (Y * 0.45 + 3 * np.sin(zz / 5 + rng.uniform(0, 6)) + 3 * np.cos(xx / 7 + rng.uniform(0, 6))
         + rng.integers(-1, 2, size=(Z, X))).astype(int)
    for z in range(Z):
        for x in range(X):
            top = int(np.clip(h[z, x], 2, Y - 8))
            ids[:top - 3, z, x] = B.STONE
            ids[top - 3:top - 1, z, x] = B.DIRT
            ids[top - 1, z, x] = B.GRASS
    surface = h.clip(2, Y - 8)

    # 洞窟(球で掘る)+ 中にグロウストーン
    for _ in range(6):
        cy, cz, cx = rng.integers(3, Y // 2), rng.integers(0, Z), rng.integers(0, X)
        r = rng.integers(2, 5)
        yy, z3, x3 = np.ogrid[:Y, :Z, :X]
        ids[(yy - cy) ** 2 + (z3 - cz) ** 2 + (x3 - cx) ** 2 <= r * r] = B.AIR
        ids[cy, cz, cx] = B.GLOWSTONE

    def on_ground(z, x):
        return surface[z, x]

    # 木(葉っぱ)とガラスの小屋っぽいもの
    for _ in range(4):
        z, x = rng.integers(2, Z - 2), rng.integers(2, X - 2)
        y = on_ground(z, x)
        ids[y + 2:y + 5, z - 1:z + 2, x - 1:x + 2] = B.LEAVES
    for _ in range(2):
        z, x = rng.integers(2, Z - 4), rng.integers(2, X - 4)
        y = on_ground(z, x)
        ids[y:y + 3, z:z + 3, x] = B.GLASS

    # 松明
    for _ in range(10):
        z, x = rng.integers(0, Z), rng.integers(0, X)
        ids[on_ground(z, x), z, x] = B.TORCH

    # レッドストーン回路: ブロック → ダストの線 → ランプ
    for _ in range(3):
        z = rng.integers(1, Z - 1)
        x0 = rng.integers(0, X // 2)
        length = rng.integers(5, 20)
        y = int(surface[z, x0:x0 + length + 2].max())
        ids[y - 1, z, x0:x0 + length + 2] = B.STONE
        ids[y, z, x0] = B.REDSTONE_BLOCK
        ids[y, z, x0 + 1:x0 + 1 + length] = B.REDSTONE_DUST
        if x0 + 1 + length < X:
            ids[y, z, x0 + 1 + length] = B.REDSTONE_LAMP

    # 畑
    crop_age = np.zeros(shape, dtype=np.int32)
    for _ in range(3):
        z, x = rng.integers(0, Z - 3), rng.integers(0, X - 3)
        y = on_ground(z, x)
        ids[y - 1, z:z + 3, x:x + 3] = B.FARMLAND
        ids[y, z:z + 3, x:x + 3] = B.WHEAT
        crop_age[y, z:z + 3, x:x + 3] = rng.integers(0, 8, size=(3, 3))
    crop_age[ids != B.WHEAT] = 0

    # 水源と、すでに流れている途中の水
    water = np.zeros(shape, dtype=np.int32)
    for _ in range(3):
        z, x = rng.integers(0, Z), rng.integers(0, X)
        ids[on_ground(z, x) + rng.integers(0, 4), z, x] = B.WATER_SOURCE
    air = ids == B.AIR
    water[air & (rng.random(shape) < 0.01)] = rng.integers(1, 8)
    water[ids == B.WATER_SOURCE] = 8

    # プレイヤー
    players = np.zeros(shape, dtype=np.int32)
    for _ in range(2):
        z, x = rng.integers(0, Z), rng.integers(0, X)
        y = on_ground(z, x)
        if ids[y, z, x] == B.AIR:
            players[y, z, x] = 1

    rand = rng.integers(0, 1024, size=shape)
    return ids, water, crop_age, rand, players


def chaos(shape, seed=0):
    """全部ランダム。変な配置でも一致するかを見る。"""
    rng = np.random.default_rng(seed)
    p = np.array([40, 15, 5, 5, 5, 5, 3, 2, 2, 6, 3, 4, 3, 2], dtype=float)
    ids = rng.choice(B.NUM_BLOCKS, size=shape, p=p / p.sum())
    water = rng.integers(0, 9, size=shape) * (rng.random(shape) < 0.1)
    crop_age = rng.integers(0, 8, size=shape)
    rand = rng.integers(0, 1024, size=shape)
    players = (rng.random(shape) < 0.01).astype(np.int32)
    return ids, water, crop_age, rand, players
