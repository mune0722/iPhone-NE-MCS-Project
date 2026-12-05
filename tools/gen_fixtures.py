"""Go の CPU エンジン用の答え合わせデータを作る(参照実装の出力)。

    python -m tools.gen_fixtures

形式: Y, Z, X (各 uint16 LE) → 入力5面 → 出力7面 (すべて uint8, [y][z][x] 順)
"""
import struct
from pathlib import Path

import numpy as np

from npumc import reference, worldgen

OUT = Path("server/internal/engine/testdata")


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    cases = {
        "natural.bin": worldgen.natural((64, 48, 48), 7),
        "chaos.bin": worldgen.chaos((24, 16, 16), 3),
    }
    for name, world in cases.items():
        outs = reference.tick(*world)
        y, z, x = world[0].shape
        with open(OUT / name, "wb") as f:
            f.write(struct.pack("<HHH", y, z, x))
            for a in list(world) + list(outs):
                f.write(np.asarray(a, dtype=np.uint8).tobytes())
        print(name, (y, z, x))


if __name__ == "__main__":
    main()
