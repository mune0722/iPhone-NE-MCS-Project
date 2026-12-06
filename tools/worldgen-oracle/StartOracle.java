// バニラ 26.3 の Structure.generate(StructureStart の生成)を、構造物とチャンクを指定して書き出す。
// java -cp "$(cat /tmp/cp.txt):." StartOracle <seed> <構造物名,...> <cx,cz> [<cx,cz> ...]
// 出力: "<構造物> <cx> <cz> <base64>"(有効でない start は "INVALID")。base64 は NbtIo.write の生バイト列で、 StructureStart.createTag(チャンクに保存される形式)。
import net.minecraft.SharedConstants;
import net.minecraft.core.Holder;
import net.minecraft.core.HolderLookup;
import net.minecraft.core.Registry;
import net.minecraft.core.RegistryAccess;
import net.minecraft.core.registries.BuiltInRegistries;
import net.minecraft.core.registries.Registries;
import net.minecraft.resources.Identifier;
import net.minecraft.resources.RegistryDataLoader;
import net.minecraft.resources.ResourceKey;
import net.minecraft.server.Bootstrap;
import net.minecraft.server.RegistryLayer;
import net.minecraft.server.packs.PackType;
import net.minecraft.server.packs.repository.ServerPacksSource;
import net.minecraft.server.packs.resources.MultiPackResourceManager;
import net.minecraft.tags.TagLoader;
import net.minecraft.world.level.ChunkPos;
import net.minecraft.world.level.LevelHeightAccessor;
import net.minecraft.world.level.Level;
import net.minecraft.world.level.biome.*;
import net.minecraft.world.level.levelgen.*;
import net.minecraft.world.level.levelgen.densityfunction.SamplerContext;
import net.minecraft.world.level.levelgen.structure.Structure;
import net.minecraft.world.level.levelgen.structure.StructureStart;
import net.minecraft.world.level.levelgen.structure.pieces.StructurePieceSerializationContext;
import net.minecraft.world.level.levelgen.structure.templatesystem.StructureTemplateManager;
import java.util.*;

public class StartOracle {
  static String enc(net.minecraft.nbt.CompoundTag t) throws Exception {
    var bo = new java.io.ByteArrayOutputStream();
    net.minecraft.nbt.NbtIo.write(t, new java.io.DataOutputStream(bo));
    return java.util.Base64.getEncoder().encodeToString(bo.toByteArray());
  }
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    long seed = Long.parseLong(a[0]);
    var repo = ServerPacksSource.createVanillaTrustedRepository();
    repo.reload();
    repo.setSelected(List.of("vanilla"));
    var rm = new MultiPackResourceManager(PackType.SERVER_DATA, repo.openAllSelected());
    var layered = RegistryLayer.createRegistryAccess();
    var pending = TagLoader.loadTagsForExistingRegistries(rm, layered.getLayer(RegistryLayer.STATIC));
    var lookups = TagLoader.buildUpdatedLookups(layered.getAccessForLoading(RegistryLayer.WORLD), pending);
    RegistryAccess.Frozen world = RegistryDataLoader.load(rm, lookups, RegistryDataLoader.WORLD_REGISTRIES, Runnable::run).join();
    TagLoader.loadTagsForExistingRegistries(rm, world).forEach(Registry.PendingTags::apply);
    var settingsHolder = world.lookupOrThrow(Registries.NOISE_SETTINGS).getOrThrow(ResourceKey.create(Registries.NOISE_SETTINGS, Identifier.parse("minecraft:overworld")));
    RandomState rs = RandomState.create(world.lookupOrThrow(Registries.NOISE), seed, settingsHolder.value());
    var list = new MultiNoiseBiomeSourceParameterList(MultiNoiseBiomeSourceParameterList.Preset.OVERWORLD, world.lookupOrThrow(Registries.BIOME));
    BiomeSource bs = MultiNoiseBiomeSource.createFromList(list.parameters());
    NoiseBasedChunkGenerator gen = new NoiseBasedChunkGenerator(bs, settingsHolder);
    Climate.Sampler cs = rs.createClimateSampler(SamplerContext.EMPTY_UNCACHED);
    var tm = new StructureTemplateManager(rm, net.minecraft.world.level.storage.LevelStorageSource.createDefault(java.nio.file.Files.createTempDirectory("startora")).createAccess("w"), net.minecraft.util.datafix.DataFixers.getDataFixer(), BuiltInRegistries.BLOCK);
    var ctx = new StructurePieceSerializationContext(rm, world, tm);
    LevelHeightAccessor h = LevelHeightAccessor.create(-64, 384);
    for (String sn : a[1].split(",")) {
      Holder<Structure> hs = world.lookupOrThrow(Registries.STRUCTURE).getOrThrow(ResourceKey.create(Registries.STRUCTURE, Identifier.parse("minecraft:" + sn)));
      for (int i = 2; i < a.length; i++) {
        String[] c = a[i].split(",");
        ChunkPos cp = new ChunkPos(Integer.parseInt(c[0]), Integer.parseInt(c[1]));
        StructureStart st = hs.value().generate(hs, Level.OVERWORLD, world, gen, bs, cs, rs, tm, seed, cp, 0, h, b -> hs.value().biomes().contains(b));
                out.println(sn + " " + cp.x() + " " + cp.z() + " " + (st.isValid() ? enc(st.createTag(ctx, cp)) : "INVALID"));
      }
    }
  }
}
