import {chromium} from 'playwright-core'
import assert from 'node:assert/strict'
const browser=await chromium.launch({executablePath:process.env.SWIPE_CHROME_PATH||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true,args:['--autoplay-policy=document-user-activation-required']})
const context=await browser.newContext({viewport:{width:390,height:844},isMobile:true,hasTouch:true})
// Model a browser rejecting audible autoplay before interaction, while leaving
// all muted playback and media decoding to the actual browser.
await context.addInitScript(()=>{
 const nativePlay=HTMLMediaElement.prototype.play
 let activated=false
 window.addEventListener('pointerdown',()=>activated=true,{capture:true})
 HTMLMediaElement.prototype.play=function(){
  if(this instanceof HTMLVideoElement&&!this.muted&&!activated)return Promise.reject(new DOMException('Autoplay requires interaction','NotAllowedError'))
  return nativePlay.call(this)
 }
})
const page=await context.newPage()
try{
 await page.goto(process.env.SWIPE_TEST_URL+'?file=1.mp4')
 await page.locator('.media-video').waitFor()
 await page.getByRole('button',{name:'开启视频声音'}).waitFor()
 await page.waitForFunction(()=>{const v=document.querySelector('.media-video');return v&&v.muted&&!v.paused&&v.currentTime>0})
 await page.getByRole('button',{name:'开启视频声音'}).click()
 await page.waitForFunction(()=>{const v=document.querySelector('.media-video');return v&&!v.muted})
 assert.equal(await page.getByRole('button',{name:'开启视频声音'}).count(),0)
 console.log('PASS audible autoplay refusal falls back to real muted playback; tap restores sound')
}finally{await browser.close()}
