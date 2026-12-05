// バニラ 26.3 のオーバーワールドの地物の並び(FeatureSorter.buildFeaturesPerStep)を書き出す。
// 出力: "<step> <index> <placed_feature 名>"
import net.minecraft.SharedConstants;
import net.minecraft.core.*;
import net.minecraft.core.registries.Registries;
import net.minecraft.data.registries.VanillaRegistries;
import net.minecraft.server.Bootstrap;
import net.minecraft.world.level.biome.*;
import net.minecraft.world.level.levelgen.placement.PlacedFeature;
import java.util.*;

public class FeatureOrderOracle {
  public static void main(String[] a) throws Exception {
    java.io.PrintStream out = System.out;
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    HolderLookup.Provider lookup = VanillaRegistries.createWorldLookup();
    var params = MultiNoiseBiomeSourceParameterList.knownPresets().get(MultiNoiseBiomeSourceParameterList.Preset.OVERWORLD);
    var biomes = lookup.lookupOrThrow(Registries.BIOME);
    var pfs = lookup.lookupOrThrow(Registries.PLACED_FEATURE);
    LinkedHashSet<Holder<Biome>> set = new LinkedHashSet<>();
    for (var p : params.values()) set.add(biomes.getOrThrow(p.getSecond()));
    List<FeatureSorter.StepFeatureData> steps = FeatureSorter.buildFeaturesPerStep(List.copyOf(set), b -> b.value().getGenerationSettings().features(), true);
    Map<PlacedFeature, String> names = new IdentityHashMap<>();
    pfs.listElements().forEach(h -> names.put(h.value(), h.key().identifier().toString()));
    for (int s = 0; s < steps.size(); s++) {
      var fs = steps.get(s).features();
      for (int i = 0; i < fs.size(); i++) out.println(s + " " + i + " " + names.get(fs.get(i)));
    }
  }
}
