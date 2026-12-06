// ベッド関連のシステムメッセージ(translatable)を、実際の ComponentSerialization のストリームコーデックでバイト列にして書き出す。
// java -cp "$(cat /tmp/cp.txt):." MsgOracle   出力: "MSG <キー> <引数(整数をカンマ区切り、なければ ->)> <16進>"
import io.netty.buffer.ByteBuf;
import io.netty.buffer.Unpooled;
import net.minecraft.SharedConstants;
import net.minecraft.network.chat.Component;
import net.minecraft.network.chat.ComponentSerialization;
import net.minecraft.server.Bootstrap;

public class MsgOracle {
  static void emit(String key, Object... args) {
    ByteBuf b = Unpooled.buffer();
    ComponentSerialization.TRUSTED_CONTEXT_FREE_STREAM_CODEC.encode(b, Component.translatable(key, args));
    byte[] raw = new byte[b.readableBytes()];
    b.readBytes(raw);
    StringBuilder hex = new StringBuilder();
    for (byte x : raw) hex.append(String.format("%02x", x));
    StringBuilder as = new StringBuilder();
    for (Object o : args) as.append(as.length() > 0 ? "," : "").append(o);
    System.out.println("MSG " + key + " " + (args.length == 0 ? "-" : as) + " " + hex);
  }

  public static void main(String[] a) {
    SharedConstants.tryDetectVersion();
    Bootstrap.bootStrap();
    emit("sleep.skipping_night");
    emit("sleep.players_sleeping", 1, 3);
    emit("sleep.players_sleeping", 2, 2);
    emit("sleep.not_possible");
    emit("block.minecraft.set_spawn");
    emit("block.minecraft.bed.no_sleep");
    emit("block.minecraft.bed.too_far_away");
    emit("block.minecraft.bed.obstructed");
    emit("block.minecraft.bed.not_safe");
    emit("block.minecraft.bed.occupied");
  }
}
