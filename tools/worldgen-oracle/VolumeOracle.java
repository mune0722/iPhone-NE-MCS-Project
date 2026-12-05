// バニラ 26.3 の final_density をチャンク単位の sampleVolume(実際の地形生成と同じ経路)で評価し、
// 一部の列を書き出す。java -cp "$(cat /tmp/cp.txt):." VolumeOracle <seed> <関数名|router.final_density> <cx> <cz> ...
import net.minecraft.SharedConstants;
import net.minecraft.core.HolderLookup;
import net.minecraft.core.registries.Registries;
import net.minecraft.data.registries.VanillaRegistries;
import net.minecraft.resources.Identifier;
import net.minecraft.resources.ResourceKey;
import net.minecraft.server.Bootstrap;
import net.minecraft.util.context.ContextMap;
import net.minecraft.world.level.levelgen.*;
import net.minecraft.world.level.levelgen.densityfunction.*;

public class VolumeOracle {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    HolderLookup.Provider lookup = VanillaRegistries.createWorldLookup();
    long seed = Long.parseLong(a[0]);
    NoiseGeneratorSettings settings = lookup.lookupOrThrow(Registries.NOISE_SETTINGS)
        .getOrThrow(ResourceKey.create(Registries.NOISE_SETTINGS, Identifier.parse("minecraft:overworld"))).value();
    RandomState rs = RandomState.create(lookup.lookupOrThrow(Registries.NOISE), seed, settings);
    int[] cols = {0, 3, 8, 15};
    String fname = a[1];
    var dfs = lookup.lookupOrThrow(Registries.DENSITY_FUNCTION);
    DensityFunction df = fname.equals("router.final_density") ? settings.noiseRouter().finalDensity()
        : dfs.getOrThrow(ResourceKey.create(Registries.DENSITY_FUNCTION, Identifier.parse(fname))).value();
    for (int k = 2; k + 1 < a.length; k += 2) {
      int cx = Integer.parseInt(a[k]), cz = Integer.parseInt(a[k + 1]);
      SamplerContext ctx = SamplerContext.builder().setUserFields(ContextMap.builder().build())
          .useBufferArena(DensityBufferArena.GLOBAL).enableCaches().build();
      DensitySamplerSet set = rs.samplersWithContext(ctx);
      DensityVolume vol = new DensityVolume(16, settings.noiseSettings().height(), 16, cx * 16, settings.noiseSettings().minY(), cz * 16);
      try (ScopedDensityBuffer buf = set.get(df).sampleVolume(vol)) {
        for (int x : cols) for (int z : cols) for (int y = 0; y < vol.sizeY(); y++) {
          float v = buf.get(vol.indexUnchecked(x, y, z));
          out.println(vol.blockX(x) + " " + vol.blockY(y) + " " + vol.blockZ(z) + " " + Float.floatToRawIntBits(v));
        }
      }
    }
  }
}
