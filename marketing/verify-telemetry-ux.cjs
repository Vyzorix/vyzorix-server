'use strict';
const fs=require('node:fs'),path=require('node:path');const {chromium}=require('playwright');
const BASE='http://127.0.0.1:12000',OUT=path.join(__dirname,'screens','verify-telemetry');
async function login(ctx){const api=ctx.request;const {csrf_token}=await (await api.get(`${BASE}/v1/auth/csrf-token`)).json();const r=await api.post(`${BASE}/v1/auth/login`,{headers:{'X-CSRF-Token':csrf_token,'Content-Type':'application/json'},data:{email:'admin@vyzorix.local',password:'Admin#2026Local'}});if(!r.ok())throw new Error('login '+r.status())}
async function scrollTo(page,sel,offset=110){await page.evaluate(({sel,offset})=>{const el=document.querySelector(sel);const m=document.querySelector('#pageContent');if(!el||!m)return;const y=el.getBoundingClientRect().top-m.getBoundingClientRect().top+m.scrollTop;m.scrollTop=Math.max(0,y-offset);},{sel,offset});await page.waitForTimeout(700)}
(async()=>{
 fs.mkdirSync(OUT,{recursive:true});
 const b=await chromium.launch({executablePath:'/usr/bin/chromium',args:['--no-sandbox','--force-color-profile=srgb','--hide-scrollbars']});
 const ctx=await b.newContext({viewport:{width:700,height:1500},deviceScaleFactor:1,isMobile:true,hasTouch:true,colorScheme:'dark'});
 await ctx.addInitScript(()=>{try{localStorage.setItem('vyzorix-analytics-consent',JSON.stringify({state:{consent:'accepted',bannerDismissed:true},version:0}));sessionStorage.setItem('vyzorix.booted','true')}catch{}});
 await login(ctx);const p=await ctx.newPage();
 await p.goto(`${BASE}/app/telemetry`,{waitUntil:'domcontentloaded'});
 await p.waitForSelector('h1',{state:'visible',timeout:20000});
 await p.waitForFunction(()=>document.querySelectorAll('svg.recharts-surface').length>0,null,{timeout:20000});
 await p.waitForTimeout(1800);
 await p.evaluate(()=>{const m=document.querySelector('#pageContent');if(m)m.scrollTop=0});
 await p.screenshot({path:path.join(OUT,'telemetry-top.png')});
 await scrollTo(p,'[aria-label="Estate snapshot heatmap"]');await p.screenshot({path:path.join(OUT,'telemetry-attention.png')});
 await scrollTo(p,'[aria-label$=" over time"]',80);await p.screenshot({path:path.join(OUT,'telemetry-charts.png')});
 await scrollTo(p,'#telemetry-spread',20);await p.screenshot({path:path.join(OUT,'telemetry-fleet.png')});
 await scrollTo(p,'[aria-label="Focus device"]',420);
 const cb=p.getByRole('combobox',{name:'Focus device'});await cb.click().catch(()=>{});await p.waitForTimeout(600);await p.screenshot({path:path.join(OUT,'telemetry-combobox.png')});
 await b.close();console.log('done');
})().catch(e=>{console.error(e);process.exit(1)});
