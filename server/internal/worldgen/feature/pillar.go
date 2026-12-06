package feature

func init() {
	featureTypes["single_block_pillar"] = parseSinglePillar
	featureTypes["projected_random_patchy_square"] = parsePatchySquare
}

// singlePillar は SingleBlockPillarFeature(玄武岩の柱など。1 方向に伸ばす)。
type singlePillar struct {
	block      stateProvider
	canReplace BlockPredicate
	dir        int
	chance     float32
	cap        *PlacedFeature
}

func parseSinglePillar(m map[string]any) Feature {
	p := &singlePillar{block: parseStateProvider(m["block"]), dir: dirIndex(m["direction"].(string)), chance: 1.0}
	p.canReplace = predFunc(func(*Region, Pos) bool { return true })
	if v, ok := m["can_replace"]; ok {
		p.canReplace = ParseBlockPredicate(v)
	}
	if v, ok := m["chance_to_continue"]; ok {
		p.chance = float32(asFloat(v))
	}
	if v, ok := m["cap_feature"]; ok {
		p.cap = loadPlacedRef(v)
	}
	return p
}

func (p *singlePillar) Place(reg *Region, r Random, origin Pos) bool {
	pos := origin
	for p.canReplace.Test(reg, pos) && r.NextFloat() < p.chance && !isOutside(pos.Y) {
		s, _ := p.block.state(reg, r, pos)
		reg.SetBlock(pos.X, pos.Y, pos.Z, s)
		pos = pos.Rel(p.dir)
	}
	pos = pos.Rel(opposite(p.dir))
	if p.cap != nil {
		placeNested(reg, p.cap, r, pos)
	}
	return true
}

// patchySquare は ProjectedRandomPatchySquare(地形に沿って落とした、まばらな正方形)。
type patchySquare struct {
	block   stateProvider
	through BlockPredicate
	size    IntProvider
	maxH    int32
}

func parsePatchySquare(m map[string]any) Feature {
	return &patchySquare{parseStateProvider(m["block"]), ParseBlockPredicate(m["project_through"]), ParseIntProvider(m["size"]), asInt(m["max_projection_height"])}
}

func (p *patchySquare) Place(reg *Region, r Random, origin Pos) bool {
	size := p.size.Sample(r)
	sq := size*size + 1
	for dx := -size; dx <= size; dx++ {
		for dz := -size; dz <= size; dz++ {
			d := abs32(dx) * abs32(dz)
			if r.NextIntN(sq) >= sq-d {
				continue
			}
			pos := origin.Add(dx, 0, dz)
			h := p.maxH
			for {
				if !p.through.Test(reg, pos.Below(1)) {
					break
				}
				pos = pos.Below(1)
				h--
				if h <= 0 {
					break
				}
			}
			if s, ok := p.block.state(reg, r, pos); ok {
				reg.SetBlock(pos.X, pos.Y, pos.Z, s)
			}
		}
	}
	return true
}
