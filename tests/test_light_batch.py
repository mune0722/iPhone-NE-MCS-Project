"""NE 用の光のモデル(PyTorch)が、Go の CPU 版と同じ結果になるか。

    python -m tests.test_light_batch
fixture は server/internal/lightnet の TestWriteFixture で作ったもの(B=4)。
"""
import sys

import numpy as np
import torch

from npumc.light_batch import LightBatchModel, SIZE

B = 4


def main():
    raw = np.fromfile("server/internal/lightnet/fixture.bin", dtype=np.uint8)
    n = B * SIZE ** 3
    ins = [raw[k * n:(k + 1) * n].reshape(B, SIZE, SIZE, SIZE) for k in range(5)]
    want = [raw[(5 + k) * n:(6 + k) * n].reshape(B, SIZE, SIZE, SIZE) for k in range(2)]
    model = LightBatchModel().eval()
    ok = True
    for dtype in (torch.float32, torch.float16):
        with torch.no_grad():
            got = model.to(dtype)(*[torch.tensor(a, dtype=dtype) for a in ins])
        for name, g, w in zip(["blk", "sky"], got, want):
            bad = int((g.float().round().numpy().astype(np.uint8) != w).sum())
            print(f"{dtype} {name}: 不一致 {bad}")
            ok &= bad == 0
    print("一致" if ok else "不一致あり")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
