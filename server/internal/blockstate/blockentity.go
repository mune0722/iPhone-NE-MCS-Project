package blockstate

import (
	_ "embed"
	"strings"
)

// block_entities.txt は tools/blockentity-oracle(BlockEntityType.isValid)で書き出した「ブロック → ブロックエンティティの種類」。
//
//go:embed block_entities.txt
var rawBlockEntities string

var beType = func() map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(rawBlockEntities, "\n") {
		if f := strings.Fields(l); len(f) == 2 {
			m[f[0]] = f[1]
		}
	}
	return m
}()

// BlockEntityType は状態が持つブロックエンティティの種類(なければ "")。
func BlockEntityType(id uint16) string {
	if int(id) >= len(States) || !States[id].BlockEntity {
		return ""
	}
	return beType[States[id].Block]
}
