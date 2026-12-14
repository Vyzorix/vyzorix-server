'use strict';
const fs=require('node:fs'),path=require('node:path');const {chromium}=require('playwright');
const BASE='http://127.0.0.1:12000',OUT=path.join(__dirname,'screens','socials');
(async()=>{
 fs.mkdirSync(OUT,{recursive:true});
 const b=await chromium.launch({executablePath:'/usr/bin/chromium',args:['--no-sandbox','--force-color-profile=srgb','--hide-scrollbars']});
 const pages=[['overview','/marketing/socials'],['meta','/marketing/socials/meta'],['facebook','/marketing/socials/meta/facebook']];
 for(const [vw,vh,tag] of [[1440,1000,''],[700,1500,'-mobile']]){
  const ctx=await b.newContext({viewport:{width:vw,height:vh},deviceScaleFactor:1,locale:'en-US'});
  await ctx.addInitScript(()=>{try{localStorage.setItem('vyzorix-analytics-consent',JSON.stringify({state:{consent:'accepted',bannerDismissed:true},version:0}));sessionStorage.setItem('vyzorix.booted','true')}catch{}});
  const p=await ctx.newPage();
  for(const [name,route] of pages){
   await p.goto(BASE+route,{waitUntil:'networkidle',timeout:30000});
   await p.waitForTimeout(700);
   await p.screenshot({path:path.join(OUT,`${name}${tag}-top.png`)});
   if(!tag) await p.screenshot({path:path.join(OUT,`${name}-full.png`),fullPage:true});
   console.log('  wrote',name+tag,'->',p.url().replace(BASE,''));
  }
  await ctx.close();
 }
 await b.close();
})().catch(e=>{console.error(e);process.exit(1)});
