// バニラ 26.3 のオーバーワールドのバイオーム表(量子化済み long)と、点ごとのバイオームを書き出す。
// java -cp "$(cat /tmp/cp.txt):." BiomeOracle params > biome_params.txt
// java -cp "$(cat /tmp/cp.txt):." BiomeOracle sample <seed> > samples.txt
import net.minecraft.SharedConstants;
import net.minecraft.core.HolderLookup;
import net.minecraft.core.registries.Registries;
import net.minecraft.data.registries.VanillaRegistries;
import net.minecraft.resources.Identifier;
import net.minecraft.resources.ResourceKey;
import net.minecraft.server.Bootstrap;
import net.minecraft.world.level.biome.*;
import net.minecraft.world.level.levelgen.*;
import net.minecraft.world.level.levelgen.densityfunction.SamplerContext;
import java.util.*;

public class BiomeOracle {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    var list = MultiNoiseBiomeSourceParameterList.knownPresets().get(MultiNoiseBiomeSourceParameterList.Preset.OVERWORLD);
    if (a[0].equals("params")) {
      for (var p : list.values()) {
        Climate.ParameterPoint q = p.getFirst();
        StringBuilder sb = new StringBuilder(p.getSecond().identifier().getPath());
        for (Climate.Parameter r : new Climate.Parameter[]{q.temperature(), q.humidity(), q.continentalness(), q.erosion(), q.depth(), q.weirdness()})
          sb.append(' ').append(r.min()).append(' ').append(r.max());
        sb.append(' ').append(q.offset());
        out.println(sb);
      }
      return;
    }
    long seed = Long.parseLong(a[1]);
    HolderLookup.Provider lookup = VanillaRegistries.createWorldLookup();
    NoiseGeneratorSettings settings = lookup.lookupOrThrow(Registries.NOISE_SETTINGS)
        .getOrThrow(ResourceKey.create(Registries.NOISE_SETTINGS, Identifier.parse("minecraft:overworld"))).value();
    RandomState rs = RandomState.create(lookup.lookupOrThrow(Registries.NOISE), seed, settings);
    Climate.Sampler cs = rs.createClimateSampler(SamplerContext.EMPTY_UNCACHED);
    Random p = new Random(99);
    for (int i = 0; i < 3000; i++) {
      int s = i < 1500 ? 1000 : 200000;
      int qx = p.nextInt(2 * s) - s, qy = p.nextInt(96) - 16, qz = p.nextInt(2 * s) - s;
      Climate.TargetPoint t = cs.sample(qx, qy, qz);
      out.println(qx + " " + qy + " " + qz + " " + list.findValue(t).identifier().getPath());
    }
  }
}
