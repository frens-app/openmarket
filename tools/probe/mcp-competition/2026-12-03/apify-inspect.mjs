import { Client } from './maxai/node_modules/@modelcontextprotocol/sdk/dist/esm/client/index.js';
import { StreamableHTTPClientTransport } from './maxai/node_modules/@modelcontextprotocol/sdk/dist/esm/client/streamableHttp.js';
import { writeFileSync } from 'node:fs';
const c=new Client({name:'marketplace-public-interface-review',version:'1.0'},{capabilities:{}});
await c.connect(new StreamableHTTPClientTransport(new URL('https://mcp.apify.com?tools=fetch-actor-details&telemetry-enabled=false')));
const tools=await c.listTools();
writeFileSync('/tmp/marketplace-mcp-audit/apify-tools.json',JSON.stringify(tools,null,2));
for(const actor of ['memo23/facebook-marketplace-scraper-ppe','topapi/facebook-marketplace-search-api','apify/facebook-marketplace-scraper','curious_coder/facebook-marketplace']) {
 const result=await c.callTool({name:'fetch-actor-details',arguments:{actor,output:{inputSchema:true,stats:true,pricing:true,serverInterface:true}}});
 writeFileSync(`/tmp/marketplace-mcp-audit/${actor.replace('/','--')}-schema.json`,JSON.stringify(result,null,2));
 console.log(JSON.stringify({actor,result}));
}
await c.close();
