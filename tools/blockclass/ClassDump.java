import net.minecraft.SharedConstants;
import net.minecraft.core.registries.BuiltInRegistries;
import net.minecraft.server.Bootstrap;
public class ClassDump {
  public static void main(String[] a) {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    for (var b : BuiltInRegistries.BLOCK) {
      StringBuilder sb = new StringBuilder("CLS " + BuiltInRegistries.BLOCK.getKey(b).getPath() + " ");
      Class<?> c = b.getClass();
      while (c != null && c != Object.class) { sb.append(c.getSimpleName()).append(':'); c = c.getSuperclass(); }
      out.println(sb);
      out.println("INS " + BuiltInRegistries.BLOCK.getKey(b).getPath() + " " + b.defaultBlockState().instrument().name());
    }
  }
}
