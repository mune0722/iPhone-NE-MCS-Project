// Bootstrap だけではブロックのタグが結び付かない(state.is(tag) が常に false になる)ので、
// 公式のデータ生成が出した data/minecraft/tags/block の JSON を展開して結び付ける。
import com.google.gson.*;
import net.minecraft.core.Holder;
import net.minecraft.core.registries.BuiltInRegistries;
import net.minecraft.core.registries.Registries;
import net.minecraft.resources.Identifier;
import net.minecraft.tags.TagKey;
import net.minecraft.world.level.block.Block;
import java.io.File;
import java.nio.file.*;
import java.util.*;

public class BoundTags {
  static Map<String, List<String>> raw = new HashMap<>();

  static List<String> expand(String name) throws Exception {
    List<String> r = raw.get(name);
    return r;
  }

  static void collect(String name, Set<String> out, String dir) throws Exception {
    JsonObject o = JsonParser.parseString(Files.readString(Path.of(dir, name + ".json"))).getAsJsonObject();
    for (JsonElement e : o.getAsJsonArray("values")) {
      String v = e.isJsonObject() ? e.getAsJsonObject().get("id").getAsString() : e.getAsString();
      if (v.startsWith("#minecraft:")) collect(v.substring(11), out, dir);
      else out.add(v);
    }
  }

  /** dir = .../data/minecraft/tags/block */
  public static void bind(String dir) throws Exception {
    Map<TagKey<Block>, List<Holder<Block>>> m = new HashMap<>();
    File[] fs = new File(dir).listFiles((d, n) -> n.endsWith(".json"));
    for (File f : fs) {
      String name = f.getName().substring(0, f.getName().length() - 5);
      Set<String> ids = new LinkedHashSet<>();
      collect(name, ids, dir);
      List<Holder<Block>> hs = new ArrayList<>();
      for (String id : ids) {
        var h = BuiltInRegistries.BLOCK.get(Identifier.parse(id));
        if (h.isPresent()) hs.add(h.get());
      }
      m.put(TagKey.create(Registries.BLOCK, Identifier.parse("minecraft:" + name)), hs);
    }
    // レジストリは凍結済みなので、結び付けるあいだだけ凍結を解く
    var reg = (net.minecraft.core.MappedRegistry<Block>) BuiltInRegistries.BLOCK;
    var fz = net.minecraft.core.MappedRegistry.class.getDeclaredField("frozen");
    fz.setAccessible(true);
    fz.setBoolean(reg, false);
    reg.bindTags(m);
    var rf = net.minecraft.core.MappedRegistry.class.getDeclaredMethod("refreshTagsInHolders"); // 各ブロックの持つタグ集合に反映する
    rf.setAccessible(true);
    rf.invoke(reg);
    fz.setBoolean(reg, true);
  }
}
