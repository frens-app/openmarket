import {createRequire} from 'node:module';
import {readFileSync} from 'node:fs';
import {spawnSync} from 'node:child_process';
const require=createRequire(import.meta.url);
const puppeteer=require(process.env.PUPPETEER_MODULE || 'puppeteer-core');
const emit=(check,data={})=>console.log(JSON.stringify({check,...data}));
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
const params={count:24,cursor:null,scale:2,__relay_internal__pv__GHLShouldChangeMarketplaceSponsoredDataFieldNamerelayprovider:false,params:{bqf:{callsite:'COMMERCE_MKTPLACE_WWW',query:'desk'},browse_request_params:{commerce_enable_local_pickup:true,commerce_enable_shipping:false,commerce_search_and_rp_available:true,commerce_search_and_rp_category_id:[],commerce_search_and_rp_condition:null,commerce_search_and_rp_ctime_days:null,filter_location_latitude:37.7793,filter_location_longitude:-122.419,filter_price_lower_bound:0,filter_price_upper_bound:214748364700,filter_radius_km:5},custom_request_params:{browse_context:null,contextual_filters:[],referral_code:null,referral_ui_component:null,saved_search_strid:null,search_vertical:'C2C',seo_url:null,serp_landing_settings:{virtual_category_id:''},surface:'SEARCH',virtual_contextual_filters:[]}}};
const form=(doc,variables,name)=>new URLSearchParams({__user:'0',av:'0',__a:'1',__comet_req:'15',fb_api_caller_class:'RelayModern',fb_api_req_friendly_name:name,server_timestamps:'true',doc_id:doc,variables:JSON.stringify(variables)}).toString();
const searchForm=form('27212616558440397',params,'CometMarketplaceSearchContentPaginationQuery');
function records(raw){return raw.trim().replace(/^for \(;;\);/,'').split('\n').flatMap(s=>{try{return[JSON.parse(s)]}catch{return[]}})}
function errors(rs){return rs.flatMap(r=>r.errors || (r.error?[typeof r.error==='object'?r.error:{code:r.error,description:r.errorDescription,summary:r.errorSummary}]:[])).map(e=>Object.fromEntries(['code','message','summary','description','debug_info','severity','is_transient'].filter(k=>e[k]!==undefined).map(k=>[k,e[k]])))}
function walk(v,fn,path=''){if(!v||typeof v!=='object')return;fn(v,path);for(const[k,x]of Object.entries(v))walk(x,fn,path+'.'+k)}
function inspect(rs){const listings=new Map();let coords=0;const coordinatePaths=new Set();walk(rs,(v,path)=>{if(v.listing?.id&&v.listing?.marketplace_listing_title){listings.set(v.listing.id,v.listing)}if(v.marketplace_listing_title&&Number.isFinite(v.location?.latitude)&&Number.isFinite(v.location?.longitude)){coords++;coordinatePaths.add(path.replace(/\.\d+/g,'.[]')+'.location')}});return{listings:[...listings.values()],coordinates:coords,coordinatePaths:[...coordinatePaths].slice(0,8)}}
async function direct(body,path='/api/graphql/'){
 const start=performance.now();try{const r=await fetch('https://www.facebook.com'+path,{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded','Accept':'application/json','Accept-Language':'en-US,en;q=0.9','User-Agent':'OpenMarket/0.0.1 (iOS)'},body,redirect:'manual',signal:AbortSignal.timeout(15000)});const rs=records(await r.text());return{status:r.status,ms:Math.round(performance.now()-start),errors:errors(rs),records:rs}}catch(e){return{error:e.name,ms:Math.round(performance.now()-start),errors:[],records:[]}}
}
if(process.env.GO_PROBE){const r=spawnSync(process.env.GO_PROBE,['-test.run','^TestDiagnosticSearch$','-test.v'],{env:{...process.env,MCP_DIAGNOSTIC:'1'},encoding:'utf8',timeout:20000});console.log(r.stdout);emit('go_probe_exit',{code:r.status});}
// Separate attempts by more than the service's 60-second cooldown.
if(process.env.GO_PROBE){emit('cooldown',{seconds:65});await delay(65000)}
const browser=await puppeteer.launch({executablePath:process.env.CHROME_PATH||'/usr/bin/chromium',headless:true,args:['--no-sandbox','--disable-dev-shm-usage'],timeout:30000});
let seeds=[];
try{
 const context=await browser.createBrowserContext();const page=await context.newPage();await page.setExtraHTTPHeaders({'Accept-Language':'en-US,en;q=0.9'});
 const observed=[];const jobs=[];
 page.on('response',r=>{if(r.url().includes('/api/graphql')){const job=(async()=>{try{const request=r.request();const f=new URLSearchParams(request.postData()||'');const rs=records(await r.text());const x=inspect(rs);observed.push({operation:f.get('fb_api_req_friendly_name'),doc_id:f.get('doc_id'),status:r.status(),errors:errors(rs),listings:x.listings.length,coordinates:x.coordinates,coordinate_paths:x.coordinatePaths});if(!seeds.length&&x.listings.length)seeds=x.listings.map(l=>l.id)}catch{}})();jobs.push(job)}});
 const start=performance.now();let response;try{response=await page.goto('https://www.facebook.com/marketplace/sanfrancisco/search/?query=desk&radius=5',{waitUntil:'networkidle2',timeout:30000})}catch(e){emit('browser_navigation_error',{error:e.name})}
 const scripts=await page.$$eval('script[type="application/json"]',els=>els.map(e=>e.textContent));const roots=scripts.flatMap(s=>{try{return[JSON.parse(s)]}catch{return[]}});const embedded=inspect(roots);
 const ids=await page.$$eval('a[href*="/marketplace/item/"]',els=>[...new Set(els.map(e=>e.href.match(/\/marketplace\/item\/(\d+)/)?.[1]).filter(Boolean))]);if(!seeds.length)seeds=embedded.listings.map(l=>l.id);if(!seeds.length)seeds=ids;
 const cookieNames=(await context.cookies()).map(c=>c.name);const finalURL=new URL(page.url());
 emit('browser_search_page',{status:response?.status(),ms:Math.round(performance.now()-start),path:finalURL.pathname,visible_listing_links:ids.length,embedded_listings:embedded.listings.length,embedded_coordinates:embedded.coordinates,coordinate_paths:embedded.coordinatePaths,authenticated_cookie:cookieNames.includes('c_user')||cookieNames.includes('xs'),anonymous_cookie_names:cookieNames.filter(x=>!['c_user','xs'].includes(x))});
 await Promise.allSettled(jobs);emit('browser_observed_requests',{requests:observed});
 // One explicit, coordinate-controlled search through the anonymous browser context.
 const t=performance.now();const result=await page.evaluate(async body=>{try{const r=await fetch('https://www.facebook.com/api/graphql/',{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded'},body,credentials:'include',signal:AbortSignal.timeout(15000)});return{status:r.status,body:await r.text()}}catch(e){return{error:e.name,body:''}}},searchForm);
 const rs=records(result.body);const parsed=inspect(rs);emit('browser_context_search',{status:result.status,error:result.error,ms:Math.round(performance.now()-t),errors:errors(rs),listings:parsed.listings.length,coordinates:parsed.coordinates});
 if(parsed.listings.length)seeds=parsed.listings.map(l=>l.id);
 await context.close();
}finally{await browser.close()}
// Local-only, bounded location-batching capability test; no retries.
if(process.env.TEST_BATCH==='1'&&seeds.length>=2){
 await delay(3000);const base=JSON.parse(readFileSync(new URL('./core-variables.json',import.meta.url),'utf8'));const targets=seeds.slice(0,2);let usable=true;
 for(const id of targets){const r=await direct(form('38856723643971385',{...base,targetId:id},'MarketplacePDPContainerQuery'));const target=r.records.map(x=>x.data?.viewer?.marketplace_product_details_page?.target).find(Boolean);const hasLocation=Number.isFinite(target?.location?.latitude)&&Number.isFinite(target?.location?.longitude);emit('individual_location_control',{status:r.status,ms:r.ms,errors:r.errors,id_matched:target?.id===id,has_location:hasLocation});if(r.errors.length||!hasLocation){usable=false;break}await delay(2000)}
 if(usable){const queries=Object.fromEntries(targets.map((id,i)=>['o'+i,{doc_id:'38856723643971385',query_params:{...base,targetId:id}}]));const body=new URLSearchParams({__user:'0',av:'0',__a:'1',__comet_req:'15',fb_api_caller_class:'RelayModern',server_timestamps:'true',queries:JSON.stringify(queries)}).toString();const r=await direct(body,'/api/graphqlbatch/');let matched=0;walk(r.records,v=>{if(targets.includes(v.id)&&Number.isFinite(v.location?.latitude)&&Number.isFinite(v.location?.longitude))matched++});emit('batch_location_control',{status:r.status,ms:r.ms,errors:r.errors,matched_targets_with_coordinates:matched,expected:2});}
}else emit('batch_skipped',{reason:process.env.TEST_BATCH==='1'?'fewer_than_two_candidates':'not_enabled'});
emit('probe_complete');
