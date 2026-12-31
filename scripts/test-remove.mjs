// Remove-all is destructive to service registrations. Never test against the
// user's real registry. Native Windows startup-hook verification is CI only.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { createServer } from 'node:http'
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, rmSync, existsSync, symlinkSync, linkSync, copyFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve, delimiter } from 'node:path'

const windows = process.platform === 'win32'
const mac = process.platform === 'darwin'
assert.ok(!windows || process.env.CI === 'true', 'Windows native remove test requires an isolated CI account')
const exe = resolve(process.argv[2] || join('bin', windows ? 'dir-serve.exe' : 'dir-serve'))
const root = mkdtempSync(join(tmpdir(), 'dir-serve-remove-'))
const home = join(root, 'isolated-home')
const config = join(root, 'isolated-config')
const data = join(root, 'served-files')
const bin = join(root, 'test-bin')
for (const p of [home, config, data, bin]) mkdirSync(p)
const asset = join(data, 'keep.txt')
writeFileSync(asset, 'do not delete this file')
const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: config, APPDATA: config }
if (mac) {
  // Mac LaunchAgent registry files can be tested under a fake HOME; do not
  // call the real launchctl for this service label on the owner's account.
  writeFileSync(join(bin, 'launchctl'), '#!/bin/sh\nexit 1\n', { mode: 0o755 })
  env.PATH = bin + delimiter + env.PATH
}
if (process.platform === 'linux' && process.env.CI !== 'true') {
  writeFileSync(join(bin, 'systemctl'), '#!/bin/sh\nexit 1\n', { mode: 0o755 })
  env.PATH = bin + delimiter + env.PATH
}
const alias = join(bin, windows ? 'swipe.exe' : 'swipe')
if (windows) {
  try { linkSync(exe, alias) } catch { copyFileSync(exe, alias) }
} else symlinkSync(exe, alias)
const cli = (args, pass = true, command = exe) => {
  const r = spawnSync(command, args, { cwd: data, env, encoding: 'utf8', timeout: 45000, windowsHide: true })
  if (r.error) throw r.error
  if (pass) assert.equal(r.status, 0, r.stdout + r.stderr)
  else assert.notEqual(r.status, 0, r.stdout)
  return r.stdout
}
function hookExists() {
  if (mac) return existsSync(join(home, 'Library', 'LaunchAgents', 'io.github.mrhuangyong.swipe.boot.plist'))
  if (!windows) return existsSync(join(config, 'systemd', 'user', 'default.target.wants', 'swipe-boot.service')) || existsSync(join(config, 'autostart', 'swipe-boot.desktop'))
  const script = "$name='SwipeBoot-'+[System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value; if (Get-ScheduledTask -TaskName $name -ErrorAction SilentlyContinue) { Write-Output 'present' }"
  const r = spawnSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', script], { encoding: 'utf8', timeout: 30000 })
  assert.equal(r.status, 0, r.stderr)
  return r.stdout.includes('present')
}
const listen = async server => {
  await new Promise((res, rej) => { server.once('error', rej); server.listen(0, '127.0.0.1', res) })
  return String(server.address().port)
}
const unusedPort = async () => {
  const server = createServer()
  const p = await listen(server)
  await new Promise(r => server.close(r))
  return p
}
const foreign = createServer((req, res) => res.end('independent HTTP service'))
const foreignPort = await listen(foreign)
const owned = []
const booted = new Set()
try {
  assert.ok(!hookExists(), 'existing login hook: refuse to run destructive fixture')
  assert.match(cli(['ls']), /没有运行或配置自启动的 dir-serve 服务/)
  assert.equal(cli(['--version'], true, alias), cli(['--version']))
  cli(['remove'], false)
  cli(['remove', 'incorrect'], false)
  const start = async boot => {
    const p = await unusedPort()
    cli([boot ? '--boot' : '-d', '-p', p, '--host', '127.0.0.1'])
    owned.push(p)
    if (boot) booted.add(p)
    return p
  }
  const stoppedBoot = await start(true)
  const liveBoot = await start(true)
  const live = await start(false)
  assert.ok(hookExists())
  cli(['stop', stoppedBoot])
  const ls = cli(['ls'], true, alias)
  assert.match(ls, new RegExp('^' + stoppedBoot + '\\s+stopped\\s+on', 'm'))
  assert.match(ls, new RegExp('^' + liveBoot + '\\s+running\\s+on', 'm'))
  assert.match(ls, new RegExp('^' + live + '\\s+running\\s+off', 'm'))
  assert.match(cli(['remove', live]), /已停止并删除 1 个服务/)
  assert.ok(!new RegExp('^' + live + '\\s+', 'm').test(cli(['ls'])))
  assert.ok(hookExists())
  assert.match(cli(['remove', '-a']), /已停止并删除 2 个服务/)
  booted.clear()
  assert.ok(!hookExists())
  assert.match(cli(['ls']), /没有运行或配置自启动的 dir-serve 服务/)
  assert.match(cli(['restore']), /没有配置自启动的 dir-serve 服务/)
  assert.match(cli(['remove', '--all']), /已停止并删除 0 个服务/)
  assert.equal(readFileSync(asset, 'utf8'), 'do not delete this file')
  assert.match(cli(['logs', liveBoot]), /STOP port=/)
  assert.equal(await fetch('http://127.0.0.1:' + foreignPort).then(r => r.text()), 'independent HTTP service')
  for (const p of owned) await assert.rejects(fetch('http://127.0.0.1:' + p, { signal: AbortSignal.timeout(1500) }))
  console.log('PASS remove: isolated single/all, running and stopped boot entries, legacy alias registry, login hook removed, served files/logs and other HTTP service preserved')
} finally {
  // No blanket cleanup if setup failed; only our fixture ports.
  for (const p of owned) {
    try { cli(['stop', p], false) } catch {}
    if (booted.has(p)) { try { cli(['unboot', p], false) } catch {} }
  }
  await new Promise(r => foreign.close(r))
  rmSync(root, { recursive: true, force: true, maxRetries: 4, retryDelay: 200 })
}
