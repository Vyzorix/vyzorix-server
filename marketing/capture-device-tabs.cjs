'use strict';
const fs=require('node:fs'),path=require('node:path');const {chromium}=require('playwright');
const BASE='http://127.0.0.1:12000',OUT=path.join(__dirname,'screens','700','extra');
(async()=>{
 const b=await chromium.launch({executablePath:'/usr/bin/chromium',args:['--no-sandbox','--force-color-profile=srgb','--hide-scrollbars']});
 const ctx=await b.newContext({viewport:{width:700,height:1500},deviceScaleFactor:1,isMobile:true,hasTouch:true,colorScheme:'dark'});
 await ctx.addInitScript(()=>{try{localStorage.setItem('vyzorix-analytics-consent',JSON.stringify({state:{consent:'accepted',bannerDismissed:true},version:0}))}catch{}});
 const api=ctx.request;const {csrf_token}=await (await api.get(`${BASE}/v1/auth/csrf-token`)).json();
 await api.post(`${BASE}/v1/auth/login`,{headers:{'X-CSRF-Token':csrf_token,'Content-Type':'application/json'},data:{email:'admin@vyzorix.local',password:'Admin#2026Local'}});
 const info=await (await api.get(`${BASE}/v1/auth/me`).catch(()=>null))?.json?.().catch(()=>null);
 const est=await (await api.get(`${BASE}/v1/telemetry/estate`,{headers:{'X-Organization-ID':(await (await api.get(`${BASE}/v1/auth/me`)).json()).selected_organization?.id||''}})).json().catch(()=>({}));
 const id=(est.devices||[]).slice().sort((a,b)=>(b.risk_score||0)-(a.risk_score||0))[0]?.device_id||'';
 const p=await ctx.newPage();
 for(const [name,tab] of [['device-commands','commands'],['device-metrics','metrics'],['device-logs','logs']]){
  await p.goto(`${BASE}/app/devices/${id}?tab=${tab}`,{waitUntil:'domcontentloaded'});
  await p.waitForSelector('#pageContent h1,#pageContent h2',{state:'visible',timeout:12000}).catch(()=>{});
  await p.waitForLoadState('networkidle').catch(()=>{}); await p.waitForTimeout(2600);
  await p.evaluate(()=>{const m=document.querySelector('#pageContent');if(m)m.scrollTop=0;window.scrollTo(0,0)});
  await p.waitForTimeout(200);
  await p.screenshot({path:path.join(OUT,`${name}.png`),animations:'disabled'});
  console.log(' ',name,'ok');
 }
 await b.close();
})().catch(e=>{console.error(e);process.exit(1)});
