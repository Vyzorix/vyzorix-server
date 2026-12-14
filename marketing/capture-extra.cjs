'use strict';
const fs = require('node:fs');
const path = require('node:path');
const { chromium } = require('playwright');
const BASE = process.env.APP_URL || 'http://127.0.0.1:12000';
const OUT = path.join(__dirname, 'screens', '700', 'extra');
const EMAIL = 'admin@vyzorix.local';
const PASSWORD = 'Admin#2026Local';
async function seedConsent(ctx){await ctx.addInitScript(()=>{try{localStorage.setItem('vyzorix-analytics-consent',JSON.stringify({state:{consent:'accepted',bannerDismissed:true},version:0}))}catch{}})}
async function login(ctx){const api=ctx.request;const {csrf_token}=await (await api.get(`${BASE}/v1/auth/csrf-token`)).json();const r=await api.post(`${BASE}/v1/auth/login`,{headers:{'X-CSRF-Token':csrf_token,'Content-Type':'application/json'},data:{email:EMAIL,password:PASSWORD}});if(!r.ok())throw new Error('login '+r.status());return r.json()}
(async()=>{
  fs.mkdirSync(OUT,{recursive:true});
  const b=await chromium.launch({executablePath:'/usr/bin/chromium',args:['--no-sandbox','--force-color-profile=srgb','--hide-scrollbars']});
  const ctx=await b.newContext({viewport:{width:700,height:1500},deviceScaleFactor:1,isMobile:true,hasTouch:true,locale:'en-US',colorScheme:'dark'});
  await seedConsent(ctx); const info=await login(ctx); const org=info?.selected_organization?.id;
  let deviceId='';
  try{const e=await (await ctx.request.get(`${BASE}/v1/telemetry/estate`,{headers:{'X-Organization-ID':org}})).json();const t=(e.devices||[]).slice().sort((a,b)=>(b.risk_score||0)-(a.risk_score||0))[0];deviceId=t?.device_id||''}catch{}
  const routes=[
    ['terminal-device', deviceId?`/app/terminal?tab=session&device=${deviceId}`:'/app/terminal?tab=session'],
    ['provisioning','/app/admin/provisioning/?tab=overview'],
    ['provisioning-getting-started','/app/admin/provisioning/?tab=getting-started'],
    ['alerts-rules','/app/alerts?tab=rules'],
  ];
  const page=await ctx.newPage();
  for(const [name,route] of routes){
    try{
      await page.goto(`${BASE}${route}`,{waitUntil:'domcontentloaded',timeout:25000});
      const acc=page.getByRole('button',{name:'Accept',exact:true}); if(await acc.count().catch(()=>0)) await acc.first().click({timeout:1200}).catch(()=>{});
      await page.waitForSelector('#pageContent h1, #pageContent h2',{state:'visible',timeout:12000}).catch(()=>{});
      await page.waitForLoadState('networkidle').catch(()=>{});
      await page.waitForTimeout(2600);
      await page.evaluate(()=>{const m=document.querySelector('#pageContent');if(m)m.scrollTop=0;window.scrollTo(0,0)});
      await page.waitForTimeout(250);
      const f=path.join(OUT,`${name}.png`); await page.screenshot({path:f,animations:'disabled'});
      const title=await page.evaluate(()=>(document.querySelector('#pageContent h1,#pageContent h2')?.textContent||'').trim());
      console.log(' ',name,page.url().replace(BASE,''),'—',title.slice(0,50));
    }catch(err){console.log(' ',name,'FAILED',err.message.split('\n')[0])}
  }
  await b.close();
})().catch(e=>{console.error(e);process.exit(1)});
