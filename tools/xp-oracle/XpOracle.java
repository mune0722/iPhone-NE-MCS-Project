import net.minecraft.SharedConstants;
import net.minecraft.server.Bootstrap;
import net.minecraft.core.registries.BuiltInRegistries;
import net.minecraft.world.level.block.Block;
import java.lang.reflect.Field;

public class XpOracle {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    for (Block b : BuiltInRegistries.BLOCK) {
      for (Class<?> c = b.getClass(); c != null && c != Block.class; c = c.getSuperclass()) {
        for (Field f : c.getDeclaredFields()) {
          if (f.getType().getName().endsWith("IntProvider") && !java.lang.reflect.Modifier.isStatic(f.getModifiers())) {
            f.setAccessible(true);
            out.println(BuiltInRegistries.BLOCK.getKey(b) + " " + c.getSimpleName() + "." + f.getName() + " " + f.get(b));
          }
        }
      }
    }
  }
}
