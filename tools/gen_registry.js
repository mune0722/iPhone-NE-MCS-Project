// 1.21.4 の設定フェーズで送る registry_data パケットを、事前にバイト列にしておく。
// node tools/gen_registry.js <出力ディレクトリ>   (要: npm i minecraft-protocol minecraft-data)
const fs = require('fs')
const path = require('path')
const mc = require('minecraft-protocol')
const mcData = require('minecraft-data')

const VERSION = '1.21.4'
const out = process.argv[2]
const codec = mcData('1.21.3').loginPacket.dimensionCodec
const ser = mc.createSerializer({ state: 'configuration', isServer: true, version: VERSION })

function write (file, packets) {
  const parts = []
  for (const p of packets) {
    const buf = ser.createPacketBuffer(p)
    const len = Buffer.alloc(5)
    let n = buf.length, i = 0
    do { let b = n & 0x7f; n >>>= 7; if (n) b |= 0x80; len[i++] = b } while (n)
    parts.push(len.subarray(0, i), buf)
  }
  fs.writeFileSync(path.join(out, file), Buffer.concat(parts))
}

const full = []
const idsOnly = []
const info = {}
for (const key of Object.keys(codec)) {
  const reg = codec[key]
  full.push({ name: 'registry_data', params: reg })
  idsOnly.push({ name: 'registry_data', params: { id: reg.id, entries: reg.entries.map(e => ({ key: e.key })) } })
  info[reg.id] = reg.entries.map(e => e.key)
}
write('registry_full.bin', full)
write('registry_ids.bin', idsOnly)
const dim = info['minecraft:dimension_type']
const biome = info['minecraft:worldgen/biome']
console.log(JSON.stringify({
  overworldIndex: dim.indexOf('minecraft:overworld'),
  plainsIndex: biome.indexOf('minecraft:plains'),
  registries: Object.fromEntries(Object.entries(info).map(([k, v]) => [k, v.length]))
}))
