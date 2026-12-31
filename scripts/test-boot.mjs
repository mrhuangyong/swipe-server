// Only execute on an isolated development/CI user account or with a fresh boot config.
import assert from 'node:assert/strict'
import {spawnSync} from 'node:child_process'
import {mkdtempSync,writeFileSync,rmSync,existsSync} from 'node:fs'
import {tmpdir,homedir} from 'node:os'
import {join,resolve,basename} from 'node:path'
import net from 'node:net'
const exe=resolve(process.argv[2]||('bin/dir-serve'+(process.platform==='win32'?'.exe':'')))
const root=mkdtempSync(join(tmpdir(),'swipe-boot-'))
writeFileSync(join(root,'1.txt'),'boot fixture')
const socket=net.createServer()
await new Promise((res,rej)=>{socket.once('error',rej);socket.listen(0,'127.0.0.1',res)})
const port=socket.address().port;await new Promise(res=>socket.close(res))
const p=String(port)
function cli(args,pass=true){const x=spawnSync(exe,args,{cwd:root,encoding:'utf8',timeout:30000,windowsHide:true});if(x.error)throw x.error;if(pass)assert.equal(x.status,0,x.stderr||x.stdout);else assert.notEqual(x.status,0);return x.stdout}
const row=(status,boot)=>new RegExp('^'+p+'\\s+'+status+'\\s+'+boot+'\\s+','m')
function verifyHook(expected){
 if(process.platform==='darwin'){assert.equal(existsSync(join(homedir(),'Library','LaunchAgents','io.github.mrhuangyong.swipe.boot.plist')),expected)}
 else if(process.platform==='linux'){const d=process.env.XDG_CONFIG_HOME||join(homedir(),'.config');assert.equal(existsSync(join(d,'systemd','user','default.target.wants','swipe-boot.service'))||existsSync(join(d,'autostart','swipe-boot.desktop')),expected)}
 else if(process.platform==='win32'){
  const script="$name='SwipeBoot-'+[System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value; if (Get-ScheduledTask -TaskName $name -ErrorAction SilentlyContinue) { Write-Output 'present' }"
  const r=spawnSync('powershell.exe',['-NoProfile','-NonInteractive','-Command',script],{encoding:'utf8',timeout:30000});assert.equal(r.status,0,r.stderr);assert.equal(r.stdout.includes('present'),expected)
 }
}
let running=false,booted=false
try{
 // Existing startup configurations belong to the user, not the test. Refuse to touch them.
 const initial=cli(['ls']);if(/^\d+\s+\S+\s+on\s+/m.test(initial))throw new Error('existing boot entries: run in an isolated user account')
 let out=cli(['--boot','-p',p,'--host','127.0.0.1','-t','启动素材','--download']);running=true;booted=true;assert.match(out,/已设置开机登录启动/);verifyHook(true)
 let ls=cli(['ls']);assert.match(ls,row('running','on'));assert.ok(ls.includes(basename(root)));assert.ok(ls.includes('启动素材'))
 cli(['stop',p]);running=false;assert.match(cli(['ls']),row('stopped','on'))
 cli(['-d','-p',p,'--host','127.0.0.1','-t','不匹配'],false)
 cli(['restore',p]);running=true;assert.match(cli(['ls']),row('running','on'));assert.match(cli(['restore',p]),/已运行/)
 const data=await fetch('http://127.0.0.1:'+p+'/api/list').then(r=>r.json());assert.equal(data.title,'启动素材');assert.equal(data.downloadAllowed,true)
 cli(['unboot',p]);booted=false;verifyHook(false);assert.match(cli(['ls']),row('running','off'))
 cli(['stop',p]);running=false
 cli(['-d','-p',p,'--host','127.0.0.1']);running=true;cli(['boot',p]);booted=true;verifyHook(true);assert.match(cli(['ls']),row('running','on'))
 cli(['stop',p]);running=false;cli(['unboot',p]);booted=false;verifyHook(false);assert.ok(!new RegExp('^'+p+'\\s+','m').test(cli(['ls'])))
 console.log('PASS boot without -d, system login hook, table path, saved stopped service, reserved port, restore, idempotence, unboot without stop')
} finally {
 // Only clean this test's own port; never stop all services.
 if(booted){try{cli(['unboot',p])}catch(e){console.error(e)}}
 if(running){try{cli(['stop',p])}catch(e){console.error(e)}}
 rmSync(root,{recursive:true,force:true})
}
