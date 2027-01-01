// Linux integration: a real Pi TUI on a pseudo-terminal, normal user input,
// and only a local SSE model fixture. No inherited provider config or Go core.
import assert from "node:assert/strict";
import {spawn,execFileSync} from "node:child_process";
import {createServer} from "node:http";
import {mkdtemp,mkdir,writeFile,rm} from "node:fs/promises";
import {join} from "node:path";
import {tmpdir} from "node:os";
import {setTimeout as delay} from "node:timers/promises";
import {fileURLToPath} from "node:url";
const root=fileURLToPath(new URL("../../",import.meta.url)),pi=join(root,"pi/verify/node_modules/.bin/pi");
const dir=await mkdtemp(join(tmpdir(),"attractor-auto-")),agent=join(dir,".pi/agent"),cwd=join(dir,"project");
let proc,output="",wires=[],address;
const local=createServer(async(req,res)=>{
 let n=0,b=[];for await(const c of req){if((n+=c.length)>256*1024){res.writeHead(413).end();return;}b.push(c);}
 wires.push(JSON.parse(Buffer.concat(b)));assert.equal(req.url,"/v1/chat/completions");
 const event=(delta,finish_reason)=>"data: "+JSON.stringify({id:"fixture",object:"chat.completion.chunk",created:1,model:"fixture",choices:[{index:0,delta,finish_reason}]})+"\n\n";
 res.writeHead(200,{"content-type":"text/event-stream"});res.end(event({role:"assistant"},null)+event({content:"FIXTURE_ACK_"+wires.length},null)+event({},"stop")+"data: [DONE]\n\n");
});
const wait=async(fn,id)=>{let until=Date.now()+20000;while(!fn()&&Date.now()<until){if(proc?.exitCode!=null)break;await delay(50);}assert(fn(),id+" | "+output.slice(-1900));};
try{
 await mkdir(agent,{recursive:true});await mkdir(cwd);
 await new Promise((ok,fail)=>{local.once("error",fail);local.listen(0,"127.0.0.1",ok);});
 address=local.address();
 const env={PATH:process.env.PATH,TERM:"xterm-256color",LANG:"C.UTF-8",HOME:dir,PI_CODING_AGENT_DIR:agent,PI_OFFLINE:"1",PI_BIN:pi};
 await writeFile(join(agent,"models.json"),JSON.stringify({providers:{local:{baseUrl:"http://127.0.0.1:"+address.port+"/v1",api:"openai-completions",apiKey:"synthetic-only",models:[{id:"fixture",name:"fixture",reasoning:false,input:["text"],contextWindow:32768,maxTokens:256,cost:{input:0,output:0,cacheRead:0,cacheWrite:0}}]}}}));
 execFileSync(pi,["install",root],{env,cwd,timeout:30000});
 proc=spawn("script",["-qefc",'stty rows 45 cols 170; exec "$PI_BIN" --offline --no-tools --no-context-files --no-mcp --no-approve --no-session --provider local --model fixture --thinking off',"/dev/null"],{env,cwd,stdio:["pipe","pipe","pipe"]});
 const collect=c=>{output=(output+c.toString()).slice(-120000);};
 proc.stdout.on("data",collect);proc.stderr.on("data",collect);proc.stdin.on("error",()=>{});
 await wait(()=>output.includes("auto:on"),"startup status");assert.equal(wires.length,0);
 const submit=async(text)=>{proc.stdin.write(text);await delay(140);proc.stdin.write("\r");};
 const turn=async(text,route)=>{
   const count=wires.length+1;await submit(text);
   await wait(()=>wires.length===count&&output.includes("FIXTURE_ACK_"+count),"response "+count);await delay(220);
   const w=wires.at(-1);assert.equal(w.model,"fixture");assert.deepEqual(w.tools??[],[]);
   const user=w.messages.at(-1);assert.equal(user.role,"user");assert.equal(typeof user.content==="string"?user.content:user.content.map(c=>c.text).join(""),text);
   const sys=w.messages.filter(m=>["system","developer"].includes(m.role)).map(m=>JSON.stringify(m.content)).join("");
   assert.equal((sys.match(/<attractor_workflow>/g)||[]).length,route?1:0);
   if(route){assert(sys.includes(route+":"));assert(!sys.includes(text),"raw request in system message");}
 };
 await turn("このバグを直して","fix");
 await turn("おはよう",null);
 await submit("/attractor auto off");await wait(()=>output.includes("auto:off"),"disable confirmation");
 await turn("Fix the parser",null);
 await submit("/attractor auto on");await wait(()=>output.includes("Attractor auto: on"),"enable confirmation");
 await submit("/attractor auto next review");await wait(()=>output.includes("override: review"),"override confirmation");
 await turn("Look at this change","review");await turn("Look at this change",null);
 assert.equal(wires.length,5);
 console.log("Pi TUI: 5 ordinary prompts, 5 loopback requests; Japanese fix + one-turn review routed; casual, off and post-override passed through. No additional requests.");
}finally{
 if(proc&&proc.exitCode===null){proc.stdin.end("\x03\x03");const child=proc;await Promise.race([new Promise(ok=>child.once("exit",ok)),delay(1500)]);if(proc.exitCode===null)proc.kill("SIGTERM");}
 local.closeAllConnections();await new Promise(ok=>local.close(ok));await rm(dir,{force:true,recursive:true});
}
