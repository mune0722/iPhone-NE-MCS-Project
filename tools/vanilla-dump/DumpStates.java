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
    }
}
