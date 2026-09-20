const { chromium } = require('../../frontend/node_modules/playwright');
const fs=require('fs'); const path=require('path');
(async()=>{
 const browser=await chromium.launch({executablePath:'C:/Program Files/Google/Chrome/Application/chrome.exe',headless:true});
 const page=await browser.newPage(); const pending=[];
 page.on('response',res=>{
  const address=res.url(); if(!address.startsWith('https://hero-sms.com/'))return;
  console.log(res.status(),address);
  if(res.status()===200 && (/\.js(?:\?|$)/.test(address)||/openapi|swagger|api-docs/.test(address))) {
   const task=res.body().then(body=>{if(body.length<10*1024*1024) fs.writeFileSync(path.join(__dirname,'browser-'+address.split('/').pop().replace(/[^A-Za-z0-9_.-]/g,'_')),body)}).catch(()=>{});pending.push(task);
  }
 });
 try { await page.goto('https://hero-sms.com/api',{waitUntil:'networkidle',timeout:35000}); }catch(error){console.log('navigation:',error.message.slice(0,160))}
 console.log('TITLE',await page.title());console.log('TEXT',(await page.locator('body').innerText()).slice(0,3000));
 await Promise.allSettled(pending);await browser.close();
})().catch(error=>{console.error(error.message);process.exit(1)});

