'use strict';
const fs=require('node:fs'),path=require('node:path');const {chromium}=require('playwright');
const BASE='http://127.0.0.1:12000',OUT=path.join(__dirname,'screens','verify');
async function seedConsent(ctx){await ctx.addInitScript(()=>{try{localStorage.setItem('vyzorix-analytics-consent',JSON.stringify({state:{consent:'accepted',bannerDismissed:true},version:0}));sessionStorage.setItem('vyzorix.booted','true')}catch{}})}
async function login(ctx,email,password){const api=ctx.request;const {csrf_token}=await (await api.get(`${BASE}/v1/auth/csrf-token`)).json();const r=await api.post(`${BASE}/v1/auth/login`,{headers:{'X-CSRF-Token':csrf_token,'Content-Type':'application/json'},data:{email,password}});if(!r.ok())throw new Error('login '+r.status());return r.json()}
async function shotHeading(page,name){const loc=page.getByText(name,{exact:true}).first();await loc.scrollIntoViewIfNeeded().catch(()=>{});await page.evaluate(()=>window.scrollBy(0,-80));await page.waitForTimeout(700);await page.screenshot({path:path.join(OUT,name+'.png'),animations:'disabled'});console.log('  wrote',name)}
(async()=>{
 fs.mkdirSync(OUT,{recursive:true});
 const b=await chromium.launch({executablePath:'/usr/bin/chromium',args:['--no-sandbox','--force-color-profile=srgb','--hide-scrollbars']});
 const ctx=await b.newContext({viewport:{width:1120,height:900},deviceScaleFactor:2,colorScheme:'dark'});
 await seedConsent(ctx); const info=await login(ctx,'demo2@vyzorix.local','Demo#2026Local'); const uid=info.user_id;
 const p=await ctx.newPage();
 await p.goto(`${BASE}/welcome`,{waitUntil:'domcontentloaded'});
 for(const [name,step,expect] of [['welcome-estate',1,'One console for the phones you already own.'],['welcome-control',3,'You are in control.']]){
   await p.evaluate(({uid,step})=>localStorage.setItem('vyzorix.onboarding',JSON.stringify({[uid]:{step,updatedAt:Date.now()}})),{uid,step});
   await p.reload({waitUntil:'domcontentloaded'});
   await p.waitForFunction(t=>document.body.innerText.includes(t),expect,{timeout:20000}).catch(()=>{});
   await p.waitForTimeout(1500);
   await p.screenshot({path:path.join(OUT,`${name}.png`),animations:'disabled'});
   console.log('  wrote',name);
 }
 await ctx.close();
 const anon=await b.newContext({viewport:{width:1440,height:1000},deviceScaleFactor:1,locale:'en-US'});
 await seedConsent(anon); const lp=await anon.newPage();
 await lp.goto(`${BASE}/`,{waitUntil:'networkidle',timeout:30000}); await lp.waitForTimeout(700);
 await shotHeading(lp,'landing-operate','Operate it like a server');
 await shotHeading(lp,'landing-deploy','Deploy with a signed pipeline');
 await shotHeading(lp,'landing-insight-provisioning','Why the phone in your drawer is a server');
 await shotHeading(lp,'landing-insight-alerts','Signed commands, step-up MFA, scoped grants');
 await anon.close(); await b.close();
})().catch(e=>{console.error('verify failed:',e);process.exit(1)});
