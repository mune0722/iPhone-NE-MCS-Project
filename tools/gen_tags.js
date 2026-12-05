// 1.21.4 の設定フェーズで送る tags パケットを作る。
// バニラのタグ定義は misode/mcmeta の 1.21.4-data(data/minecraft/tags)を使う。
//
//   git clone --depth 1 --branch 1.21.4-data https://github.com/misode/mcmeta /tmp/mcmeta
//   node tools/gen_tags.js /tmp/mcmeta server/internal/registry   (要: npm i minecraft-protocol minecraft-data)
const fs = require('fs')
const path = require('path')
const mc = require('minecraft-protocol')
const mcData = require('minecraft-data')

const [mcmeta, out] = process.argv.slice(2)
const md = mcData('1.21.4')
const codec = mcData('1.21.3').loginPacket.dimensionCodec
const tagRoot = path.join(mcmeta, 'data', 'minecraft', 'tags')

// レジストリ名 → (名前 → 数値ID)
const ids = {}
const byList = list => Object.fromEntries(list.map((n, i) => [n, i]))
ids.block = Object.fromEntries(md.blocksArray.map(b => ['minecraft:' + b.name, b.id]))
ids.item = Object.fromEntries(md.itemsArray.map(b => ['minecraft:' + b.name, b.id]))
ids.entity_type = Object.fromEntries(md.entitiesArray.map(b => ['minecraft:' + b.name, b.id]))
ids.fluid = byList(['minecraft:empty', 'minecraft:flowing_water', 'minecraft:water', 'minecraft:flowing_lava', 'minecraft:lava'])
// 動的レジストリは、こちらが registry_data で送った順番が ID になる(gen_registry.js の EXTRA と同じものを末尾に足す)
const EXTRA = { 'minecraft:worldgen/biome': ['minecraft:pale_garden'], 'minecraft:trim_material': ['minecraft:resin'] }
for (const key of Object.keys(codec)) {
  const reg = codec[key]
  ids[reg.id.replace('minecraft:', '')] = byList(reg.entries.map(e => e.key).concat(EXTRA[reg.id] || []))
}

function readTags (dir, prefix = '') {
  const tags = {}
  if (!fs.existsSync(dir)) return tags
  for (const f of fs.readdirSync(dir)) {
    const p = path.join(dir, f)
    if (fs.statSync(p).isDirectory()) Object.assign(tags, readTags(p, prefix + f + '/'))
    else if (f.endsWith('.json')) tags['minecraft:' + prefix + f.slice(0, -5)] = JSON.parse(fs.readFileSync(p)).values
  }
  return tags
}

function resolve (tags, name, seen = new Set()) {
  if (seen.has(name)) return []
  seen.add(name)
  const outIds = []
  for (const v of tags[name] || []) {
    const id = typeof v === 'string' ? v : v.id
    if (id.startsWith('#')) outIds.push(...resolve(tags, id.slice(1), seen))
    else outIds.push(id)
  }
  return outIds
}

const registries = [
  ['block', 'block'], ['item', 'item'], ['fluid', 'fluid'], ['entity_type', 'entity_type'],
  ['enchantment', 'enchantment'], ['worldgen/biome', 'worldgen/biome'], ['damage_type', 'damage_type'],
  ['banner_pattern', 'banner_pattern'], ['painting_variant', 'painting_variant'], ['instrument', 'instrument']
]
const packet = { tags: [] }
const summary = {}
let missing = 0
for (const [reg, dir] of registries) {
  const table = ids[reg]
  if (!table) { console.error('IDがない:', reg); continue }
  const tags = readTags(path.join(tagRoot, dir))
  const list = []
  for (const name of Object.keys(tags).sort()) {
    const entries = []
    for (const e of new Set(resolve(tags, name))) {
      if (e in table) entries.push(table[e])
      else missing++
    }
    list.push({ tagName: name, entries })
  }
  packet.tags.push({ tagType: 'minecraft:' + reg, tags: list })
  summary[reg] = list.length
}

const ser = mc.createSerializer({ state: 'configuration', isServer: true, version: '1.21.4' })
const buf = ser.createPacketBuffer({ name: 'tags', params: packet })
const len = []
let n = buf.length
do { let b = n & 0x7f; n >>>= 7; if (n) b |= 0x80; len.push(b) } while (n)
fs.writeFileSync(path.join(out, 'tags.bin'), Buffer.concat([Buffer.from(len), buf]))
console.log(JSON.stringify({ summary, skippedEntries: missing, bytes: buf.length }))
