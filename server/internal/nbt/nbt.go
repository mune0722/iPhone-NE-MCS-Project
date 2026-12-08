// Package nbt は NBT(Minecraft のバイナリ形式)の読み書き。値は Go の型にそのまま対応させる。
//
//	byte→int8 short→int16 int→int32 long→int64 float→float32 double→float64
//	byte配列→[]byte 文字列→string リスト→[]any コンパウンド→map[string]any
//	int配列→[]int32 long配列→[]int64
package nbt

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
)

const (
	tagEnd = iota
	tagByte
	tagShort
	tagInt
	tagLong
	tagFloat
	tagDouble
	tagByteArray
	tagString
	tagList
	tagCompound
	tagIntArray
	tagLongArray
)

type reader struct {
	r     *bufio.Reader
	depth int
}

func (d *reader) n(k int) ([]byte, error) {
	b := make([]byte, k)
	_, err := io.ReadFull(d.r, b)
	return b, err
}

func (d *reader) str() (string, error) {
	b, err := d.n(2)
	if err != nil {
		return "", err
	}
	s, err := d.n(int(binary.BigEndian.Uint16(b)))
	return string(s), err
}

func (d *reader) length() (int, error) {
	b, err := d.n(4)
	if err != nil {
		return 0, err
	}
	n := int(int32(binary.BigEndian.Uint32(b)))
	if n < 0 || n > 1<<24 {
		return 0, fmt.Errorf("長さがおかしい: %d", n)
	}
	return n, nil
}

func (d *reader) payload(t byte) (any, error) {
	switch t {
	case tagByte:
		b, err := d.n(1)
		return int8(b[0]), err
	case tagShort:
		b, err := d.n(2)
		return int16(binary.BigEndian.Uint16(b)), err
	case tagInt:
		b, err := d.n(4)
		return int32(binary.BigEndian.Uint32(b)), err
	case tagLong:
		b, err := d.n(8)
		return int64(binary.BigEndian.Uint64(b)), err
	case tagFloat:
		b, err := d.n(4)
		return math.Float32frombits(binary.BigEndian.Uint32(b)), err
	case tagDouble:
		b, err := d.n(8)
		return math.Float64frombits(binary.BigEndian.Uint64(b)), err
	case tagByteArray:
		n, err := d.length()
		if err != nil {
			return nil, err
		}
		return d.n(n)
	case tagString:
		return d.str()
	case tagList:
		d.depth++
		defer func() { d.depth-- }()
		if d.depth > 512 {
			return nil, errors.New("入れ子が深すぎる")
		}
		et, err := d.n(1)
		if err != nil {
			return nil, err
		}
		n, err := d.length()
		if err != nil {
			return nil, err
		}
		out := make([]any, 0, n)
		for i := 0; i < n; i++ {
			v, err := d.payload(et[0])
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case tagCompound:
		d.depth++
		defer func() { d.depth-- }()
		if d.depth > 512 {
			return nil, errors.New("入れ子が深すぎる")
		}
		m := map[string]any{}
		for {
			tt, err := d.n(1)
			if err != nil {
				return nil, err
			}
			if tt[0] == tagEnd {
				return m, nil
			}
			name, err := d.str()
			if err != nil {
				return nil, err
			}
			v, err := d.payload(tt[0])
			if err != nil {
				return nil, err
			}
			m[name] = v
		}
	case tagIntArray:
		n, err := d.length()
		if err != nil {
			return nil, err
		}
		b, err := d.n(4 * n)
		out := make([]int32, n)
		for i := range out {
			out[i] = int32(binary.BigEndian.Uint32(b[4*i:]))
		}
		return out, err
	case tagLongArray:
		n, err := d.length()
		if err != nil {
			return nil, err
		}
		b, err := d.n(8 * n)
		out := make([]int64, n)
		for i := range out {
			out[i] = int64(binary.BigEndian.Uint64(b[8*i:]))
		}
		return out, err
	}
	return nil, fmt.Errorf("知らないタグ %d", t)
}

// Read は名前付きのルート(ファイルの形式)を読む。
func Read(r io.Reader) (map[string]any, error) {
	d := &reader{r: bufio.NewReader(r)}
	t, err := d.n(1)
	if err != nil {
		return nil, err
	}
	if t[0] != tagCompound {
		return nil, fmt.Errorf("ルートがコンパウンドではない: %d", t[0])
	}
	if _, err := d.str(); err != nil {
		return nil, err
	}
	v, err := d.payload(tagCompound)
	if err != nil {
		return nil, err
	}
	return v.(map[string]any), nil
}

// --- 書き込み ---

// Mixed は型の混ざったリストを NBT に書ける形にする(1.21.5 からの書き方)。
// 全部同じ型ならそのまま、混ざっていればコンパウンド以外を {"": 値} に包む。
func Mixed(list []any) []any {
	if len(list) == 0 {
		return list
	}
	t0, _ := tagOf(list[0])
	same := true
	for _, v := range list[1:] {
		if t, _ := tagOf(v); t != t0 {
			same = false
			break
		}
	}
	if same {
		return list
	}
	out := make([]any, len(list))
	for i, v := range list {
		if m, ok := v.(map[string]any); ok {
			out[i] = m
		} else {
			out[i] = map[string]any{"": v}
		}
	}
	return out
}

func tagOf(v any) (byte, error) {
	switch v.(type) {
	case int8:
		return tagByte, nil
	case int16:
		return tagShort, nil
	case int32:
		return tagInt, nil
	case int64:
		return tagLong, nil
	case float32:
		return tagFloat, nil
	case float64:
		return tagDouble, nil
	case []byte:
		return tagByteArray, nil
	case string:
		return tagString, nil
	case []any:
		return tagList, nil
	case map[string]any:
		return tagCompound, nil
	case []int32:
		return tagIntArray, nil
	case []int64:
		return tagLongArray, nil
	}
	return 0, fmt.Errorf("NBT にできない型: %T", v)
}

func wstr(w *bufio.Writer, s string) {
	binary.Write(w, binary.BigEndian, uint16(len(s)))
	w.WriteString(s)
}

func wpayload(w *bufio.Writer, v any) error {
	switch x := v.(type) {
	case int8:
		w.WriteByte(byte(x))
	case int16, int32, int64, float32, float64:
		binary.Write(w, binary.BigEndian, x)
	case []byte:
		binary.Write(w, binary.BigEndian, int32(len(x)))
		w.Write(x)
	case string:
		wstr(w, x)
	case []any:
		et := byte(tagEnd)
		if len(x) > 0 {
			t, err := tagOf(x[0])
			if err != nil {
				return err
			}
			et = t
		}
		w.WriteByte(et)
		binary.Write(w, binary.BigEndian, int32(len(x)))
		for _, e := range x {
			if err := wpayload(w, e); err != nil {
				return err
			}
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys) // 毎回同じバイト列になるように
		for _, k := range keys {
			t, err := tagOf(x[k])
			if err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
			w.WriteByte(t)
			wstr(w, k)
			if err := wpayload(w, x[k]); err != nil {
				return err
			}
		}
		w.WriteByte(tagEnd)
	case []int32:
		binary.Write(w, binary.BigEndian, int32(len(x)))
		binary.Write(w, binary.BigEndian, x)
	case []int64:
		binary.Write(w, binary.BigEndian, int32(len(x)))
		binary.Write(w, binary.BigEndian, x)
	default:
		return fmt.Errorf("NBT にできない型: %T", v)
	}
	return nil
}

// Write は名前が空のルートとして書く(ファイルの形式)。
func Write(out io.Writer, root map[string]any) error {
	w := bufio.NewWriter(out)
	w.WriteByte(tagCompound)
	wstr(w, "")
	if err := wpayload(w, root); err != nil {
		return err
	}
	return w.Flush()
}

// WriteNetwork は名前のないルートとして書く(1.20.2 以降のネットワーク上の形式。チャットのコンポーネントなど)。
func WriteNetwork(out io.Writer, root map[string]any) error {
	w := bufio.NewWriter(out)
	w.WriteByte(tagCompound)
	if err := wpayload(w, root); err != nil {
		return err
	}
	return w.Flush()
}

// WriteNetworkAny は名前のないルートとして任意のタグを書く(1.20.2 以降のネットワーク形式。文字列のコンポーネントなど)。
func WriteNetworkAny(out io.Writer, v any) error {
	t, err := tagOf(v)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(out)
	w.WriteByte(t)
	if err := wpayload(w, v); err != nil {
		return err
	}
	return w.Flush()
}

// ReadNetworkAny は名前のないルートの任意のタグを読み、使ったバイト数も返す。
func ReadNetworkAny(b []byte) (any, int, error) {
	br := bytes.NewReader(b)
	bf := bufio.NewReader(br)
	d := &reader{r: bf}
	t, err := d.n(1)
	if err != nil {
		return nil, 0, err
	}
	v, err := d.payload(t[0])
	if err != nil {
		return nil, 0, err
	}
	return v, len(b) - br.Len() - bf.Buffered(), nil
}
