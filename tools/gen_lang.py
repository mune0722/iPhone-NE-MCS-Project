#!/usr/bin/env python3
"""サーバーのログ用に、バニラの en_us.json からサーバーが出す文言のキーだけを抜き出す。
使い方: python3 tools/gen_lang.py <en_us.json> server/internal/lang/en_us.json.gz"""
import gzip, json, sys
src, dst = sys.argv[1], sys.argv[2]
d = json.load(open(src, encoding='utf-8'))
prefixes = ('commands.', 'argument.', 'death.', 'multiplayer.', 'sleep.', 'chat.', 'gameMode.',
            'block.minecraft.bed.', 'block.minecraft.set_spawn', 'block.minecraft.spawn.', 'command.',
            'permissions.', 'container.', 'difficulty.', 'options.difficulty', 'parsing.', 'disconnect.',
            'mco.', 'arguments.', 'snbt.', 'particle.', 'clear.', 'attribute.', 'team.', 'scoreboard.', 'translation.test.', 'gamerule.', 'enchantment.', 'effect.', 'item.', 'block.', 'entity.', 'biome.', 'slot.', 'filled_map.', 'structure_block.', 'jigsaw_block.', 'advancements.', 'recipe.', 'stat.', 'stopwatch.')
out = {k: v for k, v in d.items() if k.startswith(prefixes) and not k.startswith(('mco.',))}
with gzip.open(dst, 'wt', encoding='utf-8') as f:
    json.dump(out, f, ensure_ascii=False, separators=(',', ':'), sort_keys=True)
print(len(out), 'keys')
