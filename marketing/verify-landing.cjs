'use strict';
const fs=require('node:fs'),path=require('node:path');const {chromium}=require('playwright');
const BASE='http://127.0.0.1:12000',OUT=path.join(__dirname,'screens','verify');
async function scrollToText(page,text,offset=120){
  const ok=await page.evaluate(({text,offset})=>{
    const els=[...document.querySelectorAll('*')].filter(e=>e.children.length===0 && e.textContent.trim()===text);
    const el=els[0]; if(!el) return false;
    window.scrollTo(0,Math.max(0,el.getBoundingClientRect().top+window.scrollY-offset)); return true;
  },{text,offset});
  await page.waitForTimeout(700); return ok;
}
(async()=>{
 fs.mkdirSync(OUT,{recursive:true});
 const b=await chromium.launch({executablePath:'/usr/bin/chromium',args:['--no-sandbox','--force-color-profile=srgb','--hide-scrollbars']});
 const ctx=await b.newContext({viewport:{width:1440,height:1000},deviceScaleFactor:1,locale:'en-US'});
 await ctx.addInitScript(()=>{try{localStorage.setItem('vyzorix-analytics-consent',JSON.stringify({state:{consent:'accepted',bannerDismissed:true},version:0}))}catch{}});
 const p=await ctx.newPage();
 await p.goto(`${BASE}/`,{waitUntil:'networkidle',timeout:30000}); await p.waitForTimeout(600);
 const shots=[['landing-operate','Operate it like a server'],['landing-deploy','Deploy with a signed pipeline'],['landing-insight-provisioning','Why the phone in your drawer is a server'],['landing-insight-alerts','Signed commands, step-up MFA, scoped grants']];
 for(const [name,text] of shots){const ok=await scrollToText(p,text);await p.screenshot({path:path.join(OUT,name+'.png'),animations:'disabled'});console.log(' ',name,ok?'ok':'NOT FOUND');}
 await b.close();
})().catch(e=>{console.error(e);process.exit(1)});
