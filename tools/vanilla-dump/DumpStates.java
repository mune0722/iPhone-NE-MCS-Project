import com.google.gson.*;
import net.minecraft.SharedConstants;
import net.minecraft.core.BlockPos;
import net.minecraft.core.Direction;
import net.minecraft.core.registries.BuiltInRegistries;
import net.minecraft.server.Bootstrap;
import net.minecraft.world.level.EmptyBlockGetter;
import net.minecraft.world.level.block.Block;
import net.minecraft.world.level.block.state.BlockState;
import net.minecraft.world.level.material.FluidState;
import net.minecraft.world.phys.AABB;
import net.minecraft.world.phys.shapes.Shapes;
import net.minecraft.world.phys.shapes.VoxelShape;
import java.io.*;
import java.util.zip.GZIPOutputStream;

// 全ブロック状態の性質をバニラのコードから書き出す(出力はデータだけ)
public class DumpStates {
    static String face(VoxelShape s) {
        if (s.isEmpty()) return "E";
        if (Shapes.joinIsNotEmpty(Shapes.block(), s, net.minecraft.world.phys.shapes.BooleanOp.ONLY_FIRST)) return "P";
        return "F";
    }
    // 光の遮りの面の形(LightEngine.getOcclusionShape の結果)を、軸+面上の箱の並びで分類する。0 は空
    static final java.util.Map<String, Integer> CLS = new java.util.LinkedHashMap<>();
    static final java.util.List<VoxelShape> REP = new java.util.ArrayList<>();
    static final java.util.List<Integer> REP_AXIS = new java.util.ArrayList<>();

    static int faceClass(VoxelShape s, Direction d) {
        if (s.isEmpty()) return 0;
        int ax = d.getAxis().ordinal();
        java.util.List<String> bs = new java.util.ArrayList<>();
        for (AABB bb : s.toAabbs()) {
            double[] lo = {bb.minX, bb.minY, bb.minZ}, hi = {bb.maxX, bb.maxY, bb.maxZ};
            StringBuilder sb = new StringBuilder();
            for (int i = 0; i < 3; i++) if (i != ax) sb.append(String.format("%.5f-%.5f,", lo[i], hi[i]));
            bs.add(sb.toString());
        }
        java.util.Collections.sort(bs);
        String key = ax + ":" + String.join(";", bs);
        Integer id = CLS.get(key);
        if (id == null) {
            id = CLS.size() + 1;
            CLS.put(key, id);
            REP.add(s);
            REP_AXIS.add(ax);
        }
        return id;
    }

    public static void main(String[] a) throws Exception {
        SharedConstants.tryDetectVersion();
        Bootstrap.bootStrap();
        var g = EmptyBlockGetter.INSTANCE;
        var p = BlockPos.ZERO;
        JsonArray arr = new JsonArray();
        int errors = 0;
        for (BlockState st : Block.BLOCK_STATE_REGISTRY) {
            JsonObject o = new JsonObject();
            Block b = st.getBlock();
            o.addProperty("id", Block.getId(st));
            o.addProperty("block", BuiltInRegistries.BLOCK.getKey(b).toString());
            JsonObject props = new JsonObject();
            for (var pr : st.getProperties()) props.addProperty(pr.getName(), st.getValue(pr).toString().toLowerCase());
            o.add("props", props);
            o.addProperty("isDefault", st == b.defaultBlockState()); // ブロックの既定の状態か(保存では全部既定ならプロパティが省略される)
            o.addProperty("emit", st.getLightEmission());
            o.addProperty("damp", st.getLightDampening());
            o.addProperty("skyDown", st.propagatesSkylightDown());
            o.addProperty("occlude", st.canOcclude());
            o.addProperty("shapeLight", st.useShapeForLightOcclusion());
            o.addProperty("air", st.isAir());
            o.addProperty("liquid", st.liquid());
            o.addProperty("solid", st.isSolid());
            o.addProperty("signalSource", st.isSignalSource());
            o.addProperty("analog", st.hasAnalogOutputSignal());
            o.addProperty("randomTick", st.isRandomlyTicking());
            o.addProperty("push", st.getPistonPushReaction().name().toLowerCase());
            o.addProperty("lavaIgnites", st.ignitedByLava());
            o.addProperty("replaceable", st.canBeReplaced());
            o.addProperty("blockEntity", st.hasBlockEntity());
            o.addProperty("needsTool", st.requiresCorrectToolForDrops());
            o.addProperty("item", BuiltInRegistries.ITEM.getKey(b.asItem()).toString());
            FluidState fs = st.getFluidState();
            if (!fs.isEmpty()) {
                JsonObject f = new JsonObject();
                f.addProperty("type", BuiltInRegistries.FLUID.getKey(fs.getType()).toString());
                f.addProperty("amount", fs.getAmount());
                f.addProperty("source", fs.isSource());
                f.addProperty("falling", fs.getValue(net.minecraft.world.level.material.FlowingFluid.FALLING));
                o.add("fluid", f);
            }
            try {
                o.addProperty("hardness", st.getDestroySpeed(g, p));
                o.addProperty("conductor", st.isRedstoneConductor(g, p));
                o.addProperty("fullCollision", st.isCollisionShapeFullBlock(g, p));
                JsonArray boxes = new JsonArray();
                for (AABB bb : st.getCollisionShape(g, p).toAabbs()) {
                    JsonArray x = new JsonArray();
                    x.add(bb.minX); x.add(bb.minY); x.add(bb.minZ); x.add(bb.maxX); x.add(bb.maxY); x.add(bb.maxZ);
                    boxes.add(x);
                }
                o.add("collision", boxes);
                StringBuilder sturdy = new StringBuilder(), occ = new StringBuilder();
                for (Direction d : Direction.values()) {
                    sturdy.append(st.isFaceSturdy(g, p, d) ? '1' : '0');
                    occ.append(face(st.getFaceOcclusionShape(d)));
                }
                o.addProperty("sturdy", sturdy.toString()); // down,up,north,south,west,east
                o.addProperty("occFaces", occ.toString());
                // 光の遮りの面の形の分類(下,上,北,南,西,東の順、0=空)。useShapeForLightOcclusion でない状態は全部 0
                JsonArray cls = new JsonArray();
                for (Direction d : Direction.values())
                    cls.add(faceClass(net.minecraft.world.level.lighting.LightEngine.getOcclusionShape(st, d), d));
                o.add("occCls", cls);
                o.addProperty("signal", st.getOwnSignal(g, p));
            } catch (Throwable t) {
                errors++;
                o.addProperty("error", t.toString());
            }
            arr.add(o);
        }
        try (var w = new OutputStreamWriter(new GZIPOutputStream(new FileOutputStream(a[0])), "UTF-8")) {
            new GsonBuilder().create().toJson(arr, w);
        }
        System.out.println("states=" + arr.size() + " errors=" + errors);
        // 面の形の分類どうしが面を塞ぐか(Shapes.faceShapeOccludes そのまま)。同じ軸どうしだけ意味がある
        int n = REP.size() + 1;
        JsonObject ft = new JsonObject();
        ft.addProperty("n", n);
        JsonArray rows = new JsonArray();
        for (int i = 0; i < n; i++) {
            StringBuilder sb = new StringBuilder();
            for (int j = 0; j < n; j++) {
                VoxelShape x = i == 0 ? Shapes.empty() : REP.get(i - 1), y = j == 0 ? Shapes.empty() : REP.get(j - 1);
                boolean sameAxis = i == 0 || j == 0 || REP_AXIS.get(i - 1).equals(REP_AXIS.get(j - 1));
                sb.append(sameAxis && Shapes.faceShapeOccludes(x, y) ? '1' : '0');
            }
            rows.add(sb.toString());
        }
        ft.add("rows", rows);
        JsonArray axes = new JsonArray();
        axes.add(-1);
        for (int ax : REP_AXIS) axes.add(ax);
        ft.add("axis", axes);
        String out2 = a.length > 1 ? a[1] : "facetable.json.gz";
        try (var w = new OutputStreamWriter(new GZIPOutputStream(new FileOutputStream(out2)), "UTF-8")) {
            new GsonBuilder().create().toJson(ft, w);
        }
        System.out.println("faceClasses=" + n);
    }
}
