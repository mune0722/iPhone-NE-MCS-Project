// バニラ 26.3 のベッド関連を、バニラのクラスを直接呼んで答え合わせ用のデータにする。
//   stand  <乱数の種> <個数> <tags/block のディレクトリ>  AbstractBedBlock.findStandUpPosition(起きる・リスポーンの立ち位置)
//   atan2  <乱数の種> <個数>                              Mth.atan2(立ち上がったときの向きに使う)
//   time   <個数>                                          ClockTimeMarker(wake_up_from_sleep)の「次にその時刻になる時点」
// 出力は標準出力の "SC " "AT " "TM " で始まる行(Bootstrap がログを標準出力に出すので、grep '^\(SC\|AT\|TM\) ' で絞る)。
// javac -cp "$(cat /tmp/cp.txt)" -d out BoundTags.java BedOracle.java
// java -cp "$(cat /tmp/cp.txt):out" BedOracle stand 1 700 <.../data/minecraft/tags/block> | grep '^SC ' | gzip -9 > server/internal/server/testdata/bed_stand.txt.gz
import net.minecraft.SharedConstants;
import net.minecraft.core.BlockPos;
import net.minecraft.core.Direction;
import net.minecraft.core.registries.BuiltInRegistries;
import net.minecraft.resources.Identifier;
import net.minecraft.server.Bootstrap;
import net.minecraft.util.Mth;
import net.minecraft.world.entity.EntityType;
import net.minecraft.world.level.BlockGetter;
import net.minecraft.world.level.CollisionGetter;
import net.minecraft.world.level.block.AbstractBedBlock;
import net.minecraft.world.level.block.Block;
import net.minecraft.world.level.block.Blocks;
import net.minecraft.world.level.block.entity.BlockEntity;
import net.minecraft.world.level.block.state.BlockState;
import net.minecraft.world.level.block.state.properties.BedPart;
import net.minecraft.world.level.border.WorldBorder;
import net.minecraft.world.level.material.FluidState;
import net.minecraft.world.phys.AABB;
import net.minecraft.world.phys.Vec3;
import net.minecraft.world.phys.shapes.VoxelShape;
import java.util.*;

public class BedOracle {
  /** 空気以外を持つだけの小さな世界。範囲の外は空気。 */
  static class Scene implements CollisionGetter {
    final Map<Long, BlockState> m = new HashMap<>();
    final WorldBorder border = new WorldBorder();
    public BlockState getBlockState(BlockPos p) {
      if (p.getY() < -64 || p.getY() >= 320) return Blocks.VOID_AIR.defaultBlockState();
      BlockState s = m.get(p.asLong());
      return s == null ? Blocks.AIR.defaultBlockState() : s;
    }
    public FluidState getFluidState(BlockPos p) { return getBlockState(p).getFluidState(); }
    public BlockEntity getBlockEntity(BlockPos p) { return null; }
    public int getHeight() { return 384; }
    public int getMinY() { return -64; }
    public WorldBorder getWorldBorder() { return border; }
    public BlockGetter getChunkForCollisions(int x, int z) { return this; }
    public List<VoxelShape> getEntityCollisions(net.minecraft.world.entity.Entity e, AABB b) { return List.of(); }
    void set(BlockPos p, BlockState s) { m.put(p.asLong(), s); }
  }

  static final String[] PALETTE = {
    "stone", "dirt", "glass", "oak_fence", "oak_fence_gate", "cobblestone_wall", "oak_slab", "oak_stairs", "oak_trapdoor",
    "ladder", "vine", "lava", "water", "fire", "soul_fire", "cactus", "white_carpet", "snow", "chest", "cobweb",
    "sweet_berry_bush", "magma_block", "campfire", "soul_campfire", "lava_cauldron", "cauldron", "farmland", "soul_sand",
    "honey_block", "flower_pot", "torch", "oak_door", "oak_button", "oak_pressure_plate", "end_portal", "wither_rose",
    "powder_snow", "white_bed", "red_bed", "straw_bed", "scaffolding", "hopper", "composter", "anvil", "enchanting_table",
    "sugar_cane", "dragon_egg", "slime_block", "ice", "glass_pane", "iron_bars", "end_rod", "lantern", "bell",
    "brewing_stand", "lectern", "stonecutter", "cake", "piston", "azalea", "big_dripleaf", "sea_pickle", "turtle_egg",
    "candle", "daylight_detector", "mud", "shulker_box", "barrier", "light", "end_gateway", "twisting_vines", "bubble_column",
  };

  static final Direction[] HORIZ = {Direction.NORTH, Direction.SOUTH, Direction.WEST, Direction.EAST};

  static BlockState pick(Random r) {
    Block b = BuiltInRegistries.BLOCK.getValue(Identifier.parse("minecraft:" + PALETTE[r.nextInt(PALETTE.length)]));
    List<BlockState> all = b.getStateDefinition().getPossibleStates();
    return all.get(r.nextInt(all.size()));
  }

  static void stand(long seed, int count) {
    java.io.PrintStream out = realOut;
    Random r = new Random(seed);
    for (int i = 0; i < count; i++) {
      Scene sc = new Scene();
      Direction f = HORIZ[r.nextInt(4)];
      int hx = r.nextInt(41) - 20, hz = r.nextInt(41) - 20, hy = 64 + r.nextInt(3);
      Block bedBlock = r.nextInt(5) == 0 ? Blocks.STRAW_BED : BuiltInRegistries.BLOCK.getValue(Identifier.parse("minecraft:red_bed"));
      boolean bunk = r.nextInt(4) == 0;
      double airP = r.nextInt(5) == 0 ? 0.0 : 0.9 * r.nextDouble();
      int floorP = 30 + r.nextInt(71);
      boolean tight = r.nextInt(6) == 0; // 周りをほぼ石で固めた場面(立てる場所が無い・遠い場所だけ空いている) // 散らかり具合を場面ごとに変える
      for (int x = hx - 4; x <= hx + 4; x++)
        for (int z = hz - 4; z <= hz + 4; z++)
          for (int y = hy - 2; y <= hy + 3; y++) {
            BlockState s;
            if (y < hy - 1) s = Blocks.STONE.defaultBlockState();
            else if (y == hy - 1) s = r.nextInt(100) < floorP ? Blocks.STONE.defaultBlockState() : (r.nextBoolean() ? Blocks.AIR.defaultBlockState() : pick(r));
            else if (tight) s = r.nextDouble() < 0.88 ? Blocks.STONE.defaultBlockState() : (r.nextBoolean() ? Blocks.AIR.defaultBlockState() : pick(r));
            else s = r.nextDouble() < airP ? Blocks.AIR.defaultBlockState() : pick(r);
            if (!s.isAir()) sc.set(new BlockPos(x, y, z), s);
            else sc.m.remove(new BlockPos(x, y, z).asLong());
          }
      for (int dy = bunk ? -1 : 0; dy <= 0; dy++) {
        BlockPos head = new BlockPos(hx, hy + dy, hz);
        BlockPos foot = head.relative(f.getOpposite());
        BlockState hs = bedBlock.defaultBlockState().setValue(AbstractBedBlock.FACING, f).setValue(AbstractBedBlock.PART, BedPart.HEAD);
        sc.set(head, hs);
        sc.set(foot, hs.setValue(AbstractBedBlock.PART, BedPart.FOOT));
      }
      float yaw = switch (r.nextInt(3)) {
        case 0 -> r.nextFloat() * 720f - 360f;
        case 1 -> (r.nextInt(33) - 16) * 22.5f;
        default -> (r.nextInt(9) - 4) * 90f;
      };
      BlockPos head = new BlockPos(hx, hy, hz);
      Optional<Vec3> res = AbstractBedBlock.findStandUpPosition(net.minecraft.world.entity.EntityTypes.PLAYER, sc, head, f, yaw);
      StringBuilder sb = new StringBuilder();
      sb.append("SC ").append(Float.floatToIntBits(yaw)).append(' ').append(f.ordinal()).append(' ').append(hx).append(' ').append(hy).append(' ').append(hz).append(' ');
      if (res.isPresent()) {
        Vec3 v = res.get();
        sb.append(Double.doubleToRawLongBits(v.x)).append(',').append(Double.doubleToRawLongBits(v.y)).append(',').append(Double.doubleToRawLongBits(v.z));
      } else sb.append('-');
      sb.append(' ');
      boolean first = true;
      for (var e : sc.m.entrySet()) {
        BlockPos p = BlockPos.of(e.getKey());
        if (!first) sb.append(';');
        first = false;
        sb.append(p.getX()).append(',').append(p.getY()).append(',').append(p.getZ()).append(',').append(Block.BLOCK_STATE_REGISTRY.getId(e.getValue()));
      }
      out.println(sb);
    }
  }

  static void atan2(long seed, int count) {
    java.io.PrintStream out = realOut;
    Random r = new Random(seed);
    for (int i = 0; i < count; i++) {
      double y, x;
      if (i % 3 == 0) { y = (r.nextInt(9) - 4) * 0.5; x = (r.nextInt(9) - 4) * 0.5; if (x == 0 && y == 0) x = 1; }
      else if (i % 3 == 1) { y = r.nextDouble() * 6 - 3; x = r.nextDouble() * 6 - 3; }
      else { y = (r.nextInt(5) - 2) * 0.5 + 0.30000001192092896 * (r.nextInt(3) - 1); x = (r.nextInt(5) - 2) * 0.5 + (r.nextInt(2)) * 0.1875; }
      double v = Mth.atan2(y, x);
      out.println("AT " + Double.doubleToRawLongBits(y) + " " + Double.doubleToRawLongBits(x) + " " + Double.doubleToRawLongBits(v));
    }
  }

  /** Mth.ASIN_TAB / COS_TAB(Mth.atan2 の表)のビットを書き出す(Go 側はこの値を埋め込む)。 */
  static void atantab() throws Exception {
    for (String n : new String[]{"ASIN_TAB", "COS_TAB"}) {
      var f = Mth.class.getDeclaredField(n);
      f.setAccessible(true);
      double[] t = (double[]) f.get(null);
      StringBuilder sb = new StringBuilder("TAB " + n);
      for (double d : t) sb.append(' ').append(Double.doubleToRawLongBits(d));
      realOut.println(sb);
    }
  }

  static void time(int count) {
    java.io.PrintStream out = realOut;
    var marker = new net.minecraft.world.clock.ClockTimeMarker(null, 0, Optional.of(24000), false);
    Random r = new Random(7);
    for (int i = 0; i < count; i++) {
      long t = switch (i % 4) {
        case 0 -> r.nextInt(300000);
        case 1 -> 24000L * r.nextInt(12);
        case 2 -> 24000L * r.nextInt(12) + 23999;
        default -> 24000L * r.nextInt(12) + 1 + r.nextInt(5);
      };
      out.println("TM " + t + " " + marker.occursAt(t) + " " + marker.resolveTimeToMoveTo(t));
    }
  }

  static java.io.PrintStream realOut;

  public static void main(String[] a) throws Exception {
    realOut = System.out; // Bootstrap が System.out を乗っ取る前に保存する
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    switch (a[0]) {
      case "stand" -> { BoundTags.bind(a[3]); stand(Long.parseLong(a[1]), Integer.parseInt(a[2])); }
      case "atantab" -> atantab();
      case "atan2" -> atan2(Long.parseLong(a[1]), Integer.parseInt(a[2]));
      case "time" -> time(Integer.parseInt(a[1]));
    }
  }
}
