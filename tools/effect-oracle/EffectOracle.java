import net.minecraft.SharedConstants;
import net.minecraft.server.Bootstrap;
import net.minecraft.core.registries.BuiltInRegistries;
import net.minecraft.world.effect.MobEffect;

public class EffectOracle {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    for (MobEffect e : BuiltInRegistries.MOB_EFFECT) {
      StringBuilder sb = new StringBuilder();
      sb.append(BuiltInRegistries.MOB_EFFECT.getKey(e)).append(' ').append(BuiltInRegistries.MOB_EFFECT.getId(e)).append(' ').append(e.getClass().getSimpleName()).append(' ').append(e.getCategory()).append(' ').append(e.isInstantaneous());
      for (int amp = 0; amp < 2; amp++) {
        final int am = amp;
        e.createModifiers(amp, (attr, mod) -> sb.append(" | amp").append(am).append(' ').append(attr.getRegisteredName()).append(' ').append(mod.id()).append(' ').append(mod.amount()).append(' ').append(mod.operation().name()));
      }
      out.println(sb);
    }
  }
}
