import net.minecraft.SharedConstants;
import net.minecraft.server.Bootstrap;
import net.minecraft.core.BlockPos;
import net.minecraft.world.level.BlockGetter;
import net.minecraft.world.level.block.Block;
import net.minecraft.world.level.block.state.BlockState;
import net.minecraft.world.level.pathfinder.WalkNodeEvaluator;
import net.minecraft.world.level.pathfinder.PathType;
import net.minecraft.world.level.pathfinder.PathComputationType;
import java.lang.reflect.*;

public class PathDump {
  public static void main(String[] a) throws Exception {
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    final BlockState[] cur = new BlockState[1];
    BlockGetter g = (BlockGetter) Proxy.newProxyInstance(PathDump.class.getClassLoader(), new Class<?>[]{BlockGetter.class}, (p, m, args) -> {
      if (m.getName().equals("getBlockState")) return cur[0];
      if (m.getName().equals("getFluidState")) return cur[0].getFluidState();
      if (m.getName().equals("getMinY")) return -64;
      if (m.getName().equals("getHeight")) return 384;
      if (m.getName().equals("hashCode")) return 1;
      if (m.getName().equals("equals")) return false;
      if (m.getName().equals("toString")) return "g";
      return null; });
    Method mm = WalkNodeEvaluator.class.getDeclaredMethod("getPathTypeFromState", BlockGetter.class, BlockPos.class);
    mm.setAccessible(true);
    int n = Block.BLOCK_STATE_REGISTRY.size();
    int last = -1; PathType lastT = null; boolean lastP = false;
    for (int i = 0; i < n; i++) {
      BlockState s = Block.BLOCK_STATE_REGISTRY.byId(i);
      cur[0] = s;
      PathType t = (PathType) mm.invoke(null, g, BlockPos.ZERO);
      boolean pf = s.isPathfindable(PathComputationType.LAND);
      if (pf != lastP) { System.out.println("P " + i + " " + (pf ? 1 : 0)); lastP = pf; }
      if (t != lastT) { System.out.println("R " + i + " " + t.name()); lastT = t; }
    }
    System.out.println("N " + n);
  }
}
