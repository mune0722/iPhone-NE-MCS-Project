package anvil

import "fmt"

// ReadEntities は entities フォルダから 1 チャンクの Entities(モブの保存データ)を読む。無ければ nil。
func ReadEntities(worldDir string, cx, cz int) ([]any, error) {
	root, err := readChunkAt(EntitiesPath(worldDir, cx, cz), cx, cz)
	if err != nil || root == nil {
		return nil, err
	}
	l, _ := root["Entities"].([]any)
	return l, nil
}

// WriteEntities はチャンクごとの Entities を entities フォルダへ書く(空のチャンクも書いて、前の中身を消す)。
func WriteEntities(worldDir string, byChunk map[[2]int][]any) error {
	byRegion := map[[2]int]map[int][]byte{}
	for k, list := range byChunk {
		root := map[string]any{
			"DataVersion": int32(DataVersion),
			"Position":    []int32{int32(k[0]), int32(k[1])},
			"Entities":    list,
		}
		if list == nil {
			root["Entities"] = []any{}
		}
		b, err := compressChunk(root)
		if err != nil {
			return fmt.Errorf("entities (%d,%d): %w", k[0], k[1], err)
		}
		rk := [2]int{k[0] >> 5, k[1] >> 5}
		if byRegion[rk] == nil {
			byRegion[rk] = map[int][]byte{}
		}
		byRegion[rk][(k[0]&31)+(k[1]&31)*32] = b
	}
	for rk, upd := range byRegion {
		if err := mergeRegion(EntitiesPath(worldDir, rk[0]<<5, rk[1]<<5), upd); err != nil {
			return err
		}
	}
	return nil
}
