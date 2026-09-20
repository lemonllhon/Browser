const { chromium }=require('../../frontend/node_modules/playwright');const fs=require('fs');const path=require('path');
(async()=>{
 const browser=await chromium.launch({executablePath:'C:/Program Files/Google/Chrome/Application/chrome.exe',headless:true});const page=await browser.newPage();const pending=[];const statuses={};
 page.on('response',res=>{const u=res.url();if(!u.startsWith('https://hero-sms.com/'))return;statuses[res.status()]=(statuses[res.status()]||0)+1;if(res.status()===200&&(/\.js(?:\?|$)/.test(u)||/openapi|swagger|api-docs|docs\/api/.test(u))){console.log('READ',u);pending.push(res.body().then(b=>{if(b.length<10*1024*1024)fs.writeFileSync(path.join(__dirname,'browser-'+u.split('/').pop().replace(/[^A-Za-z0-9_.-]/g,'_')),b)}).catch(()=>{}))}});
 for(let i=0;i<2;i++){try{if(i===0)await page.goto('https://hero-sms.com/api',{waitUntil:'networkidle',timeout:25000});else await page.reload({waitUntil:'networkidle',timeout:25000});}catch(e){console.log('load',i,e.message.slice(0,100))}console.log('TEXT',i,(await page.locator('body').innerText()).slice(0,1500));}
 await Promise.allSettled(pending);console.log('STATUSES',statuses);await browser.close();
})().catch(e=>{console.error(e.message);process.exit(1)});
