// バニラ 26.3 の構造物の配置(StructureSet の placement)を書き出す。
// java -cp "$(cat /tmp/cp.txt):." StructureOracle <seed> <半径(チャンク)>
// 出力: "ring <set> <x> <z>"(同心円の位置)、"chunk <set> <x> <z>"(isStructureChunk が真のチャンク)
import net.minecraft.SharedConstants;
import net.minecraft.core.Holder;
import net.minecraft.core.Registry;
import net.minecraft.core.HolderLookup;
import net.minecraft.core.registries.Registries;
import net.minecraft.data.registries.VanillaRegistries;
import net.minecraft.resources.Identifier;
import net.minecraft.resources.ResourceKey;
import net.minecraft.server.Bootstrap;
import net.minecraft.world.level.ChunkPos;
import net.minecraft.world.level.biome.*;
import net.minecraft.world.level.chunk.ChunkGeneratorStructureState;
import net.minecraft.world.level.levelgen.*;
import net.minecraft.world.level.levelgen.structure.StructureSet;
import net.minecraft.world.level.levelgen.structure.placement.*;
import net.minecraft.server.RegistryLayer;
import net.minecraft.server.packs.PackType;
import net.minecraft.server.packs.repository.ServerPacksSource;
import net.minecraft.server.packs.resources.MultiPackResourceManager;
import net.minecraft.resources.RegistryDataLoader;
import net.minecraft.tags.TagLoader;
import net.minecraft.core.RegistryAccess;
import java.util.*;

public class StructureOracle {
  static List<net.minecraft.server.packs.PackResources> packs() {
    var repo = ServerPacksSource.createVanillaTrustedRepository();
    repo.reload();
    repo.setSelected(List.of("vanilla"));
    return repo.openAllSelected();
  }

  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    long seed = Long.parseLong(a[0]);
    int r = Integer.parseInt(a[1]);
    var rm = new MultiPackResourceManager(PackType.SERVER_DATA, packs());
    var layered = RegistryLayer.createRegistryAccess();
    var pending = TagLoader.loadTagsForExistingRegistries(rm, layered.getLayer(RegistryLayer.STATIC));
    var lookups = TagLoader.buildUpdatedLookups(layered.getAccessForLoading(RegistryLayer.WORLD), pending);
    RegistryAccess.Frozen world = RegistryDataLoader.load(rm, lookups, RegistryDataLoader.WORLD_REGISTRIES, Runnable::run).join();
    TagLoader.loadTagsForExistingRegistries(rm, world).forEach(Registry.PendingTags::apply);
    HolderLookup.Provider lookup = world;
    NoiseGeneratorSettings settings = lookup.lookupOrThrow(Registries.NOISE_SETTINGS)
        .getOrThrow(ResourceKey.create(Registries.NOISE_SETTINGS, Identifier.parse("minecraft:overworld"))).value();
    RandomState rs = RandomState.create(lookup.lookupOrThrow(Registries.NOISE), seed, settings);
    var list = new MultiNoiseBiomeSourceParameterList(MultiNoiseBiomeSourceParameterList.Preset.OVERWORLD, lookup.lookupOrThrow(Registries.BIOME));
    BiomeSource bs = MultiNoiseBiomeSource.createFromList(list.parameters());
    ChunkGeneratorStructureState st = ChunkGeneratorStructureState.createForNormal(rs, seed, ChunkPos.ZERO, bs, lookup.lookupOrThrow(Registries.STRUCTURE_SET));
    for (Holder<StructureSet> h : st.possibleStructureSets()) {
      String name = h.unwrapKey().get().identifier().getPath();
      StructurePlacement p = h.value().placement();
      if (p instanceof ConcentricRingsStructurePlacement c) {
        for (ChunkPos cp : st.getRingPositionsFor(c)) out.println("ring " + name + " " + cp.x() + " " + cp.z());
      }
      for (int x = -r; x <= r; x++) for (int z = -r; z <= r; z++)
        if (p.isStructureChunk(st, x, z)) out.println("chunk " + name + " " + x + " " + z);
    }
  }
}
