// バニラ 26.3 の PathFinder.findPath を、固定した地形・固定した位置のブタで直接呼んで答え合わせ用のデータにする。
//   java -cp "$(cat /tmp/cp.txt):out" PathOracle <乱数の種> <個数> | grep '^PO ' | gzip -9 > server/internal/mob/testdata/oracle_path.txt.gz
// 1 件 = 地形(ブロックの状態番号) + ブタの位置と目標 + canFloat → 経路(節の座標と種類・届いたか・目標までの距離)。
import net.minecraft.SharedConstants;
import net.minecraft.core.BlockPos;
import net.minecraft.server.Bootstrap;
import net.minecraft.server.level.ServerLevel;
import net.minecraft.world.entity.Entity;
import net.minecraft.world.entity.EntityDimensions;
import net.minecraft.world.entity.EntityFluidInteraction;
import net.minecraft.world.entity.EntityType;
import net.minecraft.world.entity.LivingEntity;
import net.minecraft.world.entity.Mob;
import net.minecraft.world.entity.ai.attributes.AttributeMap;
import net.minecraft.world.entity.animal.pig.Pig;
import net.minecraft.world.level.BlockGetter;
import net.minecraft.world.level.Level;
import net.minecraft.world.level.PathNavigationRegion;
import net.minecraft.world.level.block.Block;
import net.minecraft.world.level.block.Blocks;
import net.minecraft.world.level.block.entity.BlockEntity;
import net.minecraft.world.level.block.state.BlockState;
import net.minecraft.world.level.border.WorldBorder;
import net.minecraft.world.level.material.FluidState;
import net.minecraft.world.level.pathfinder.*;
import net.minecraft.world.phys.AABB;
import net.minecraft.world.phys.Vec3;
import net.minecraft.world.phys.shapes.VoxelShape;
import java.lang.reflect.Field;
import java.util.*;

public class PathOracle {
  static class FL extends ServerLevel {
    FL() { super(null, null, null, null, null, null, false, 0L, null, false); }
    public int getMinY() { return -64; }
    public int getHeight() { return 384; }
  }

  static class Scene extends PathNavigationRegion {
    Scene() { super(null, null, null); }
    Map<Long, BlockState> m = new HashMap<>();
    int cx0, cx1, cz0, cz1;
    public BlockState getBlockState(BlockPos p) {
      int cx = p.getX() >> 4, cz = p.getZ() >> 4;
      if (p.getY() < -64 || p.getY() >= 320 || cx < cx0 || cx > cx1 || cz < cz0 || cz > cz1) return Blocks.AIR.defaultBlockState();
      BlockState s = m.get(p.asLong());
      return s == null ? Blocks.AIR.defaultBlockState() : s;
    }
    public FluidState getFluidState(BlockPos p) { return getBlockState(p).getFluidState(); }
    public BlockEntity getBlockEntity(BlockPos p) { return null; }
    public int getHeight() { return 384; }
    public int getMinY() { return -64; }
    public WorldBorder getWorldBorder() { return new WorldBorder(); }
    public BlockGetter getChunkForCollisions(int x, int z) { return this; }
    public List<VoxelShape> getEntityCollisions(Entity e, AABB b) { return List.of(); }
  }

  static sun.misc.Unsafe U;
  static void set(Object o, Class<?> c, String f, Object v) throws Exception {
    Field fl = c.getDeclaredField(f); fl.setAccessible(true); fl.set(o, v);
  }

  static final String[] PALETTE = {
    "stone", "dirt", "glass", "oak_fence", "oak_fence_gate", "cobblestone_wall", "oak_slab", "oak_stairs", "oak_trapdoor",
    "ladder", "vine", "lava", "water", "fire", "cactus", "white_carpet", "snow", "cobweb", "sweet_berry_bush",
    "magma_block", "campfire", "cauldron", "soul_sand", "honey_block", "oak_door", "iron_door", "rail", "powder_snow",
    "ice", "iron_bars", "scaffolding", "cocoa", "big_dripleaf", "lily_pad", "oak_leaves", "stone", "stone", "dirt", "air", "air",
  };

  public static void main(String[] a) throws Exception {
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    Field uf = sun.misc.Unsafe.class.getDeclaredField("theUnsafe"); uf.setAccessible(true);
    U = (sun.misc.Unsafe) uf.get(null);
    long seed = Long.parseLong(a[0]);
    int n = Integer.parseInt(a[1]);
    Random r = new Random(seed);
    Block[] pal = new Block[PALETTE.length];
    for (int i = 0; i < pal.length; i++) {
      pal[i] = net.minecraft.core.registries.BuiltInRegistries.BLOCK.getValue(net.minecraft.resources.Identifier.withDefaultNamespace(PALETTE[i]));
    }
    for (int it = 0; it < n; it++) {
      Scene sc = (Scene) U.allocateInstance(Scene.class);
      sc.m = new HashMap<>();
      // 地形: y<=63 は石(ところどころ穴・段差)、その上にランダムな障害物
      int R = 16;
      int density = 3 + r.nextInt(25); // 障害物の割合(%)
      List<int[]> blocks = new ArrayList<>();
      for (int x = -R; x <= R; x++) for (int z = -R; z <= R; z++) {
        int h = 63;
        if (r.nextInt(100) < 8) h += r.nextInt(3) - 1; // 段差・穴
        for (int y = 60; y <= h; y++) put(sc, blocks, x, y, z, Blocks.STONE.defaultBlockState());
        for (int y = h + 1; y <= h + 3; y++) {
          if (r.nextInt(100) < density / (y - h)) {
            Block b = pal[r.nextInt(pal.length)];
            BlockState s = b.defaultBlockState();
            // 状態の向きなどをランダムに(状態の一覧から選ぶ)
            List<BlockState> all = b.getStateDefinition().getPossibleStates();
            s = all.get(r.nextInt(all.size()));
            if (!s.isAir()) put(sc, blocks, x, y, z, s);
          }
        }
      }
      int mx = r.nextInt(9) - 4, mz = r.nextInt(9) - 4;
      int tx = r.nextInt(31) - 15, tz = r.nextInt(31) - 15;
      int ty = 64;
      boolean canFloat = r.nextBoolean();
      // ブタの足元は空気にしておく
      for (int y = 64; y <= 66; y++) { sc.m.remove(BlockPos.asLong(mx, y, mz)); blocks.removeIf(b -> b[0] == mx && b[2] == mz && b[1] >= 64 && b[1] <= 66); }
      sc.m.put(BlockPos.asLong(mx, 63, mz), Blocks.STONE.defaultBlockState());
      put(sc, blocks, mx, 63, mz, Blocks.STONE.defaultBlockState());
      double px = mx + 0.5, py = 64, pz = mz + 0.5;
      int bx = mx, bz = mz;
      int rr = (int) (16.0f + 8);
      sc.cx0 = (bx - rr) >> 4; sc.cx1 = (bx + rr) >> 4; sc.cz0 = (bz - rr) >> 4; sc.cz1 = (bz + rr) >> 4;

      Pig pig = (Pig) U.allocateInstance(Pig.class);
      FL lv = (FL) U.allocateInstance(FL.class);
      set(pig, Entity.class, "level", lv);
      set(pig, Entity.class, "type", net.minecraft.world.entity.EntityTypes.PIG);
      set(pig, Entity.class, "position", new Vec3(px, py, pz));
      set(pig, Entity.class, "blockPosition", new BlockPos(mx, 64, mz));
      EntityDimensions dim = net.minecraft.world.entity.EntityTypes.PIG.getDimensions();
      set(pig, Entity.class, "dimensions", dim);
      set(pig, Entity.class, "bb", dim.makeBoundingBox(px, py, pz));
      set(pig, Entity.class, "onGround", true);
      set(pig, Entity.class, "fluidInteraction", new EntityFluidInteraction(Set.of()));
      set(pig, LivingEntity.class, "attributes", new AttributeMap(Pig.createAttributes().build()));
      set(pig, LivingEntity.class, "equipment", new net.minecraft.world.entity.EntityEquipment());
      set(pig, Entity.class, "passengers", com.google.common.collect.ImmutableList.of());
      {
        Field ff = Mob.class.getDeclaredField("DATA_MOB_FLAGS_ID"); ff.setAccessible(true);
        net.minecraft.network.syncher.EntityDataAccessor<Byte> acc = (net.minecraft.network.syncher.EntityDataAccessor<Byte>) ff.get(null);
        Field sf = Entity.class.getDeclaredField("DATA_SHARED_FLAGS_ID"); sf.setAccessible(true);
        net.minecraft.network.syncher.EntityDataAccessor<Byte> acc2 = (net.minecraft.network.syncher.EntityDataAccessor<Byte>) sf.get(null);
        net.minecraft.network.syncher.SynchedEntityData.DataItem<?>[] items = new net.minecraft.network.syncher.SynchedEntityData.DataItem<?>[Math.max(acc.id(), acc2.id()) + 1];
        items[acc.id()] = new net.minecraft.network.syncher.SynchedEntityData.DataItem<>(acc, (byte) 0);
        items[acc2.id()] = new net.minecraft.network.syncher.SynchedEntityData.DataItem<>(acc2, (byte) 0);
        java.lang.reflect.Constructor<net.minecraft.network.syncher.SynchedEntityData> c = net.minecraft.network.syncher.SynchedEntityData.class.getDeclaredConstructors().length > 0 ? (java.lang.reflect.Constructor<net.minecraft.network.syncher.SynchedEntityData>) net.minecraft.network.syncher.SynchedEntityData.class.getDeclaredConstructors()[0] : null;
        c.setAccessible(true);
        set(pig, Entity.class, "entityData", c.newInstance(pig, items));
      }
      Map<PathType, Float> mal = new EnumMap<>(PathType.class);
      mal.put(PathType.FIRE_IN_NEIGHBOR, 16.0f);
      mal.put(PathType.FIRE, -1.0f);
      set(pig, Mob.class, "pathfindingMalus", mal);
      WalkNodeEvaluator ev = new WalkNodeEvaluator();
      ev.setCanFloat(canFloat);
      PathFinder pf = new PathFinder(ev, 256);
      Path path = pf.findPath(sc, pig, Set.of(new BlockPos(tx, ty, tz)), 16.0f, 1, 1.0f);
      StringBuilder sb = new StringBuilder("PO ");
      sb.append(mx).append(' ').append(mz).append(' ').append(tx).append(' ').append(tz).append(' ').append(canFloat ? 1 : 0).append(' ');
      sb.append(blocks.size());
      for (int[] b : blocks) sb.append(' ').append(b[0]).append(',').append(b[1]).append(',').append(b[2]).append(',').append(b[3]);
      sb.append(" | ");
      if (path == null) sb.append("null");
      else {
        sb.append(path.canReach() ? 1 : 0).append(' ').append(Float.floatToIntBits(path.getDistToTarget())).append(' ').append(path.getNodeCount());
        for (int i = 0; i < path.getNodeCount(); i++) { Node nd = path.getNode(i); sb.append(' ').append(nd.x).append(',').append(nd.y).append(',').append(nd.z).append(',').append(nd.type.ordinal()); }
      }
      System.out.println(sb);
    }
  }

  static void put(Scene sc, List<int[]> blocks, int x, int y, int z, BlockState s) {
    sc.m.put(BlockPos.asLong(x, y, z), s);
    blocks.add(new int[]{x, y, z, Block.BLOCK_STATE_REGISTRY.getId(s)});
  }
}
