"""TickModel を Core ML(.mlpackage)に変換する。Mac 不要(Windows/Linux で動く)。

    python -m tools.export_coreml            # 既定 Y=64, Z=48, X=48
    python -m tools.export_coreml 64 32 32   # サイズ指定
"""
import collections
import sys
from pathlib import Path

import numpy as np
import torch
import coremltools as ct

from npumc.tick import INPUT_NAMES, OUTPUT_NAMES, TickModel


def main():
    y, z, x = (int(v) for v in sys.argv[1:4]) if len(sys.argv) >= 4 else (64, 48, 48)
    shape = (1, y, z, x)
    model = TickModel((y, z, x)).eval()
    example = tuple(torch.zeros(shape) for _ in INPUT_NAMES)
    traced = torch.jit.trace(model, example)

    mlmodel = ct.convert(
        traced,
        inputs=[ct.TensorType(name=n, shape=shape, dtype=np.float16) for n in INPUT_NAMES],
        outputs=[ct.TensorType(name=n, dtype=np.float16) for n in OUTPUT_NAMES],
        convert_to="mlprogram",
        compute_precision=ct.precision.FLOAT16,
        compute_units=ct.ComputeUnit.CPU_AND_NE,
        minimum_deployment_target=ct.target.iOS16,
    )
    mlmodel.short_description = f"NPU Minecraft tick {y}x{z}x{x}"

    out = Path("build") / f"Tick_{y}x{z}x{x}.mlpackage"
    out.parent.mkdir(exist_ok=True)
    mlmodel.save(str(out))

    # どんな演算が入ったか(ANE で動きにくい演算が混ざっていないかの目安)
    ops = collections.Counter(op.op_type for op in mlmodel._mil_program.functions["main"].operations)
    print(f"保存: {out}")
    print(f"演算の数: {sum(ops.values())}")
    for k, v in ops.most_common():
        print(f"  {k}: {v}")


if __name__ == "__main__":
    main()
