// バニラ 26.3 の密度関数を RandomState.sampleBlockValueUncached で評価して書き出す。
// 使い方: java -cp "$(cat /tmp/cp.txt):." DensityOracle <seed> <names...>  (名前は registry 名 or router.xxx)
import net.minecraft.SharedConstants;
import net.minecraft.core.HolderLookup;
import net.minecraft.core.registries.Registries;
import net.minecraft.data.registries.VanillaRegistries;
import net.minecraft.resources.Identifier;
import net.minecraft.resources.ResourceKey;
import net.minecraft.server.Bootstrap;
import net.minecraft.world.level.levelgen.*;
import net.minecraft.world.level.levelgen.densityfunction.DensityFunction;
import java.util.*;

public class DensityOracle {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    HolderLookup.Provider lookup = VanillaRegistries.createWorldLookup();
    long seed = Long.parseLong(a[0]);
    String preset = a[1];
    NoiseGeneratorSettings settings = lookup.lookupOrThrow(Registries.NOISE_SETTINGS)
        .getOrThrow(ResourceKey.create(Registries.NOISE_SETTINGS, Identifier.parse(preset))).value();
    RandomState rs = RandomState.create(lookup.lookupOrThrow(Registries.NOISE), seed, settings);
    var dfs = lookup.lookupOrThrow(Registries.DENSITY_FUNCTION);
    Random p = new Random(7);
    int[][] pts = new int[200][];
    for (int i = 0; i < pts.length; i++) {
      int s = i < 100 ? 2000 : 3000000;
      pts[i] = new int[]{p.nextInt(2 * s) - s, p.nextInt(384) - 64, p.nextInt(2 * s) - s};
    }
    for (int k = 2; k < a.length; k++) {
      String name = a[k];
      DensityFunction df;
      if (name.startsWith("router.")) {
        NoiseRouter r = settings.noiseRouter();
        df = switch (name.substring(7)) {
          case "temperature" -> r.temperature(); case "vegetation" -> r.vegetation();
          case "continents" -> r.continents(); case "erosion" -> r.erosion();
          case "depth" -> r.depth(); case "ridges" -> r.ridges();
          case "chunk_surface_level" -> r.chunkSurfaceLevel(); case "final_density" -> r.finalDensity();
          default -> throw new IllegalArgumentException(name);
        };
      } else {
        df = dfs.getOrThrow(ResourceKey.create(Registries.DENSITY_FUNCTION, Identifier.parse(name))).value();
      }
      for (int i = 0; i < pts.length; i++) {
        float v = rs.sampleBlockValueUncached(df, pts[i][0], pts[i][1], pts[i][2]);
        out.println(name + " " + pts[i][0] + " " + pts[i][1] + " " + pts[i][2] + " " + Float.floatToRawIntBits(v));
      }
    }
  }
}
