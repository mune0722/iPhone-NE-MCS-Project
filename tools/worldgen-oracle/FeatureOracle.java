// バニラ 26.3 の地物の段階(ChunkGenerator.applyBiomeDecoration)を ProtoChunk 群に対して実際に通す。
// 対象チャンク T の周り 5×5 を NoiseChunk → doFill → buildSurface → generateCarvers まで作り(status は BIOMES→TERRAIN の順に進める)、
// T を囲む 3×3 の各チャンク D を行優先(dx 外側・dz 内側)の順に WorldGenRegion(中心 D、書き込み半径 1)で装飾し、T の全ブロックを書き出す。
// java -XX:+UnlockDiagnosticVMOptions -XX:-UseLibmIntrinsic -cp "$(cat /tmp/cp.txt):." FeatureOracle <seed> <ALL|REAL|名前,名前,...> <cx> <cz> [<cx> <cz> ...]
// (Math.sin/cos を StrictMath(fdlibm)と同じ値にするため -XX:-UseLibmIntrinsic が要る。x86 の intrinsic は最後の 1 ビットがずれる)
//   ALL  : 全部の地物を、バニラの applyBiomeDecoration そのもので実行
//   名前 : placed_feature の名前(minecraft: なし)だけを有効にする。applyBiomeDecoration と同じ手順をこちらで書き(FeaturePlacer・
//          FeatureSorter・WorldgenRandom は本物)、有効でない地物は呼ばない(乱数は地物ごとに seed を張り直すので影響しない)。
//   REAL : 手順の写しが本物と一致することの確認用(全地物を写しで実行)。
// 出力: "# cx cz"、"P <番号> <状態名>"、z=0..15,x=0..15 の順で 1 列 384 個の番号、"H <型> <256 個の getFirstAvailable(z*16+x の順)>"(T の高さ地図)。
import java.lang.reflect.*;
import java.util.*;
import java.util.function.*;
import net.minecraft.SharedConstants;
import net.minecraft.core.*;
import net.minecraft.core.registries.*;
import net.minecraft.data.registries.VanillaRegistries;
import net.minecraft.resources.*;
import net.minecraft.server.Bootstrap;
import net.minecraft.server.level.ServerLevel;
import net.minecraft.server.level.WorldGenRegion;
import net.minecraft.tags.*;
import net.minecraft.util.StaticCache2D;
import net.minecraft.world.level.*;
import net.minecraft.world.level.biome.*;
import net.minecraft.world.level.block.Block;
import net.minecraft.world.level.block.Blocks;
import net.minecraft.world.level.block.state.BlockState;
import net.minecraft.world.level.block.state.properties.Property;
import net.minecraft.world.level.chunk.*;
import net.minecraft.world.level.chunk.status.*;
import net.minecraft.world.level.levelgen.*;
import net.minecraft.world.level.levelgen.blending.Blender;
import net.minecraft.world.level.levelgen.densityfunction.*;
import net.minecraft.world.level.levelgen.material.rule.MaterialRule;
import net.minecraft.world.level.levelgen.placement.*;
import com.mojang.serialization.Lifecycle;

public class FeatureOracle {
  static sun.misc.Unsafe U;
  static String name(BlockState s) {
    StringBuilder sb = new StringBuilder(BuiltInRegistries.BLOCK.getKey(s.getBlock()).toString());
    List<String> ps = new ArrayList<>();
    for (Property<?> p : s.getProperties()) ps.add(p.getName() + "=" + s.getValue(p).toString().toLowerCase());
    Collections.sort(ps);
    if (!ps.isEmpty()) sb.append('[').append(String.join(",", ps)).append(']');
    return sb.toString();
  }
  static void set(Object o, String f, Object v) throws Exception {
    for (Class<?> c = o.getClass(); c != null; c = c.getSuperclass()) {
      try { Field fd = c.getDeclaredField(f); fd.setAccessible(true); fd.set(o, v); return; } catch (NoSuchFieldException e) {}
    }
    throw new RuntimeException("no field " + f);
  }
  static Object get(Object o, String f) throws Exception {
    for (Class<?> c = o.getClass(); c != null; c = c.getSuperclass()) {
      try { Field fd = c.getDeclaredField(f); fd.setAccessible(true); return fd.get(o); } catch (NoSuchFieldException e) {}
    }
    throw new RuntimeException("no field " + f);
  }

  // ---- タグ(Bootstrap だけでは未バインドなので、実データ gen-data の tags/ から全部結ぶ) ----
  static final String TAGS = "/home/claude/vanilla/gen-data/data/minecraft/tags/";
  static Set<String> resolveTag(String dir, String n, Map<String, Set<String>> cache) throws Exception {
    if (cache.containsKey(n)) return cache.get(n);
    Set<String> out = new LinkedHashSet<>();
    cache.put(n, out);
    java.nio.file.Path p = java.nio.file.Path.of(TAGS + dir + "/" + n + ".json");
    if (!java.nio.file.Files.exists(p)) return out;
    com.google.gson.JsonObject j = com.google.gson.JsonParser.parseString(java.nio.file.Files.readString(p)).getAsJsonObject();
    for (var e : j.getAsJsonArray("values")) {
      String v = e.isJsonObject() ? e.getAsJsonObject().get("id").getAsString() : e.getAsString();
      if (v.startsWith("#")) out.addAll(resolveTag(dir, v.substring(1).replace("minecraft:", ""), cache));
      else out.add(v.replace("minecraft:", ""));
    }
    return out;
  }
  @SuppressWarnings({"unchecked", "rawtypes"})
  static void bindTags(String dir, Registry reg, Function<String, Object> keyOf) throws Exception {
    Map<String, Set<String>> cache = new HashMap<>();
    Map<Object, List<TagKey>> per = new IdentityHashMap<>();
    java.io.File[] fs = new java.io.File(TAGS + dir).listFiles();
    Method bindT = Holder.Reference.class.getDeclaredMethod("bindTags", Collection.class);
    bindT.setAccessible(true);
    for (java.io.File f : fs) {
      String n = f.getName().replace(".json", "");
      TagKey tk = TagKey.create(reg.key(), Identifier.withDefaultNamespace(n));
      for (String v : resolveTag(dir, n, cache)) {
        Holder.Reference h = (Holder.Reference) reg.get(Identifier.withDefaultNamespace(v)).orElse(null);
        if (h == null) continue;
        per.computeIfAbsent(h, k -> new ArrayList<>()).add(tk);
      }
    }
    for (Object h : (Iterable<Object>) reg.listElements()::iterator) {
      List<TagKey> l = per.getOrDefault(h, List.of());
      bindT.invoke(h, l);
    }
  }

  @SuppressWarnings({"unchecked", "rawtypes"})
  static Registry mk(HolderLookup.Provider lookup, ResourceKey key) {
    MappedRegistry r = new MappedRegistry(key, Lifecycle.stable());
    lookup.lookupOrThrow(key).listElements().forEach(h -> r.register(((Holder.Reference) h).key(), ((Holder.Reference) h).value(), RegistrationInfo.BUILT_IN));
    r.freeze();
    return r;
  }

  /** 書き込みを有効な地物だけに絞る必要はない(地物の呼び出し自体を絞る)ので、WorldGenRegion の継承は registryAccess/getLevel を差し替えるだけ。 */
  static class FRegion extends WorldGenRegion {
    RegistryAccess ra; ServerLevel sl; int sea;
    FRegion() { super(null, null, null, null); }
    @Override public RegistryAccess registryAccess() { return ra; }
    @Override public ServerLevel getLevel() { return sl; }
    @Override public int getSeaLevel() { return sea; }
    // 地物の段階ではまだ光が計算されていない(ブロックの明るさは 0 として扱う)
    @Override public int getBrightness(LightLayer layer, BlockPos pos) { return 0; }
    @Override public int getRawBrightness(BlockPos pos, int skyDarken) { return 0; }
    // WorldGenRegion.setBlock から ServerLevel.updatePOIOnBlockStateChange(サーバーを要求して落ちる。
    // POI は地物の結果に影響しない)だけを除いた写し。ブロックエンティティの DUMMY 登録まで同じにする
    @Override public boolean setBlock(BlockPos pos, net.minecraft.world.level.block.state.BlockState st, int flags, int depth) {
      if (!ensureCanWrite(pos)) return false;
      net.minecraft.world.level.chunk.ChunkAccess chunk = getChunk(pos);
      net.minecraft.world.level.block.state.BlockState old = chunk.setBlockState(pos, st, flags);
      if (st.hasBlockEntity()) {
        net.minecraft.nbt.CompoundTag tag = new net.minecraft.nbt.CompoundTag();
        tag.putInt("x", pos.getX()); tag.putInt("y", pos.getY()); tag.putInt("z", pos.getZ());
        tag.putString("id", "DUMMY");
        chunk.setBlockEntityNbt(tag);
      } else if (old != null && old.hasBlockEntity()) {
        chunk.removeBlockEntity(pos);
      }
      if ((flags & 16) == 0) {
        BlockPos pp = st.getPostProcessPos(this, pos);
        if (pp != null) getChunk(pp).markPosForPostProcessing(pp);
      }
      return true;
    }
  }

  // CherryFoliagePlacer のコーデックは corner_hole_chance の書き出しに wide_bottom_layer_hole_chance のゲッターを使う(バニラ側の取り違え)。
  // 実サーバーは jar 内の JSON(corner=wide の値)を読むが、コードから作ったレジストリは本来の値(0.5)になるので、JSON 側に合わせる
  static void fixCherryFoliage(HolderLookup.Provider lookup) throws Exception {
    lookup.lookupOrThrow(Registries.FEATURE).listElements().forEach(h -> {
      try {
        Object f = h.value();
        if (!(f instanceof net.minecraft.world.level.levelgen.feature.TreeFeature)) return;
        Field ff = f.getClass().getDeclaredField("foliagePlacer"); ff.setAccessible(true);
        Object fp = ff.get(f);
        if (!(fp instanceof net.minecraft.world.level.levelgen.feature.foliageplacers.CherryFoliagePlacer)) return;
        Field w = fp.getClass().getDeclaredField("wideBottomLayerHoleChance"), c = fp.getClass().getDeclaredField("cornerHoleChance");
        w.setAccessible(true); c.setAccessible(true);
        U.putFloat(fp, U.objectFieldOffset(c), w.getFloat(fp));
      } catch (Exception e) { throw new RuntimeException(e); }
    });
  }

  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    Field uf = sun.misc.Unsafe.class.getDeclaredField("theUnsafe"); uf.setAccessible(true); U = (sun.misc.Unsafe) uf.get(null);
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    bindTags("block", BuiltInRegistries.BLOCK, null);
    bindTags("fluid", BuiltInRegistries.FLUID, null);
    HolderLookup.Provider lookup = VanillaRegistries.createWorldLookup();
    fixCherryFoliage(lookup);
    long seed = Long.parseLong(a[0]);
    String mode = a[1];
    Set<String> enabled = mode.equals("ALL") || mode.equals("REAL") ? null : new HashSet<>(Arrays.asList(mode.split(",")));
    Holder<NoiseGeneratorSettings> settingsHolder = lookup.lookupOrThrow(Registries.NOISE_SETTINGS)
        .getOrThrow(ResourceKey.create(Registries.NOISE_SETTINGS, Identifier.parse("minecraft:overworld")));
    NoiseGeneratorSettings settings = settingsHolder.value();
    RandomState rs = RandomState.create(lookup.lookupOrThrow(Registries.NOISE), seed, settings);
    var biomeLookup = lookup.lookupOrThrow(Registries.BIOME);
    Holder<Biome> plains = biomeLookup.getOrThrow(Biomes.PLAINS);

    var list = MultiNoiseBiomeSourceParameterList.knownPresets().get(MultiNoiseBiomeSourceParameterList.Preset.OVERWORLD);
    Climate.Sampler cs = rs.createClimateSampler(SamplerContext.EMPTY_UNCACHED);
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
    biomeLookup.listElements().forEach(h -> biomeIds.add(h));
    PalettedContainerFactory factory = new PalettedContainerFactory(
        Strategy.createForBlockStates(Block.BLOCK_STATE_REGISTRY), Blocks.AIR.defaultBlockState(), null,
        Strategy.createForBiomes(biomeIds), plains, null);
    LevelHeightAccessor lha = LevelHeightAccessor.create(settings.noiseSettings().minY(), settings.noiseSettings().height());

    var plRef = lookup.lookupOrThrow(Registries.MULTI_NOISE_BIOME_SOURCE_PARAMETER_LIST)
        .getOrThrow(MultiNoiseBiomeSourceParameterLists.OVERWORLD);
    var biomeSource = MultiNoiseBiomeSource.createFromPreset(plRef);
    NoiseBasedChunkGenerator gen = new NoiseBasedChunkGenerator(biomeSource, settingsHolder);
    Method genCarvers = NoiseBasedChunkGenerator.class.getDeclaredMethod("generateCarvers",
        ChunkAccess.class, Blender.class, NoiseChunk.class, RandomState.class, BiomeManager.class,
        WorldGenRegion.class, MaterialRule.class);
    genCarvers.setAccessible(true);
    Method fp = NoiseBasedChunkGenerator.class.getDeclaredMethod("createFluidPicker", NoiseGeneratorSettings.class);
    fp.setAccessible(true);
    Aquifer.FluidPicker picker = (Aquifer.FluidPicker) fp.invoke(null, settings);
    Method doFill = NoiseBasedChunkGenerator.class.getDeclaredMethod("doFill", NoiseChunk.class, ChunkAccess.class);
    doFill.setAccessible(true);
    Method buildSurface = NoiseBasedChunkGenerator.class.getDeclaredMethod("buildSurface",
        ChunkAccess.class, NoiseChunk.class, RandomState.class, BiomeManager.class, Set.class, MaterialRule.class);
    buildSurface.setAccessible(true);
    int minY = settings.noiseSettings().minY(), height = settings.noiseSettings().height();

    // WorldGenRegion に要る本物の部品
    RegistryAccess ra = new RegistryAccess.ImmutableRegistryAccess(List.<Registry<?>>of(
        mk(lookup, Registries.PLACED_FEATURE), mk(lookup, Registries.STRUCTURE),
        mk(lookup, Registries.BIOME)));
    ServerLevel sl = (ServerLevel) U.allocateInstance(ServerLevel.class);
    Holder<net.minecraft.world.level.dimension.DimensionType> dimH = lookup.lookupOrThrow(Registries.DIMENSION_TYPE).getOrThrow(net.minecraft.world.level.dimension.BuiltinDimensionTypes.OVERWORLD);
    set(sl, "dimensionTypeRegistration", dimH);
    set(sl, "registryAccess", ra);
    ChunkStep step = ChunkPyramid.GENERATION_PYRAMID.getStepTo(ChunkStatus.FEATURES);
    Field wrr = WorldGenRegion.class.getDeclaredField("WORLDGEN_REGION_RANDOM"); wrr.setAccessible(true);
    Identifier regionRandomId = (Identifier) wrr.get(null);
    StructureManager sm = (StructureManager) U.allocateInstance(StructureManager.class);
    set(sm, "worldOptions", new WorldOptions(seed, false, false));
    @SuppressWarnings("unchecked")
    Supplier<List<FeatureSorter.StepFeatureData>> fps = (Supplier<List<FeatureSorter.StepFeatureData>>) get(gen, "featuresPerStep");
    List<FeatureSorter.StepFeatureData> stepData = fps.get();

    for (int k = 2; k + 1 < a.length; k += 2) {
      int tx = Integer.parseInt(a[k]), tz = Integer.parseInt(a[k + 1]);
      Map<Long, ProtoChunk> chunks = new HashMap<>();
      for (int dx = -2; dx <= 2; dx++) for (int dz = -2; dz <= 2; dz++) {
        int cx = tx + dx, cz = tz + dz;
        ProtoChunk chunk = new ProtoChunk(new ChunkPos(cx, cz), UpgradeData.EMPTY, lha, factory, null);
        chunk.setPersistedStatus(ChunkStatus.BIOMES);
        DensityVolume vol = new DensityVolume(16, height, 16, cx * 16, minY, cz * 16);
        try (NoiseChunk nc = new NoiseChunk(rs, Beardifier.EMPTY, settings, picker, Blender.empty(), vol)) {
          doFill.invoke(gen, nc, chunk);
          buildSurface.invoke(gen, chunk, nc, rs, bm, null, settings.materialRule().value());
          genCarvers.invoke(gen, chunk, Blender.empty(), nc, rs, bm, null, settings.materialRule().value());
        }
        chunk.fillBiomesFromNoise(resolver);
        chunk.setPersistedStatus(ChunkStatus.TERRAIN);
        chunks.put(ChunkPos.pack(cx, cz), chunk);
      }
      for (int dx = -1; dx <= 1; dx++) for (int dz = -1; dz <= 1; dz++) {
        int cx = tx + dx, cz = tz + dz;
        ProtoChunk center = chunks.get(ChunkPos.pack(cx, cz));
        FRegion region = (FRegion) U.allocateInstance(FRegion.class);
        region.ra = ra; region.sl = sl; region.sea = settings.seaLevel();
        // 依存の外側(距離 2 以上)は structure_starts までしか進んでいないチャンク = ブロックのない空のチャンクとして見える。
        Map<Long, ProtoChunk> shells = new HashMap<>();
        StaticCache2D<ChunkAccess> cache = StaticCache2D.create(cx, cz, 8, (x, z) -> {
          if (Math.abs(x - cx) <= 1 && Math.abs(z - cz) <= 1) return chunks.get(ChunkPos.pack(x, z));
          return shells.computeIfAbsent(ChunkPos.pack(x, z), kk -> {
            ProtoChunk e = new ProtoChunk(new ChunkPos(x, z), UpgradeData.EMPTY, lha, factory, null);
            e.setPersistedStatus(ChunkStatus.STRUCTURE_STARTS);
            return e;
          });
        });
        set(region, "cache", cache);
        set(region, "center", center);
        set(region, "level", sl);
        set(region, "seed", seed);
        set(region, "random", rs.getOrCreateRandomFactory(regionRandomId).at(center.getPos().getWorldPosition()));
        set(region, "dimensionType", lookup.lookupOrThrow(Registries.DIMENSION_TYPE).getOrThrow(net.minecraft.world.level.dimension.BuiltinDimensionTypes.OVERWORLD).value());
        set(region, "biomeManager", bm);
        set(region, "generatingStep", step);
        set(region, "uncachedBiomeResolver", resolver);
        set(region, "centerChunkX", cx);
        set(region, "centerChunkZ", cz);
        set(region, "writeRadius", step.blockStateWriteRadius());
        set(region, "levelData", java.lang.reflect.Proxy.newProxyInstance(FeatureOracle.class.getClassLoader(),
            new Class<?>[] {net.minecraft.world.level.storage.LevelData.class},
            (pr, m, ar) -> m.getReturnType() == long.class ? (Object) 0L : m.getReturnType() == int.class ? (Object) 0
                : m.getReturnType() == boolean.class ? (Object) false : m.getReturnType() == float.class ? (Object) 0f : null));
        set(region, "blockTicks", new net.minecraft.world.ticks.WorldGenTickAccess<Block>(pos -> region.getChunk(pos).getBlockTicks()));
        set(region, "fluidTicks", new net.minecraft.world.ticks.WorldGenTickAccess<net.minecraft.world.level.material.Fluid>(pos -> region.getChunk(pos).getFluidTicks()));
        set(region, "subTickCount", new java.util.concurrent.atomic.AtomicLong());
        if (mode.equals("ALL")) {
          gen.applyBiomeDecoration(region, center, sm);
        } else {
          decorate(gen, region, center, seed, stepData, biomeSource, enabled, lookup);
        }
        center.setPersistedStatus(ChunkStatus.FEATURES);
      }
      ProtoChunk chunk = chunks.get(ChunkPos.pack(tx, tz));
      Map<String, Integer> palette = new LinkedHashMap<>();
      StringBuilder body = new StringBuilder();
      BlockPos.MutableBlockPos p = new BlockPos.MutableBlockPos();
      for (int z = 0; z < 16; z++) for (int x = 0; x < 16; x++) {
        for (int y = 0; y < height; y++) {
          p.set(tx * 16 + x, minY + y, tz * 16 + z);
          String n = name(chunk.getBlockState(p));
          Integer id = palette.get(n);
          if (id == null) { id = palette.size(); palette.put(n, id); }
          body.append(id).append(y + 1 < height ? " " : "");
        }
        body.append('\n');
      }
      out.println("# " + tx + " " + tz);
      for (var e : palette.entrySet()) out.println("P " + e.getValue() + " " + e.getKey());
      out.print(body);
      for (var e : chunk.getHeightmaps()) {
        StringBuilder sb = new StringBuilder("H " + e.getKey().getSerializedName());
        for (int z = 0; z < 16; z++) for (int x = 0; x < 16; x++) sb.append(' ').append(e.getValue().getFirstAvailable(x, z));
        out.println(sb);
      }
    }
  }

  /** ChunkGenerator.applyBiomeDecoration の写し(構造物なし)。有効な地物だけを呼ぶ。 */
  static void decorate(ChunkGenerator gen, WorldGenRegion region, ChunkAccess chunk, long seed,
      List<FeatureSorter.StepFeatureData> stepData, BiomeSource biomeSource, Set<String> enabled, HolderLookup.Provider lookup) throws Exception {
    ChunkPos cp = chunk.getPos();
    SectionPos sp = SectionPos.of(cp, region.getMinSectionY());
    BlockPos origin = sp.origin();
    WorldgenRandom wr = new WorldgenRandom(new XoroshiroRandomSource(0L));
    long decSeed = wr.setDecorationSeed(seed, origin.getX(), origin.getZ());
    Set<Holder<Biome>> set = new LinkedHashSet<>();
    ChunkPos.rangeClosed(cp, 1).forEach(c -> {
      for (LevelChunkSection s : region.getChunk(c.x(), c.z()).getSections()) s.getBiomes().getAll(set::add);
    });
    set.retainAll(biomeSource.possibleBiomes());
    int n = stepData.size();
    FeaturePlacer placer = new FeaturePlacer(region, gen);
    var pfLookup = lookup.lookupOrThrow(Registries.PLACED_FEATURE);
    Map<PlacedFeature, String> names = new IdentityHashMap<>();
    pfLookup.listElements().forEach(h -> names.put(h.value(), h.key().identifier().getPath()));
    @SuppressWarnings("unchecked")
    Function<Holder<Biome>, BiomeGenerationSettings> getter = (Function<Holder<Biome>, BiomeGenerationSettings>) get(gen, "generationSettingsGetter");
    int total = Math.max(GenerationStep.Decoration.values().length, n);
    for (int s = 0; s < total; s++) {
      if (s >= n) continue;
      Set<Integer> idxs = new TreeSet<>();
      FeatureSorter.StepFeatureData sd = stepData.get(s);
      for (Holder<Biome> b : set) {
        var feats = getter.apply(b).features();
        if (s >= feats.size()) continue;
        feats.get(s).stream().map(Holder::value).forEach(f -> idxs.add(sd.indexMapping().applyAsInt(f)));
      }
      for (int idx : idxs) {
        PlacedFeature pf = sd.features().get(idx);
        wr.setFeatureSeed(decSeed, idx, s);
        if (enabled != null && !enabled.contains(names.get(pf))) continue;
        placer.placeWithBiomeCheck(pf, wr, origin);
      }
    }
  }
}
