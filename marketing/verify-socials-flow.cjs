'use strict';
const fs=require('node:fs'),path=require('node:path');const {chromium}=require('playwright');
const BASE='http://127.0.0.1:12000',OUT=path.join(__dirname,'screens','socials-flow');
async function login(ctx){const api=ctx.request;const {csrf_token}=await (await api.get(`${BASE}/v1/auth/csrf-token`)).json();const r=await api.post(`${BASE}/v1/auth/login`,{headers:{'X-CSRF-Token':csrf_token,'Content-Type':'application/json'},data:{email:'admin@vyzorix.local',password:'Admin#2026Local'}});if(!r.ok())throw new Error('login '+r.status())}
async function ctxOf(b){const c=await b.newContext({viewport:{width:1280,height:900},deviceScaleFactor:1,locale:'en-US'});await c.addInitScript(()=>{try{localStorage.setItem('vyzorix-analytics-consent',JSON.stringify({state:{consent:'accepted',bannerDismissed:true},version:0}));sessionStorage.setItem('vyzorix.booted','true')}catch{}});return c}
(async()=>{
 fs.mkdirSync(OUT,{recursive:true});
 const b=await chromium.launch({executablePath:'/usr/bin/chromium',args:['--no-sandbox','--force-color-profile=srgb','--hide-scrollbars']});
 // logged-in in-app flow
 const c=await ctxOf(b);await login(c);const p=await c.newPage();
 await p.goto(BASE+'/app/marketing/socials',{waitUntil:'networkidle'});await p.waitForTimeout(900);
 await p.screenshot({path:path.join(OUT,'app-socials.png')});
 console.log('app socials ->',p.url().replace(BASE,''));
 await p.getByRole('button',{name:/Explore Meta/}).click();
 await p.waitForURL(/\/marketing\/socials\/meta/,{timeout:15000}).catch(()=>{});await p.waitForTimeout(900);
 await p.screenshot({path:path.join(OUT,'meta.png')});console.log('meta ->',p.url().replace(BASE,''));
 await p.getByText(/Open the Facebook guide/).click();
 await p.waitForURL(/\/marketing\/socials\/meta\/facebook/,{timeout:15000}).catch(()=>{});await p.waitForTimeout(900);
 await p.screenshot({path:path.join(OUT,'facebook.png')});console.log('facebook ->',p.url().replace(BASE,''));
 await c.close();
 // fresh direct meta should bounce to socials (login if signed out)
 const c2=await ctxOf(b);const p2=await c2.newPage();
 await p2.goto(BASE+'/marketing/socials/meta',{waitUntil:'networkidle'});await p2.waitForTimeout(1800);
 console.log('direct meta ends ->',p2.url().replace(BASE,''));
 await c2.close();
 // fresh direct facebook should bounce through meta -> socials
 const c3=await ctxOf(b);const p3=await c3.newPage();
 await p3.goto(BASE+'/marketing/socials/meta/facebook',{waitUntil:'networkidle'});await p3.waitForTimeout(1800);
 console.log('direct facebook ends ->',p3.url().replace(BASE,''));
 await c3.close();
 // public overview sets the marker and can open Meta
 const c4=await ctxOf(b);const p4=await c4.newPage();
 await p4.goto(BASE+'/marketing/socials',{waitUntil:'networkidle'});await p4.waitForTimeout(700);
 await p4.getByText(/Explore the Meta integration/).click();
 await p4.waitForURL(/\/marketing\/socials\/meta/,{timeout:15000}).catch(()=>{});await p4.waitForTimeout(700);
 console.log('public overview -> meta ->',p4.url().replace(BASE,''));
 await c4.close();
 await b.close();
})().catch(e=>{console.error(e);process.exit(1)});
