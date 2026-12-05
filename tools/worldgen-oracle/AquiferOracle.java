// バニラ 26.3 の NoiseBasedChunkGenerator.doFill 相当(Beardifier なし・Blender.empty())を直接呼び、
// チャンクの全ブロックの状態(A=空気 S=石 W=水 L=溶岩。流体で shouldScheduleFluidUpdate なら小文字)を書き出す。
// java -cp "$(cat /tmp/cp.txt):." AquiferOracle <seed> <cx> <cz> [<cx> <cz> ...]
// 出力: "# cx cz" の後に、z=0..15, x=0..15 の順で 1 列 384 文字(y=-64 から 319 へ)。
import java.lang.reflect.Method;
import net.minecraft.SharedConstants;
import net.minecraft.core.HolderLookup;
import net.minecraft.core.registries.Registries;
import net.minecraft.data.registries.VanillaRegistries;
import net.minecraft.resources.Identifier;
import net.minecraft.resources.ResourceKey;
import net.minecraft.server.Bootstrap;
import net.minecraft.world.level.block.Blocks;
import net.minecraft.world.level.block.state.BlockState;
import net.minecraft.world.level.levelgen.*;
import net.minecraft.world.level.levelgen.blending.Blender;
import net.minecraft.world.level.levelgen.densityfunction.*;

public class AquiferOracle {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    HolderLookup.Provider lookup = VanillaRegistries.createWorldLookup();
    long seed = Long.parseLong(a[0]);
    NoiseGeneratorSettings settings = lookup.lookupOrThrow(Registries.NOISE_SETTINGS)
        .getOrThrow(ResourceKey.create(Registries.NOISE_SETTINGS, Identifier.parse("minecraft:overworld"))).value();
    RandomState rs = RandomState.create(lookup.lookupOrThrow(Registries.NOISE), seed, settings);
    Method m = NoiseBasedChunkGenerator.class.getDeclaredMethod("createFluidPicker", NoiseGeneratorSettings.class);
    m.setAccessible(true);
    Aquifer.FluidPicker picker = (Aquifer.FluidPicker) m.invoke(null, settings);
    int minY = settings.noiseSettings().minY(), height = settings.noiseSettings().height();
    out.println("# MIN_Y=" + net.minecraft.world.level.dimension.DimensionType.MIN_Y
        + " WAY_BELOW_MIN_Y=" + net.minecraft.world.level.dimension.DimensionType.WAY_BELOW_MIN_Y);
    for (int k = 1; k + 1 < a.length; k += 2) {
      int cx = Integer.parseInt(a[k]), cz = Integer.parseInt(a[k + 1]);
      DensityVolume vol = new DensityVolume(16, height, 16, cx * 16, minY, cz * 16);
      char[][] col = new char[256][height];
      try (NoiseChunk nc = new NoiseChunk(rs, Beardifier.EMPTY, settings, picker, Blender.empty(), vol)) {
        Aquifer aq = nc.aquifer();
        DensitySampler.Bound fd = nc.cachingSamplers().get(settings.noiseRouter().finalDensity());
        try (ScopedDensityBuffer buf = fd.sampleVolume(vol)) {
          for (int z = 0; z < vol.sizeZ(); z++) {
            int bz = vol.blockZ(z);
            for (int x = 0; x < vol.sizeX(); x++) {
              int bx = vol.blockX(x);
              for (int y = vol.sizeY() - 1; y >= 0; y--) {
                int by = vol.blockY(y);
                float d = buf.get(vol.indexUnchecked(x, y, z));
                BlockState s = aq.computeSubstance(bx, by, bz, (double) d);
                if (s == null) s = settings.defaultBlock();
                char c = s.is(Blocks.AIR) ? 'A' : s.is(Blocks.WATER) ? 'W' : s.is(Blocks.LAVA) ? 'L' : s.equals(settings.defaultBlock()) ? 'S' : '?';
                if (aq.shouldScheduleFluidUpdate() && !s.getFluidState().isEmpty()) c = Character.toLowerCase(c);
                col[z * 16 + x][y] = c;
              }
            }
          }
        }
      }
      out.println("# " + cx + " " + cz);
      for (int i = 0; i < 256; i++) out.println(new String(col[i]));
    }
  }
}
