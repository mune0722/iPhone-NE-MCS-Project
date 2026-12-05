// バニラ 26.3 の carvers 段階(NoiseBasedChunkGenerator.generateCarvers)を ProtoChunk に対して実際に通す。
// NoiseChunk → doFill → buildSurface → generateCarvers(周囲 8 チャンクの洞窟・峡谷を CarvingMask に集め applyCarvingMask)を
// 実行し、全ブロックの状態を書き出す(SurfaceOracle と同じ形式)。加えて CarvingMask そのもの(M 行)と統計(I 行)も書く。
// java -cp "$(cat /tmp/cp.txt):." CarveOracle <seed> <cx> <cz> [<cx> <cz> ...]
// 出力: "# cx cz" の後に "P <番号> <状態名>"、続いて z=0..15, x=0..15 の順で 1 列 384 個(y=-64 から 319 へ)の番号、
//       "S <x> <y> <z>"(流体の更新予約)、"M <x> <z> <y0>:<y1> ..."(彫りの印のある列と y の区間、x,z の順)、
//       "I <印の数> <印の最大 y> <彫って水になった数> <彫って溶岩になった数>"。
import java.lang.reflect.Method;
import java.util.*;
import net.minecraft.SharedConstants;
import net.minecraft.core.BlockPos;
import net.minecraft.core.Holder;
import net.minecraft.core.HolderLookup;
import net.minecraft.core.IdMapper;
import net.minecraft.core.registries.BuiltInRegistries;
import net.minecraft.core.registries.Registries;
import net.minecraft.data.registries.VanillaRegistries;
import net.minecraft.resources.Identifier;
import net.minecraft.resources.ResourceKey;
import net.minecraft.server.Bootstrap;
import net.minecraft.world.level.ChunkPos;
import net.minecraft.world.level.LevelHeightAccessor;
import net.minecraft.world.level.biome.*;
import net.minecraft.world.level.block.Block;
import net.minecraft.world.level.block.Blocks;
import net.minecraft.world.level.block.state.BlockState;
import net.minecraft.world.level.block.state.properties.Property;
import net.minecraft.world.level.chunk.*;
import net.minecraft.world.level.levelgen.*;
import net.minecraft.world.level.levelgen.blending.Blender;
import net.minecraft.world.level.levelgen.densityfunction.*;
import net.minecraft.world.level.levelgen.material.rule.MaterialRule;

public class CarveOracle {
  static String name(BlockState s) {
    StringBuilder sb = new StringBuilder(BuiltInRegistries.BLOCK.getKey(s.getBlock()).toString());
    List<String> ps = new ArrayList<>();
    for (Property<?> p : s.getProperties()) ps.add(p.getName() + "=" + s.getValue(p).toString().toLowerCase());
    Collections.sort(ps);
    if (!ps.isEmpty()) sb.append('[').append(String.join(",", ps)).append(']');
    return sb.toString();
  }

  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    // Bootstrap だけではブロックのタグが未バインド(BlockState.is(tag) が常に false)なので、carve が使う UNCARVABLE を実データ
    // (data/minecraft/tags/block/uncarvable.json: bedrock だけ)のとおりに結ぶ。
    Method bindT = Holder.Reference.class.getDeclaredMethod("bindTags", java.util.Collection.class);
    bindT.setAccessible(true);
    bindT.invoke(Blocks.BEDROCK.builtInRegistryHolder(), List.of(net.minecraft.tags.BlockTags.UNCARVABLE));
    HolderLookup.Provider lookup = VanillaRegistries.createWorldLookup();
    long seed = Long.parseLong(a[0]);
    Holder<NoiseGeneratorSettings> settingsHolder = lookup.lookupOrThrow(Registries.NOISE_SETTINGS)
        .getOrThrow(ResourceKey.create(Registries.NOISE_SETTINGS, Identifier.parse("minecraft:overworld")));
    NoiseGeneratorSettings settings = settingsHolder.value();
    RandomState rs = RandomState.create(lookup.lookupOrThrow(Registries.NOISE), seed, settings);
    var biomeLookup = lookup.lookupOrThrow(Registries.BIOME);
    Holder<Biome> plains = biomeLookup.getOrThrow(Biomes.PLAINS);

    var list = MultiNoiseBiomeSourceParameterList.knownPresets().get(MultiNoiseBiomeSourceParameterList.Preset.OVERWORLD);
    Climate.Sampler cs = rs.createClimateSampler(SamplerContext.EMPTY_UNCACHED);
    // バニラのバイオームは BIOMES 段階でチャンクごとに(区画 下→上、各区画 x→y→z の順で)ノイズから引いて保存され、
    // 地表はその保存値を読む。RTree の「直前の葉」は同点の勝敗に効くので、チャンクごとに新しいスレッド(= 直前の葉が空)で
    // 引き、保存値として覚える。
    Map<Long, Holder<Biome>[]> stored = new HashMap<>();
    BiomeResolver resolver = (x, y, z) -> {
      long key = ((long) (x >> 2) << 32) ^ ((z >> 2) & 0xffffffffL);
      Holder<Biome>[] arr = stored.get(key);
      if (arr == null) {
        @SuppressWarnings("unchecked") Holder<Biome>[] res = (Holder<Biome>[]) new Holder[24 * 64];
        int qx0 = (x >> 2) * 4, qz0 = (z >> 2) * 4;
        Thread th = new Thread(() -> {
          for (int si = 0; si < 24; si++) {
            int qy0 = -16 + si * 4;
            for (int qx = 0; qx < 4; qx++) for (int qy = 0; qy < 4; qy++) for (int qz = 0; qz < 4; qz++)
              res[si * 64 + (qy << 4 | qz << 2 | qx)] = biomeLookup.getOrThrow(list.findValue(cs.sample(qx0 + qx, qy0 + qy, qz0 + qz)));
          }
        });
        th.start();
        try { th.join(); } catch (InterruptedException e) { throw new RuntimeException(e); }
        stored.put(key, res);
        arr = res;
      }
      int qy = Math.max(-16, Math.min(79, y)) + 16;
      return arr[(qy >> 2) * 64 + ((qy & 3) << 4 | (z & 3) << 2 | (x & 3))];
    };
    BiomeManager bm = new BiomeManager(resolver, BiomeManager.obfuscateSeed(seed));

    IdMapper<Holder<Biome>> biomeIds = new IdMapper<>();
    biomeIds.add(plains);
    PalettedContainerFactory factory = new PalettedContainerFactory(
        Strategy.createForBlockStates(Block.BLOCK_STATE_REGISTRY), Blocks.AIR.defaultBlockState(), null,
        Strategy.createForBiomes(biomeIds), plains, null);
    LevelHeightAccessor lha = LevelHeightAccessor.create(settings.noiseSettings().minY(), settings.noiseSettings().height());

    var plRef = lookup.lookupOrThrow(Registries.MULTI_NOISE_BIOME_SOURCE_PARAMETER_LIST)
        .getOrThrow(MultiNoiseBiomeSourceParameterLists.OVERWORLD);
    NoiseBasedChunkGenerator gen = new NoiseBasedChunkGenerator(MultiNoiseBiomeSource.createFromPreset(plRef), settingsHolder);
    Method genCarvers = NoiseBasedChunkGenerator.class.getDeclaredMethod("generateCarvers",
        ChunkAccess.class, Blender.class, NoiseChunk.class, RandomState.class, BiomeManager.class,
        net.minecraft.server.level.WorldGenRegion.class, MaterialRule.class);
    genCarvers.setAccessible(true);
    var carverList = new ArrayList<net.minecraft.world.level.levelgen.carver.WorldCarver>();
    for (var h : biomeLookup.getOrThrow(Biomes.PLAINS).value().getGenerationSettings().getCarvers()) carverList.add(h.value());
    Method fp = NoiseBasedChunkGenerator.class.getDeclaredMethod("createFluidPicker", NoiseGeneratorSettings.class);
    fp.setAccessible(true);
    Aquifer.FluidPicker picker = (Aquifer.FluidPicker) fp.invoke(null, settings);
    Method doFill = NoiseBasedChunkGenerator.class.getDeclaredMethod("doFill", NoiseChunk.class, ChunkAccess.class);
    doFill.setAccessible(true);
    Method buildSurface = NoiseBasedChunkGenerator.class.getDeclaredMethod("buildSurface",
        ChunkAccess.class, NoiseChunk.class, RandomState.class, BiomeManager.class, Set.class, MaterialRule.class);
    buildSurface.setAccessible(true);
    int minY = settings.noiseSettings().minY(), height = settings.noiseSettings().height();

    for (int k = 1; k + 1 < a.length; k += 2) {
      int cx = Integer.parseInt(a[k]), cz = Integer.parseInt(a[k + 1]);
      String maskText; String maskInfo; net.minecraft.world.level.block.state.BlockState[] pre;
      ProtoChunk chunk = new ProtoChunk(new ChunkPos(cx, cz), UpgradeData.EMPTY, lha, factory, null);
      DensityVolume vol = new DensityVolume(16, height, 16, cx * 16, minY, cz * 16);
      try (NoiseChunk nc = new NoiseChunk(rs, Beardifier.EMPTY, settings, picker, Blender.empty(), vol)) {
        doFill.invoke(gen, nc, chunk);
        buildSurface.invoke(gen, chunk, nc, rs, bm, null, settings.materialRule().value());
        // 印そのもの(generateCarvers の前半と同じ手順を、本物の WorldCarver で別に走らせる)
        var wctx = new WorldGenerationContext(gen, lha);
        var wr = new WorldgenRandom(new LegacyRandomSource(0L));
        var mask = new CarvingMask(wctx.getMinGenY() + 1, wctx.getMinGenY() + wctx.getGenDepth() - 1 - 7);
        for (int dx = -8; dx <= 8; dx++) for (int dz = -8; dz <= 8; dz++) {
          ChunkPos src = new ChunkPos(cx + dx, cz + dz);
          int ci = 0;
          for (var cv : carverList) {
            wr.setLargeFeatureSeed(seed + ci, src.x(), src.z());
            if (cv.isStartChunk(wr)) cv.carve(wctx, wr, chunk.getPos(), src, mask);
            ci++;
          }
        }
        StringBuilder mrows = new StringBuilder();
        int[] mcount = {0}, mmax = {-9999};
        String[] rows = new String[256];
        mask.visit((mx, mz, y0, y1) -> {
          int kk = mx * 16 + mz;
          rows[kk] = (rows[kk] == null ? "" : rows[kk] + " ") + y0 + ":" + y1;
          mcount[0] += y1 - y0 + 1; mmax[0] = Math.max(mmax[0], y1);
        });
        for (int mx = 0; mx < 16; mx++) for (int mz = 0; mz < 16; mz++)
          if (rows[mx * 16 + mz] != null) mrows.append("M ").append(mx).append(' ').append(mz).append(' ').append(rows[mx * 16 + mz]).append('\n');
        maskText = mrows.toString();
        maskInfo = mcount[0] + " " + (mmax[0] == -9999 ? -9999 : mmax[0]);
        pre = new net.minecraft.world.level.block.state.BlockState[16 * 16 * height];
        for (int z = 0; z < 16; z++) for (int x = 0; x < 16; x++) for (int y = 0; y < height; y++)
          pre[(z * 16 + x) * height + y] = chunk.getBlockState(new BlockPos(cx * 16 + x, minY + y, cz * 16 + z));
        genCarvers.invoke(gen, chunk, Blender.empty(), nc, rs, bm, null, settings.materialRule().value());
      }
      Map<String, Integer> palette = new LinkedHashMap<>();
      StringBuilder body = new StringBuilder();
      BlockPos.MutableBlockPos p = new BlockPos.MutableBlockPos();
      for (int z = 0; z < 16; z++) for (int x = 0; x < 16; x++) {
        for (int y = 0; y < height; y++) {
          p.set(cx * 16 + x, minY + y, cz * 16 + z);
          String n = name(chunk.getBlockState(p));
          Integer id = palette.get(n);
          if (id == null) { id = palette.size(); palette.put(n, id); }
          body.append(id).append(y + 1 < height ? " " : "");
        }
        body.append('\n');
      }
      out.println("# " + cx + " " + cz);
      for (var e : palette.entrySet()) out.println("P " + e.getValue() + " " + e.getKey());
      out.print(body);
      int water = 0, lava = 0;
      for (int z = 0; z < 16; z++) for (int x = 0; x < 16; x++) for (int y = 0; y < height; y++) {
        var b = chunk.getBlockState(p.set(cx * 16 + x, minY + y, cz * 16 + z));
        var pb = pre[(z * 16 + x) * height + y];
        if (b != pb) { if (b.is(Blocks.WATER)) water++; else if (b.is(Blocks.LAVA)) lava++; }
      }
      out.print(maskText);
      out.println("I " + maskInfo + " " + water + " " + lava);
      var pp = chunk.getPostProcessing();
      for (int si = 0; si < pp.length; si++) {
        if (pp[si] == null) continue;
        int sy = lha.getMinSectionY() + si;
        List<Integer> xs = new ArrayList<>();
        for (short s : pp[si]) {
          int px = s & 15, py = (s >> 4) & 15, pz = (s >> 8) & 15;
          xs.add(((sy * 16 + py) + 1024) * 65536 + pz * 256 + px * 16 + 0); // 並べ替え用
          out.println("S " + px + " " + (sy * 16 + py) + " " + pz);
        }
      }
    }
  }
}
