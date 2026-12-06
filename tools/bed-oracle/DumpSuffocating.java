// 全ブロック状態の BlockState.isSuffocating(EmptyBlockGetter, ZERO)(Player.freeAt が使う)を、連続する番号の範囲にして書き出す。
// 既定の述語が使うタグ(#causes_suffocation)は BoundTags で結び付けてから、バニラの述語をそのまま呼ぶ。
// javac -cp "$CP" BoundTags.java DumpSuffocating.java
// java -cp "$CP:." DumpSuffocating <data/minecraft/tags/block> | grep -E '^[0-9]+ [0-9]+$' > ranges.txt  (各行 "開始 終了")
import net.minecraft.SharedConstants;
import net.minecraft.core.BlockPos;
import net.minecraft.server.Bootstrap;
import net.minecraft.world.level.EmptyBlockGetter;
import net.minecraft.world.level.block.Block;
import net.minecraft.world.level.block.state.BlockState;

public class DumpSuffocating {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    BoundTags.bind(a[0]);
    int start = -1, id = 0;
    for (BlockState st : Block.BLOCK_STATE_REGISTRY) {
      boolean s = st.isSuffocating(EmptyBlockGetter.INSTANCE, BlockPos.ZERO);
      if (s && start < 0) start = id;
      if (!s && start >= 0) { out.println(start + " " + (id - 1)); start = -1; }
      id++;
    }
    if (start >= 0) out.println(start + " " + (id - 1));
  }
}
