// サーバーにボットを2体つないで動作確認する。
//   node tools/bot_test.js [host] [port]   (要: npm i mineflayer vec3)
const mineflayer = require('mineflayer')
const { Vec3 } = require('vec3')

const host = process.argv[2] || '127.0.0.1'
const port = +(process.argv[3] || 25565)
const results = []
const check = (name, ok, extra = '') => { results.push([name, ok]); console.log(`${ok ? 'OK' : 'NG'} ${name} ${extra}`) }
// prismarine-chunk は光の配列を 64bit のビッグエンディアンとして読むため、
// バニラ形式(1バイトに2個、下位4bitが先)で送った値を読むときは x を並べ替える必要がある。
const vx = x => (x & ~15) | (2 * (7 - ((x & 15) >> 1)) + (x & 1))
const blockLight = (bot, p) => bot.world.getBlockLight(new Vec3(vx(p.x), p.y, p.z))
const skyLight = (bot, p) => bot.world.getSkyLight(new Vec3(vx(p.x), p.y, p.z))
const sleep = ms => new Promise(r => setTimeout(r, ms))

function join (username) {
  return new Promise((resolve, reject) => {
    const bot = mineflayer.createBot({ host, port, username, version: '1.21.4', auth: 'offline' })
    bot.once('spawn', () => resolve(bot))
    bot.once('kicked', r => reject(new Error('kicked: ' + JSON.stringify(r))))
    bot.once('error', reject)
    setTimeout(() => reject(new Error('timeout')), 20000)
  })
}

async function main () {
  const a = await join('BotA')
  check('ログインしてスポーン', true, `位置 ${a.entity.position}`)
  await sleep(1500)

  const y = 28
  const lamp = a.blockAt(new Vec3(28, y, 18))
  check('レッドストーンでランプ点灯', lamp && lamp.name === 'redstone_lamp' && lamp.getProperties().lit === true, lamp && JSON.stringify(lamp.getProperties()))
  const dust = a.blockAt(new Vec3(18, y, 18))
  check('ダストに信号', dust && dust.name === 'redstone_wire' && +dust.getProperties().power === 15, dust && JSON.stringify(dust.getProperties()))
  const far = a.blockAt(new Vec3(27, y, 18))
  check('ダストの信号が減衰', far && +far.getProperties().power === 6, far && JSON.stringify(far.getProperties()))
  const torchLight = blockLight(a, new Vec3(24, y, 26))
  check('松明の位置の光が14(サーバー計算の光)', torchLight === 14, `blockLight=${torchLight}`)
  const sky = skyLight(a, new Vec3(24, y + 3, 24))
  check('空の光', sky === 15, `skyLight=${sky}`)
  const wheat = a.blockAt(new Vec3(18, y, 22))
  check('小麦がある', wheat && wheat.name === 'wheat', wheat && wheat.name)

  // 水が流れているか(段差の上の水源から)
  await sleep(4000)
  let water = 0
  for (let x = 22; x <= 34; x++) for (let z = 22; z <= 34; z++) for (let yy = y; yy <= y + 2; yy++) {
    const b = a.blockAt(new Vec3(x, yy, z)); if (b && b.name === 'water') water++
  }
  check('水が流れている', water > 5, `水ブロック ${water} 個`)

  // 2体目
  const b = await join('BotB')
  await sleep(1000)
  check('もう1体から BotA が見える', !!b.players.BotA && !!b.players.BotA.entity, '')

  // ブロック設置(BotA の足元近く)
  const target = new Vec3(20, y, 20)
  const before = a.blockAt(target.offset(0, 1, 0))
  await a.creative.setInventorySlot(36, new (require('prismarine-item')('1.21.4'))(a.registry.itemsByName.redstone_lamp.id, 1))
  a.setQuickBarSlot(0)
  await a.lookAt(target.offset(0.5, 1, 0.5))
  try { await a.placeBlock(a.blockAt(target), new Vec3(0, 1, 0)) } catch (e) { console.log('placeBlock:', e.message) }
  await sleep(1000)
  const placed = b.blockAt(target.offset(0, 1, 0))
  check('置いたブロックが他プレイヤーにも見える', placed && placed.name === 'redstone_lamp', `${before && before.name} → ${placed && placed.name}`)

  // レッドストーンブロックを隣に置いてランプを点ける
  await a.creative.setInventorySlot(37, new (require('prismarine-item')('1.21.4'))(a.registry.itemsByName.redstone_block.id, 1))
  a.setQuickBarSlot(1)
  const t2 = new Vec3(21, y, 20)
  try { await a.placeBlock(a.blockAt(t2), new Vec3(0, 1, 0)) } catch (e) { console.log('placeBlock2:', e.message) }
  await sleep(1000)
  const lamp2 = b.blockAt(target.offset(0, 1, 0))
  check('置いたランプが点灯(NPU で判定)', lamp2 && lamp2.getProperties().lit === true, lamp2 && JSON.stringify(lamp2.getProperties()))

  // 壊す
  try { await a.dig(a.blockAt(t2.offset(0, 1, 0)), true) } catch (e) { console.log('dig:', e.message) }
  await sleep(1000)
  const lamp3 = b.blockAt(target.offset(0, 1, 0))
  const gone = b.blockAt(t2.offset(0, 1, 0))
  check('壊したら消える', gone && gone.name === 'air', gone && gone.name)
  check('動力を外したらランプが消える', lamp3 && lamp3.getProperties().lit === false, lamp3 && JSON.stringify(lamp3.getProperties()))

  // チャット
  const got = new Promise(resolve => b.on('message', m => { if (String(m).includes('こんにちは')) resolve(true) }))
  a.chat('こんにちは')
  check('チャットが届く', await Promise.race([got, sleep(3000).then(() => false)]))

  // コマンド
  const st = new Promise(resolve => a.on('message', m => { if (String(m).includes('TPS')) resolve(String(m)) }))
  a.chat('/stats')
  const stats = await Promise.race([st, sleep(3000).then(() => '')])
  check('/stats', !!stats, stats)

  a.quit(); b.quit()
  await sleep(500)
  const ng = results.filter(r => !r[1]).length
  console.log(ng === 0 ? '全部OK' : `${ng} 個 NG`)
  process.exit(ng === 0 ? 0 : 1)
}

main().catch(e => { console.error('失敗:', e); process.exit(1) })
