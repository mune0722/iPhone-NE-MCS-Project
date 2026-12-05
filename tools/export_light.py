"""区画バッチ方式の光のモデルを Core ML に変換する。

    python -m tools.export_light [B]     # 既定 B=32
"""
import collections
import sys
from pathlib import Path

import numpy as np
import torch
import coremltools as ct

from npumc.light_batch import INPUT_NAMES, OUTPUT_NAMES, SIZE, LightBatchModel


def main():
    b = int(sys.argv[1]) if len(sys.argv) > 1 else 32
    shape = (b, SIZE, SIZE, SIZE)
    traced = torch.jit.trace(LightBatchModel().eval(), tuple(torch.zeros(shape) for _ in INPUT_NAMES))
    m = ct.convert(
        traced,
        inputs=[ct.TensorType(name=n, shape=shape, dtype=np.float16) for n in INPUT_NAMES],
        outputs=[ct.TensorType(name=n, dtype=np.float16) for n in OUTPUT_NAMES],
        convert_to="mlprogram",
        compute_precision=ct.precision.FLOAT16,
        compute_units=ct.ComputeUnit.CPU_AND_NE,
        minimum_deployment_target=ct.target.iOS16,
    )
    m.short_description = f"NE light batch B={b}"
    out = Path("build") / "Light.mlpackage"
    out.parent.mkdir(exist_ok=True)
    m.save(str(out))
    ops = collections.Counter(op.op_type for op in m._mil_program.functions["main"].operations)
    print(f"保存: {out}  演算 {sum(ops.values())} 個: " + ", ".join(f"{k} {v}" for k, v in ops.most_common(8)))


if __name__ == "__main__":
    main()
