// Package proto は Minecraft Java 版プロトコル(1.21.4 / 769)の読み書き。圧縮・暗号化なし。
package proto

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
)

const (
	Version         = "26.3"
	ProtocolVersion = 777
)

// --- 書き込み ---

type W struct{ bytes.Buffer }

func NewPacket(id int32) *W {
	w := &W{}
	w.VarInt(id)
	return w
}

func (w *W) VarInt(v int32) {
	u := uint32(v)
	for {
		if u&^0x7F == 0 {
			w.WriteByte(byte(u))
			return
		}
		w.WriteByte(byte(u&0x7F) | 0x80)
		u >>= 7
	}
}

func (w *W) VarLong(v int64) {
	u := uint64(v)
	for {
		if u&^0x7F == 0 {
			w.WriteByte(byte(u))
			return
		}
		w.WriteByte(byte(u&0x7F) | 0x80)
		u >>= 7
	}
}

func (w *W) String(s string) {
	w.VarInt(int32(len(s)))
	w.WriteString(s)
}

func (w *W) Bool(b bool) {
	if b {
		w.WriteByte(1)
	} else {
		w.WriteByte(0)
	}
}

func (w *W) U8(v uint8)    { w.WriteByte(v) }
func (w *W) I8(v int8)     { w.WriteByte(byte(v)) }
func (w *W) I16(v int16)   { binary.Write(w, binary.BigEndian, v) }
func (w *W) U16(v uint16)  { binary.Write(w, binary.BigEndian, v) }
func (w *W) I32(v int32)   { binary.Write(w, binary.BigEndian, v) }
func (w *W) U32(v uint32)  { binary.Write(w, binary.BigEndian, v) }
func (w *W) I64(v int64)   { binary.Write(w, binary.BigEndian, v) }
func (w *W) F32(v float32) { binary.Write(w, binary.BigEndian, math.Float32bits(v)) }
func (w *W) F64(v float64) { binary.Write(w, binary.BigEndian, math.Float64bits(v)) }
func (w *W) UUID(u [16]byte) {
	w.Write(u[:])
}

// Position はブロック座標(x 26bit, z 26bit, y 12bit)。
func (w *W) Position(x, y, z int) {
	v := (uint64(int64(x))&0x3FFFFFF)<<38 | (uint64(int64(z))&0x3FFFFFF)<<12 | (uint64(int64(y)) & 0xFFF)
	w.I64(int64(v))
}

// BitSet は 26.3 の BitSet(VarInt 長さ + リトルエンディアンのバイト列、末尾の 0 は省く)。
func (w *W) BitSet(words ...uint64) {
	var b []byte
	for _, v := range words {
		for k := 0; k < 8; k++ {
			b = append(b, byte(v>>(8*k)))
		}
	}
	for len(b) > 0 && b[len(b)-1] == 0 {
		b = b[:len(b)-1]
	}
	w.VarInt(int32(len(b)))
	w.Write(b)
}

// TextNBT はチャット文字列を「名前なし NBT の文字列タグ」として書く。
func (w *W) TextNBT(s string) {
	w.WriteByte(0x08)
	b := []byte(s)
	w.U16(uint16(len(b)))
	w.Write(b)
}

// TextNBTColor は色付きの文字列(compound: text, color)。
func (w *W) TextNBTColor(s, color string) {
	w.WriteByte(0x0A)
	nbtString(w, "text", s)
	nbtString(w, "color", color)
	w.WriteByte(0x00)
}

func nbtString(w *W, name, val string) {
	w.WriteByte(0x08)
	w.U16(uint16(len(name)))
	w.WriteString(name)
	w.U16(uint16(len(val)))
	w.WriteString(val)
}

// Frame は「長さ + 中身」の形にする。
func (w *W) Frame() []byte {
	body := w.Bytes()
	h := &W{}
	h.VarInt(int32(len(body)))
	return append(h.Bytes(), body...)
}

// --- 読み込み ---

var ErrTooBig = errors.New("パケットが大きすぎる")

// ReadFrame は1パケット分を読む(ID込みの中身を返す)。
func ReadFrame(r *bufio.Reader) ([]byte, error) {
	n, err := readVarInt(r)
	if err != nil {
		return nil, err
	}
	if n < 0 || n > 2<<20 {
		return nil, ErrTooBig
	}
	buf := make([]byte, n)
	_, err = io.ReadFull(r, buf)
	return buf, err
}

func readVarInt(r io.ByteReader) (int32, error) {
	var v uint32
	for i := 0; i < 5; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		v |= uint32(b&0x7F) << (7 * i)
		if b&0x80 == 0 {
			return int32(v), nil
		}
	}
	return 0, errors.New("VarInt が長すぎる")
}

// R はパケットの中身を読む。途中で足りなくなったら Err に記録して 0 を返す。
type R struct {
	b   []byte
	Err error
}

func NewR(b []byte) *R { return &R{b: b} }

func (r *R) need(n int) []byte {
	if r.Err != nil {
		return make([]byte, n)
	}
	if len(r.b) < n {
		r.Err = io.ErrUnexpectedEOF
		return make([]byte, n)
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}

func (r *R) VarInt() int32 {
	var v uint32
	for i := 0; i < 5; i++ {
		b := r.need(1)[0]
		v |= uint32(b&0x7F) << (7 * i)
		if b&0x80 == 0 {
			return int32(v)
		}
	}
	r.Err = errors.New("VarInt が長すぎる")
	return 0
}

func (r *R) String() string {
	n := r.VarInt()
	if n < 0 || n > 1<<16 {
		r.Err = errors.New("文字列が長すぎる")
		return ""
	}
	return string(r.need(int(n)))
}

func (r *R) Bool() bool   { return r.need(1)[0] != 0 }
func (r *R) U8() uint8    { return r.need(1)[0] }
func (r *R) I8() int8     { return int8(r.need(1)[0]) }
func (r *R) I16() int16   { return int16(binary.BigEndian.Uint16(r.need(2))) }
func (r *R) U16() uint16  { return binary.BigEndian.Uint16(r.need(2)) }
func (r *R) I32() int32   { return int32(binary.BigEndian.Uint32(r.need(4))) }
func (r *R) I64() int64   { return int64(binary.BigEndian.Uint64(r.need(8))) }
func (r *R) F32() float32 { return math.Float32frombits(binary.BigEndian.Uint32(r.need(4))) }
func (r *R) F64() float64 { return math.Float64frombits(binary.BigEndian.Uint64(r.need(8))) }
func (r *R) UUID() (u [16]byte) {
	copy(u[:], r.need(16))
	return
}

func (r *R) Position() (x, y, z int) {
	v := r.I64()
	x = int(v >> 38)
	y = int(v << 52 >> 52)
	z = int(v << 26 >> 38)
	return
}

func (r *R) Rest() []byte {
	v := r.b
	r.b = nil
	return v
}

// LpVec3 はバニラの LpVec3.write(速度などの小さいベクトルの詰め込み形式)。
func (w *W) LpVec3(x, y, z float64) {
	san := func(v float64) float64 {
		if math.IsNaN(v) {
			return 0
		}
		return math.Max(-1.7179869183e10, math.Min(1.7179869183e10, v))
	}
	x, y, z = san(x), san(y), san(z)
	absMax := func(a, b float64) float64 {
		if math.Abs(a) >= math.Abs(b) {
			return math.Abs(a)
		}
		return math.Abs(b)
	}
	m := absMax(x, absMax(y, z))
	if m < 3.051944088384301e-5 {
		w.U8(0)
		return
	}
	scale := int64(math.Ceil(m))
	cont := scale&3 != scale
	head := scale
	if cont {
		head = scale&3 | 4
	}
	pack := func(v float64) int64 { return int64(math.Floor((v/float64(scale)*0.5+0.5)*32766.0 + 0.5)) }
	v := head | pack(x)<<3 | pack(y)<<18 | pack(z)<<33
	w.U8(uint8(v))
	w.U8(uint8(v >> 8))
	w.I32(int32(v >> 16))
	if cont {
		w.VarInt(int32(scale >> 2))
	}
}

// Peek は残りのバイト列を(読み進めずに)返す。
func (r *R) Peek() []byte { return r.b }

// Skip は n バイト読み飛ばす。
func (r *R) Skip(n int) { r.need(n) }
