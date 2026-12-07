package command

// 組み込みの context_float_provider / context_int_provider の id(26.3 の jar の data/minecraft から)。
var builtinCtxFloatIds = map[string]bool{
	"minecraft:brewing/speed_default":           true,
	"minecraft:cooking/fast_speed_multiplier":   true,
	"minecraft:cooking/normal_speed_multiplier": true,
	"minecraft:cooking/speed_default":           true,
}

var builtinCtxIntIds = map[string]bool{
	"minecraft:brewing/uses_default":                      true,
	"minecraft:compostable/always_add_one":                true,
	"minecraft:compostable/low":                           true,
	"minecraft:compostable/low_medium":                    true,
	"minecraft:compostable/medium":                        true,
	"minecraft:compostable/medium_high":                   true,
	"minecraft:cooking/fast_burn_time_reduction_factor":   true,
	"minecraft:cooking/normal_burn_time_reduction_factor": true,
	"minecraft:cooking/time_bamboo":                       true,
	"minecraft:cooking/time_blaze_rod":                    true,
	"minecraft:cooking/time_boats":                        true,
	"minecraft:cooking/time_coal":                         true,
	"minecraft:cooking/time_coal_block":                   true,
	"minecraft:cooking/time_dried_kelp_block":             true,
	"minecraft:cooking/time_dry_plants":                   true,
	"minecraft:cooking/time_hanging_signs":                true,
	"minecraft:cooking/time_lava_bucket":                  true,
	"minecraft:cooking/time_roots":                        true,
	"minecraft:cooking/time_wood_blocks":                  true,
	"minecraft:cooking/time_wood_items_extra_small":       true,
	"minecraft:cooking/time_wood_items_large":             true,
	"minecraft:cooking/time_wood_items_small":             true,
	"minecraft:cooking/time_wood_slabs":                   true,
	"minecraft:cooking/time_wool":                         true,
	"minecraft:cooking/time_wool_carpets":                 true,
	"minecraft:cooking/time_wool_slabs":                   true,
}
