import { Client } from './secondhand/node_modules/@modelcontextprotocol/sdk/dist/esm/client/index.js';
import { StdioClientTransport } from './secondhand/node_modules/@modelcontextprotocol/sdk/dist/esm/client/stdio.js';
import { writeFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';

const provider = process.argv[2] || 'secondhand';
const root = `/tmp/marketplace-mcp-audit/${provider}`;
const output = { provider, version: execFileSync('git', ['rev-parse', 'HEAD'], {cwd: root, encoding:'utf8'}).trim(), startedAt: new Date().toISOString(), origin: {latitude:37.7793, longitude:-122.419, source:'San Francisco Civic Center example'}, runs: [] };
const client = new Client({name:'marketplace-comparison',version:'1.0'}, {capabilities:{}});
const transport = new StdioClientTransport({ command:process.execPath,args:[`${root}/dist/index.js`],env:{PATH:process.env.PATH,MARKETPLACES:'facebook'},stderr:'pipe'});
let t = performance.now();
await client.connect(transport);
transport.stderr?.on('data', d => process.stderr.write(d));
output.startupMs = performance.now()-t;
output.tools = (await client.listTools()).tools;
const cases = provider === 'secondhand' ? [
  {query:'herman miller aeron',radiusMiles:2},
  {query:'herman miller aeron',radiusMiles:2,cacheRepeat:true},
  {query:'herman miller aeron',radiusMiles:10},
  {query:'herman miller aeron',radiusMiles:25},
  {query:'standing desk',radiusMiles:2},
  {query:'standing desk',radiusMiles:10},
  {query:'stroller',radiusMiles:2},
  {query:'stroller',radiusMiles:10},
] : [{query:'herman miller aeron'},{query:'standing desk'},{query:'stroller'}];
try {
 for (const spec of cases) {
  const {cacheRepeat,...params} = spec;
  const args = {...params,location:'San Francisco, CA',limit:20};
  t = performance.now();
  let result;
  try { result = await client.callTool({name:'search_marketplace',arguments:args},undefined,{timeout:60000}); }
  catch(e) { result={error:String(e)}; }
  const run={args,cacheRepeat:!!cacheRepeat,elapsedMs:performance.now()-t,result};
  output.runs.push(run);
  writeFileSync(`/tmp/marketplace-mcp-audit/${provider}-results.json`,JSON.stringify(output,null,2));
  const txt=result.content?.filter(c=>c.type==='text').map(c=>c.text).join('\n') || '';
  console.log(JSON.stringify({provider,args,cacheRepeat:!!cacheRepeat,ms:Math.round(run.elapsedMs),text:txt.slice(0,220),locations:txt.split('\n').filter(l=>l.includes('📍')||l.includes('Location:'))}));
 }
} finally { await client.close(); }
