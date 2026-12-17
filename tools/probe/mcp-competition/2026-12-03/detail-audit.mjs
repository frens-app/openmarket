import { readFileSync, writeFileSync } from 'node:fs';
import { FacebookMarketplace } from './secondhand/dist/marketplaces/facebook/index.js';
const adapter = new FacebookMarketplace();
const search = JSON.parse(readFileSync('/tmp/marketplace-mcp-audit/secondhand-results.json','utf8'));
const text = search.runs[0].result.content.map(x=>x.text||'').join('\n');
const ids = [...text.matchAll(/🆔 (\d+)/g)].map(x=>x[1]);
const origin = search.origin;
function miles(a,b) {
 const rad=x=>x*Math.PI/180;
 const h=Math.sin(rad(b.latitude-a.latitude)/2)**2+Math.cos(rad(a.latitude))*Math.cos(rad(b.latitude))*Math.sin(rad(b.longitude-a.longitude)/2)**2;
 return 3958.8*2*Math.asin(Math.sqrt(h));
}
const center=await adapter.getLocation('San Francisco, CA');
const output={kind:'detail-coordinate-audit',note:'Uses the unmodified competitor adapter directly; these detail timings are not MCP round trips. Published points are approximate, not exact pickup locations.',origin,searchCenter:center,centerOffsetMiles:miles(origin,center),listings:[]};
const start=performance.now();
for(let i=0;i<ids.length;i+=3) {
 await Promise.all(ids.slice(i,i+3).map(async id=>{
  const t=performance.now();
  try {
   const detail=await adapter.getListingDetails(id);
   const {images,seller,description,...data}=detail;
   const row={...data,photos:images.length,hasDescription:!!description,elapsedMs:performance.now()-t,distanceFromOriginMiles:detail.locationCoords?miles(origin,detail.locationCoords):null,distanceFromSearchCenterMiles:detail.locationCoords?miles(center,detail.locationCoords):null};
   output.listings.push(row);
   console.log(JSON.stringify(row));
  } catch(e) {output.listings.push({id,error:String(e),elapsedMs:performance.now()-t});}
 }));
 writeFileSync('/tmp/marketplace-mcp-audit/detail-results.json',JSON.stringify(output,null,2));
}
output.totalElapsedMs=performance.now()-start;
writeFileSync('/tmp/marketplace-mcp-audit/detail-results.json',JSON.stringify(output,null,2));
console.log(JSON.stringify({center,centerOffsetMiles:output.centerOffsetMiles,totalMs:output.totalElapsedMs,count:output.listings.length,within2:output.listings.filter(x=>x.distanceFromOriginMiles!==null&&x.distanceFromOriginMiles<=2).length}));
