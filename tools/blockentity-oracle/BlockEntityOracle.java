import net.minecraft.SharedConstants;
import net.minecraft.server.Bootstrap;
import net.minecraft.core.registries.BuiltInRegistries;
import net.minecraft.world.level.block.Block;
import net.minecraft.world.level.block.entity.BlockEntityType;

public class BlockEntityOracle {
  public static void main(String[] a) {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    for (BlockEntityType<?> t : BuiltInRegistries.BLOCK_ENTITY_TYPE) {
      String tn = BuiltInRegistries.BLOCK_ENTITY_TYPE.getKey(t).toString();
      for (Block b : BuiltInRegistries.BLOCK) {
        if (t.isValid(b.defaultBlockState())) out.println(BuiltInRegistries.BLOCK.getKey(b) + " " + tn);
      }
    }
  }
}
