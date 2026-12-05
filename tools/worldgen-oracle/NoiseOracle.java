// バニラ 26.3 の乱数・ノイズを直接呼んで、Go 実装との突き合わせ用の値を書き出す。
// javac -cp "$(cat /tmp/cp.txt)" NoiseOracle.java && java -cp "$(cat /tmp/cp.txt):." NoiseOracle <noiseDir> > out.txt
import com.google.gson.JsonParser;
import com.mojang.serialization.JsonOps;
import java.nio.file.*;
import java.util.*;
import net.minecraft.util.RandomSource;
import net.minecraft.world.level.levelgen.*;
import net.minecraft.world.level.levelgen.synth.*;

public class NoiseOracle {
  static void rngDump(String tag, RandomSource r) {
    for (int i = 0; i < 8; i++) System.out.println(tag + " long " + r.nextLong());
    int[] bounds = {1, 2, 3, 7, 16, 100, 255, 256, 1000, 1 << 30, Integer.MAX_VALUE};
    for (int b : bounds) System.out.println(tag + " int" + b + " " + r.nextInt(b));
    for (int i = 0; i < 4; i++) System.out.println(tag + " double " + Double.doubleToRawLongBits(r.nextDouble()));
    for (int i = 0; i < 4; i++) System.out.println(tag + " float " + Float.floatToRawIntBits(r.nextFloat()));
    for (int i = 0; i < 4; i++) System.out.println(tag + " bool " + r.nextBoolean());
    for (int i = 0; i < 4; i++) System.out.println(tag + " gauss " + Double.doubleToRawLongBits(r.nextGaussian()));
    System.out.println(tag + " int " + r.nextInt());
  }

  static double[][] points() {
    Random p = new Random(42);
    double[][] pts = new double[64][];
    for (int i = 0; i < pts.length; i++) {
      double s = i < 16 ? 1 : i < 32 ? 100 : i < 48 ? 10000 : 3.0e7;
      pts[i] = new double[]{(p.nextDouble() - 0.5) * s, (p.nextDouble() - 0.5) * s, (p.nextDouble() - 0.5) * s};
    }
    pts[0] = new double[]{0, 0, 0};
    pts[1] = new double[]{1.5, -2.25, 3.75};
    return pts;
  }

  public static void main(String[] a) throws Exception {
    long[] seeds = {0L, 1L, 12345L, -4172144997902289642L};
    for (long s : seeds) {
      rngDump("xoro " + s, new XoroshiroRandomSource(s));
      rngDump("legacy " + s, new LegacyRandomSource(s));
      PositionalRandomFactory px = new XoroshiroRandomSource(s).forkPositional();
      rngDump("xoro_at " + s, px.at(17, -64, -300));
      rngDump("xoro_hash " + s, px.fromHashOf("minecraft:continentalness"));
      PositionalRandomFactory pl = new LegacyRandomSource(s).forkPositional();
      rngDump("legacy_at " + s, pl.at(17, -64, -300));
      rngDump("legacy_hash " + s, pl.fromHashOf("minecraft:continentalness"));
      rngDump("xoro_fork " + s, new XoroshiroRandomSource(s).fork());
    }
    double[][] pts = points();
    for (long s : seeds) {
      PerlinNoise pn = new PerlinNoise(new XoroshiroRandomSource(s));
      for (int i = 0; i < pts.length; i++)
        System.out.println("perlin " + s + " " + i + " " + Float.floatToRawIntBits(pn.get(pts[i][0], pts[i][1], pts[i][2])));
    }
    List<Path> files = new ArrayList<>();
    Path root = Path.of(a[0]);
    try (var st = Files.walk(root)) { st.filter(Files::isRegularFile).sorted().forEach(files::add); }
    for (Path f : files) {
      String name = root.relativize(f).toString().replace(".json", "");
      var json = JsonParser.parseString(Files.readString(f));
      NormalNoise nn = NormalNoise.DIRECT_CODEC.parse(JsonOps.INSTANCE, json).getOrThrow();
      for (long s : new long[]{0L, 12345L}) {
        Noise n = nn.create(new XoroshiroRandomSource(s));
        System.out.println("range " + name + " " + s + " " + Float.floatToRawIntBits(n.range().max()));
        for (int i = 0; i < pts.length; i++)
          System.out.println("normal " + name + " " + s + " " + i + " " + Float.floatToRawIntBits(n.get(pts[i][0], pts[i][1], pts[i][2])));
      }
    }
  }
}
