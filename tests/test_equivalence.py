"""テンソル版(NPU用)と普通の実装が完全一致するかを確かめる。

    python -m tests.test_equivalence
"""
import sys
import time

import numpy as np
import torch

from npumc import reference, worldgen
from npumc.tick import OUTPUT_NAMES, TickModel


def to_t(a, dtype):
    return torch.tensor(np.asarray(a), dtype=dtype).unsqueeze(0)


def run_model(model, world, dtype=torch.float32):
    m = model.to(dtype)
    with torch.no_grad():
        outs = m(*[to_t(a, dtype) for a in world])
    return [o.squeeze(0).float().numpy() for o in outs]


def compare(name, got, want):
    ok = True
    for oname, g, w in zip(OUTPUT_NAMES, got, want):
        diff = np.argwhere(np.round(g).astype(np.int32) != np.asarray(w, dtype=np.int32))
        if len(diff):
            ok = False
            y, z, x = diff[0]
            print(f"  NG {name}/{oname}: {len(diff)}セル不一致 例 (y={y},z={z},x={x}) "
                  f"テンソル={g[y, z, x]} 参照={w[y, z, x]}")
    return ok


def main():
    cases = []
    for seed in range(3):
        cases.append((f"natural{seed}", worldgen.natural((32, 24, 24), seed)))
        cases.append((f"chaos{seed}", worldgen.chaos((24, 16, 16), seed)))
    cases.append(("natural-full", worldgen.natural((64, 48, 48), 99)))

    all_ok = True
    for name, world in cases:
        model = TickModel(world[0].shape)
        t0 = time.time()
        want = reference.tick(*world)
        t1 = time.time()
        got32 = run_model(model, world, torch.float32)
        t2 = time.time()
        ok = compare(name + "[fp32]", got32, want)
        try:
            got16 = run_model(model, world, torch.float16)
            ok = compare(name + "[fp16]", got16, want) and ok
            fp16 = "fp16も一致" if ok else ""
        except RuntimeError as e:  # CPUがfp16の演算に対応していない場合
            fp16 = f"fp16は未検証({e.__class__.__name__})"
        all_ok &= ok
        lit = int((want[3] > 0).sum())
        print(f"{'OK' if ok else 'NG'} {name} shape={world[0].shape} 参照{t1 - t0:.2f}s "
              f"テンソル{t2 - t1:.3f}s 点灯ランプ{lit} {fp16}")
    print("全部一致" if all_ok else "不一致あり")
    return 0 if all_ok else 1


if __name__ == "__main__":
    sys.exit(main())
