import net.minecraft.SharedConstants;
import net.minecraft.server.Bootstrap;
import net.minecraft.network.syncher.*;
import java.lang.reflect.*;

public class EdOracle {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    for (Field f : EntityDataSerializers.class.getFields()) {
      if (Modifier.isStatic(f.getModifiers()) && f.get(null) instanceof EntityDataSerializer<?> s)
        out.println("ser " + f.getName() + " " + EntityDataSerializers.getSerializedId(s));
    }
    for (String cn : new String[]{"net.minecraft.world.entity.Entity","net.minecraft.world.entity.LivingEntity","net.minecraft.world.entity.Avatar","net.minecraft.world.entity.player.Player"}) {
      for (Field f : Class.forName(cn).getDeclaredFields()) {
        if (Modifier.isStatic(f.getModifiers()) && f.getType() == EntityDataAccessor.class) {
          f.setAccessible(true);
          out.println(cn.substring(cn.lastIndexOf('.')+1) + " " + f.getName() + " " + ((EntityDataAccessor<?>) f.get(null)).id());
        }
      }
    }
  }
}
