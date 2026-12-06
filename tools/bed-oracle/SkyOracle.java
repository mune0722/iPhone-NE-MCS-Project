// バニラ 26.3 の skyDarken(Level.updateSkyBrightness)を、実際の EnvironmentAttributeSystem(オーバーワールドの
// 次元タイプの属性・タイムライン・天気レイヤー)で計算して書き出す。
// java -cp "$(cat /tmp/cp.txt):." SkyOracle < 入力
// 入力: 1 行に "時計の ticks 雨の強さ 雷の強さ"。出力: "ticks rain thunder sky_light_level(float) skyDarken isBright isDark"。
import net.minecraft.SharedConstants;
import net.minecraft.core.Holder;
import net.minecraft.core.HolderLookup;
import net.minecraft.core.registries.Registries;
import net.minecraft.data.registries.VanillaRegistries;
import net.minecraft.resources.Identifier;
import net.minecraft.resources.ResourceKey;
import net.minecraft.server.Bootstrap;
import net.minecraft.world.attribute.*;
import net.minecraft.world.clock.*;
import net.minecraft.world.level.dimension.DimensionType;
import net.minecraft.world.timeline.Timeline;
import java.util.Scanner;

public class SkyOracle {
  static long ticks;
  static float rain, thunder;

  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    HolderLookup.Provider lookup = VanillaRegistries.createWorldLookup();
    DimensionType dim = lookup.lookupOrThrow(Registries.DIMENSION_TYPE)
        .getOrThrow(ResourceKey.create(Registries.DIMENSION_TYPE, Identifier.parse("minecraft:overworld"))).value();
    ClockManager cm = h -> new ClockInstance() {
      public long totalTicks() { return ticks; }
      public float partialTick() { return 0; }
      public float rate() { return 1; }
      public boolean isPaused() { return false; }
    };
    EnvironmentAttributeSystem.Builder b = EnvironmentAttributeSystem.builder();
    b.addConstantLayer(dim.attributes());
    for (String n : new String[]{"day", "moon", "early_game", "villager_schedule"}) { // #minecraft:in_overworld の中身
      b.addTimelineLayer(lookup.lookupOrThrow(Registries.TIMELINE).getOrThrow(ResourceKey.create(Registries.TIMELINE, Identifier.parse("minecraft:" + n))), cm);
    }
    WeatherAttributes.addBuiltinLayers(b, new WeatherAttributes.WeatherAccess() {
      public float rainLevel() { return rain; }
      public float thunderLevel() { return thunder; }
    });
    EnvironmentAttributeSystem sys = b.build();
    Scanner sc = new Scanner(System.in);
    while (sc.hasNextLine()) {
      String l = sc.nextLine().trim();
      if (l.isEmpty()) continue;
      String[] p = l.split("\\s+");
      ticks = Long.parseLong(p[0]);
      rain = Float.parseFloat(p[1]);
      thunder = Float.parseFloat(p[2]);
      sys.invalidateTickCache();
      float v = sys.getDimensionValue(EnvironmentAttributes.SKY_LIGHT_LEVEL);
      int dark = (int) (15.0f - v);
      out.println(ticks + " " + p[1] + " " + p[2] + " " + Float.floatToIntBits(v) + " " + v + " " + dark + " " + (dark < 4) + " " + !(dark < 4));
    }
  }
}
