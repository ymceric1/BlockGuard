const {chromium}=require('playwright-core');
const assert=require('node:assert/strict');
const path=require('node:path');
const {pathToFileURL}=require('node:url');
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME_PATH,headless:true});
 try {
  for(const width of [360,980]){
   const page=await browser.newPage({viewport:{width,height:830}});
   page.setDefaultTimeout(4000);
   const errors=[];
   page.on('pageerror',e=>errors.push(e.message));
   await page.goto(pathToFileURL(path.resolve('out/BlockGuard-preview.html')).href);
   const click=(act,key='')=>page.locator('button[data-act="'+act+'"]'+(key?'[data-key="'+key+'"]':'')).first().click();
   const closed=()=>page.waitForSelector('#sheet',{state:'hidden'});
   await page.waitForSelector('#app-list .row');
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
   if(process.env.SNAPSHOTS)await page.screenshot({path:path.join(process.env.SNAPSHOTS,'ui-'+width+'.png')});
   await click('tab','templates');await click('template');
   await page.fill('#name','备份 <b>测试</b>');
   await page.selectOption('#base','2');await click('save-template');await closed();
   assert.equal(await page.locator('.tile').count(),5);
   await click('tab','apps');await page.fill('#query','10120');await click('app','10120');
   await page.selectOption('#tpl',{label:'备份 <b>测试</b>'});
   await page.locator('input[data-target=blocks][data-bit="1"]').click();
   await click('save-app'); await closed();
   await click('app','10120');
   assert(await page.locator('input[data-target=blocks][data-bit="1"]').isChecked());
   await click('reset','blocks');await click('save-app');await closed();
   assert.equal(await page.locator('#app-list b').count(),0);
   await click('tab','targets');await click('target');
   await page.selectOption('#kind','path');await page.fill('#name','测试目录');
   await page.fill('#path','/data/local/example');await click('save-target');await closed();
   assert.equal(await page.locator('#content .row').count(),5);
   await click('power');await click('accept');await page.waitForSelector('.hero.off');
   await click('power');await click('accept');await page.waitForSelector('.hero:not(.off)');
   await click('tab','logs');await click('settings');await click('dismiss');
   assert.deepEqual(errors,[]);
   await page.close();
   console.log('PASS WebUI',width);
  }
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
