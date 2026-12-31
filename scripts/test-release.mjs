// Exercise publication idempotence without contacting GitHub.
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, rmSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { tmpdir } from 'node:os'
import { join, resolve, delimiter } from 'node:path'
const root = mkdtempSync(join(tmpdir(), 'dir-serve-publish-'))
const bin = join(root, 'bin')
mkdirSync(bin)
mkdirSync(join(root, 'release'))
for (let i = 0; i < 7; i++) writeFileSync(join(root, 'release', 'asset-' + i), 'fixture-' + i)
const files = Array.from({ length: 7 }, (_, i) => 'asset-' + i)
const hash = file => 'sha256:' + createHash('sha256').update(readFileSync(join(root, 'release', file))).digest('hex')
const assets = files.map(name => ({ name, digest: hash(name), state: 'uploaded' }))
const commit = 'a'.repeat(40)
const tag = 'v0.3.0'
const stateFile = join(root, 'state.json')
const program = resolve('scripts/publish-release.sh')
const mock = [
'#!/usr/bin/env node',
'const fs = require("node:fs"), path = require("node:path"), crypto = require("node:crypto");',
'const state = JSON.parse(fs.readFileSync(process.env.MOCK_STATE, "utf8"));',
'const save = () => fs.writeFileSync(process.env.MOCK_STATE, JSON.stringify(state));',
'const args = process.argv.slice(2);',
'const sha = process.env.HEAD_SHA; const die = m => { console.error(m); process.exit(1); };',
'if (args[0] === "api") { const tag = args[1].split("/").pop(); if (!state.tags[tag]) die("gh: Not Found (HTTP 404)"); console.log("commit\\t" + state.tags[tag]); process.exit(0); }',
'if (args[0] !== "release") die("Unexpected mock command");',
'const action = args[1], tag = args[2]; const old = state.releases[tag];',
'if (action === "view") { if (!old) die("release not found"); console.log(JSON.stringify(old)); process.exit(0); }',
'if (action === "create") { if (old) die("already exists"); state.releases[tag] = {tagName:tag, targetCommitish:sha, isDraft:true, assets:[]}; state.tags[tag]=sha; state.creates++; save(); if (state.failCreate) { state.failCreate=false; save(); die("HTTP 500"); } }',
'else if (action === "upload") { if (!old || !old.isDraft) die("upload must target draft"); for (const file of args.slice(3)) { const name=path.basename(file); if (old.assets.some(a=>a.name===name)) die("duplicate asset"); old.assets.push({name,digest:"sha256:"+crypto.createHash("sha256").update(fs.readFileSync(file)).digest("hex"),state:"uploaded"}); state.uploads++; save(); } }',
'else if (action === "edit") { if (!old || old.assets.length !== 7) die("incomplete"); old.isDraft=false; state.tags[tag]=sha; state.publishes++; save(); }',
'else die("unknown command");'
].join('\n') + '\n'
writeFileSync(join(bin, 'gh'), mock, { mode: 0o755 })
writeFileSync(join(bin, 'sleep'), '#!/bin/sh\nexit 0\n', { mode: 0o755 })
const env = { ...process.env, PATH: bin + delimiter + process.env.PATH, MOCK_STATE: stateFile, GH_REPO: 'fixture/repo', REF_TYPE: 'branch', REF_NAME: 'main', HEAD_SHA: commit, APP_VERSION: '0.3.0', RUN_NUMBER: '23' }
const test = (state, expected, chosen = tag) => {
  writeFileSync(stateFile, JSON.stringify({ creates: 0, uploads: 0, publishes: 0, ...state }))
  const r = spawnSync('bash', [program], { cwd: root, env, encoding: 'utf8', timeout: 30000 })
  if (r.error) throw r.error
  assert.equal(r.status, 0, r.stdout + r.stderr)
  assert.match(r.stdout, /Released /)
  const result = JSON.parse(readFileSync(stateFile, 'utf8'))
  assert.deepEqual([result.creates, result.uploads, result.publishes], expected)
  assert.equal(result.tags[chosen], commit)
  assert.equal(result.releases[chosen].isDraft, false)
  assert.equal(result.releases[chosen].assets.length, 7)
}
try {
  test({ tags: { [tag]: commit }, releases: {} }, [1, 7, 1])
  test({ tags: { [tag]: commit }, releases: { [tag]: { tagName: tag, targetCommitish: commit, isDraft: true, assets: assets.slice(0, 3) } } }, [0, 4, 1])
  test({ tags: { [tag]: commit }, releases: { [tag]: { tagName: tag, targetCommitish: commit, isDraft: false, assets } } }, [0, 0, 0])
  test({ tags: {}, releases: {}, failCreate: true }, [1, 7, 1])
  test({ tags: { [tag]: 'b'.repeat(40) }, releases: {} }, [1, 7, 1], tag + '-build.23')
  console.log('PASS release: matching tag reuse, incomplete draft resume, complete release untouched, HTTP 500 retry, different-commit fallback')
} finally { rmSync(root, { recursive: true, force: true }) }
