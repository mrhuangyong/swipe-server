import {chromium} from 'playwright-core'
import assert from 'node:assert/strict'
const browser=await chromium.launch({executablePath:process.env.SWIPE_CHROME_PATH||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',headless:true,args:['--no-first-run']})
const page=await browser.newPage({viewport:{width:390,height:844},isMobile:true,hasTouch:true,acceptDownloads:true})
try {
 await page.goto(process.env.SWIPE_TEST_URL)
 await page.locator('[data-path="1.mp4"]').waitFor()
 assert.equal(await page.title(),await page.locator('.folder-head h1').innerText());assert.equal(await page.locator('.site-title').innerText(),await page.title())
 await page.locator('[data-path="1.mp4"]').click()
 assert.equal(await page.getByRole('link',{name:'下载',exact:true}).count(),0)
 assert.equal(await page.locator('video').getAttribute('controlslist'),'nodownload')
 await page.getByRole('button',{name:'返回文件列表'}).click()
 await page.locator('[data-path="25.bin"]').click()
 await page.getByText('浏览器无法直接预览，当前服务未启用下载',{exact:true}).waitFor()
 assert.equal(await page.getByRole('link',{name:'下载原文件'}).count(),0)
 await page.goto(process.env.SWIPE_TEST_ENABLED_URL)
 await page.locator('[data-path="1.mp4"]').waitFor()
 assert.equal(await page.title(),'我的素材库')
 assert.equal(await page.locator('.site-title').innerText(),'我的素材库')
 await page.locator('[data-path="1.mp4"]').click()
 await page.getByRole('link',{name:'下载',exact:true}).waitFor()
 assert.equal(await page.locator('video').getAttribute('controlslist'),null)
 const event=page.waitForEvent('download')
 await page.getByRole('link',{name:'下载',exact:true}).click()
 const file=await event
 assert.equal(file.suggestedFilename(),'1.mp4')
 await file.cancel()
 console.log('PASS browser download controls, default fallback, enabled attachment, custom tab and page title')
}finally{await browser.close()}
