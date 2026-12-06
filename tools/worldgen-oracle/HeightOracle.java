// NoiseBasedChunkGenerator.getBaseHeight(WORLD_SURFACE_WG / OCEAN_FLOOR_WG)を点ごとに書き出す。
// java -cp "$(cat /tmp/cp.txt):." HeightOracle <seed> <個数> → "x z worldSurfaceWG oceanFloorWG"
import net.minecraft.SharedConstants;
import net.minecraft.core.HolderLookup;
import net.minecraft.core.registries.Registries;
import net.minecraft.data.registries.VanillaRegistries;
import net.minecraft.resources.Identifier;
import net.minecraft.resources.ResourceKey;
import net.minecraft.server.Bootstrap;
import net.minecraft.world.level.LevelHeightAccessor;
import net.minecraft.world.level.biome.*;
import net.minecraft.world.level.levelgen.*;
import net.minecraft.server.RegistryLayer;
import net.minecraft.server.packs.PackType;
import net.minecraft.server.packs.repository.ServerPacksSource;
import net.minecraft.server.packs.resources.MultiPackResourceManager;
import net.minecraft.tags.TagLoader;
import java.util.*;

public class HeightOracle {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    var repo = ServerPacksSource.createVanillaTrustedRepository();
    repo.reload();
    repo.setSelected(List.of("vanilla"));
    var rm = new MultiPackResourceManager(PackType.SERVER_DATA, repo.openAllSelected());
    // ブロックタグ(blocks_motion_in_heightmap など)を束縛する
    TagLoader.loadTagsForExistingRegistries(rm, RegistryLayer.createRegistryAccess().getLayer(RegistryLayer.STATIC)).forEach(net.minecraft.core.Registry.PendingTags::apply);
    long seed = Long.parseLong(a[0]);
    int n = Integer.parseInt(a[1]);
    HolderLookup.Provider lookup = VanillaRegistries.createWorldLookup();
    var holder = lookup.lookupOrThrow(Registries.NOISE_SETTINGS).getOrThrow(ResourceKey.create(Registries.NOISE_SETTINGS, Identifier.parse("minecraft:overworld")));
    RandomState rs = RandomState.create(lookup.lookupOrThrow(Registries.NOISE), seed, holder.value());
    var list = new MultiNoiseBiomeSourceParameterList(MultiNoiseBiomeSourceParameterList.Preset.OVERWORLD, lookup.lookupOrThrow(Registries.BIOME));
    BiomeSource bs = MultiNoiseBiomeSource.createFromList(list.parameters());
    NoiseBasedChunkGenerator g = new NoiseBasedChunkGenerator(bs, holder);
    LevelHeightAccessor h = LevelHeightAccessor.create(-64, 384);
    Random p = new Random(5);
    for (int i = 0; i < n; i++) {
      int s = i < n / 2 ? 400 : 20000;
      int x = p.nextInt(2 * s) - s, z = p.nextInt(2 * s) - s;
      out.println(x + " " + z + " " + g.getBaseHeight(x, z, Heightmap.Types.WORLD_SURFACE_WG, h, rs) + " " + g.getBaseHeight(x, z, Heightmap.Types.OCEAN_FLOOR_WG, h, rs));
    }
  }
}
