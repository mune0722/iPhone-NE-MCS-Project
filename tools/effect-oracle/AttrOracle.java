import net.minecraft.SharedConstants;
import net.minecraft.server.Bootstrap;
import net.minecraft.core.registries.BuiltInRegistries;
import net.minecraft.world.entity.EntityType;
import net.minecraft.world.entity.ai.attributes.*;

public class AttrOracle {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    AttributeSupplier sup = net.minecraft.world.entity.player.Player.createAttributes().build();
    BuiltInRegistries.ATTRIBUTE.listElements().forEach(h -> {
      if (sup.hasAttribute(h)) out.println(h.getRegisteredName() + " " + BuiltInRegistries.ATTRIBUTE.getId(h.value()) + " " + sup.getBaseValue(h) + " sync=" + h.value().isClientSyncable());
    });
  }
}
