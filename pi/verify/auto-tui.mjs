// Linux integration: a real Pi TUI on a pseudo-terminal, normal user input,
// and only a local SSE model fixture. No inherited provider config or Go core.
import assert from "node:assert/strict";
import {spawn,execFileSync} from "node:child_process";
import {createServer} from "node:http";
import {mkdtemp,mkdir,readFile,writeFile,rm} from "node:fs/promises";
import {join} from "node:path";
import {tmpdir} from "node:os";
import {setTimeout as delay} from "node:timers/promises";
import {fileURLToPath} from "node:url";
const root=fileURLToPath(new URL("../../",import.meta.url)),pi=join(root,"pi/verify/node_modules/.bin/pi");
const dir=await mkdtemp(join(tmpdir(),"attractor-auto-")),agent=join(dir,".pi/agent"),cwd=join(dir,"project");
let proc,output="",wires=[],address;
let blocked,release;
const toolCalls=new Set();
const local=createServer(async(req,res)=>{
 let n=0,b=[];for await(const c of req){if((n+=c.length)>256*1024){res.writeHead(413).end();return;}b.push(c);}
 wires.push(JSON.parse(Buffer.concat(b)));assert.equal(req.url,"/v1/chat/completions");
 const event=(delta,finish_reason)=>"data: "+JSON.stringify({id:"fixture",object:"chat.completion.chunk",created:1,model:"fixture",choices:[{index:0,delta,finish_reason}]})+"\n\n";
 res.writeHead(200,{"content-type":"text/event-stream"});
 const nwire=wires.length;
 res.write(event({role:"assistant"},null));
 if(blocked===nwire) await new Promise(ok=>{release=ok;});
 if(toolCalls.has(nwire)){
   res.end(event({tool_calls:[{index:0,id:"read-fixture-"+nwire,type:"function",function:{name:"read",arguments:'{"path":"fixture.txt"}'}}]},null)+event({},"tool_calls")+"data: [DONE]\n\n");
 }else res.end(event({content:"FIXTURE_ACK_"+nwire},null)+event({},"stop")+"data: [DONE]\n\n");
});
const wait=async(fn,id)=>{let until=Date.now()+20000;while(!fn()&&Date.now()<until){if(proc?.exitCode!=null)break;await delay(50);}assert(fn(),id+" | "+output.slice(-1900));};
try{
 await mkdir(agent,{recursive:true});await mkdir(cwd);await writeFile(join(cwd,"fixture.txt"),"ATTRACTOR_FIXTURE_READ");
 await new Promise((ok,fail)=>{local.once("error",fail);local.listen(0,"127.0.0.1",ok);});
 address=local.address();
 const env={PATH:process.env.PATH,TERM:"xterm-256color",LANG:"C.UTF-8",HOME:dir,PI_CODING_AGENT_DIR:agent,PI_OFFLINE:"1",PI_BIN:pi};
 await writeFile(join(agent,"models.json"),JSON.stringify({providers:{local:{baseUrl:"http://127.0.0.1:"+address.port+"/v1",api:"openai-completions",apiKey:"synthetic-only",models:[{id:"fixture",name:"fixture",reasoning:false,input:["text"],contextWindow:32768,maxTokens:256,cost:{input:0,output:0,cacheRead:0,cacheWrite:0}}]}}}));
 execFileSync(pi,["install",root],{env,cwd,timeout:30000});
 env.PI_FIXTURE_SESSION=join(dir,"fixture.jsonl");
 const launch=async(extra="")=>{
   output="";
   proc=spawn("script",["-qefc",'stty rows 45 cols 170; exec "$PI_BIN" --offline --tools read --no-context-files --no-mcp --no-approve --session "$PI_FIXTURE_SESSION" --provider local --model fixture --thinking off'+extra,"/dev/null"],{env,cwd,stdio:["pipe","pipe","pipe"]});
   const collect=c=>{output=(output+c.toString()).slice(-120000);};
   proc.stdout.on("data",collect);proc.stderr.on("data",collect);proc.stdin.on("error",()=>{});
   await wait(()=>output.includes("auto:on"),"startup status");
 };
 await launch();assert.equal(wires.length,0);
 const submit=async(text)=>{proc.stdin.write(text);await delay(140);proc.stdin.write("\r");};
 const assertWire=(count,text,route,withTool=false)=>{
   const w=wires[count-1];assert.equal(w.model,"fixture");assert.deepEqual(w.tools?.map(t=>t.function.name),["read"]);
   if(withTool){
     const result=w.messages.at(-1);assert.equal(result.role,"tool");assert(JSON.stringify(result.content).includes("ATTRACTOR_FIXTURE_READ"));
   }
   const user=w.messages.findLast(m=>m.role==="user");assert.equal(user.role,"user");assert.equal(typeof user.content==="string"?user.content:user.content.map(c=>c.text).join(""),text);
   const sys=w.messages.filter(m=>["system","developer"].includes(m.role)).map(m=>JSON.stringify(m.content)).join("");
   assert.equal((sys.match(/<attractor_workflow>/g)||[]).length,route?1:0,"route on request "+count);
   if(route){assert(sys.includes(route+":"));assert(!sys.includes(text),"raw request in system message");}
 };
 const turn=async(text,route)=>{
   const count=wires.length+1;await submit(text);
   await wait(()=>wires.length===count&&output.includes("FIXTURE_ACK_"+count),"response "+count);await delay(220);
   assertWire(count,text,route);
 };
 const queued=async(origin,extra,key,queueLabel,readAfter=false)=>{
   const count=wires.length+1;blocked=count;release=null;
   await submit(origin);await wait(()=>wires.length===count&&typeof release==="function","request held");
   assertWire(count,origin,"fix");
   proc.stdin.write(extra);await delay(140);proc.stdin.write(key);
   await wait(()=>output.includes(queueLabel+extra),"queued input shown");
   assert.equal(wires.length,count,"no queued call before fixture release");
   if(readAfter)toolCalls.add(count+1);
   release();const final=count+(readAfter?2:1);await wait(()=>wires.length===final&&output.includes("FIXTURE_ACK_"+final),"queued response");await delay(220);
   assertWire(count+1,extra,null);
   if(readAfter)assertWire(final,extra,null,true);
   await submit("/attractor auto status");await wait(()=>output.includes("fix; observed tool starts before later input delivery: 0"),"no queued work attributed to original fix");
   assert.equal(wires.length,final);
 };
 await turn("このバグを直して","fix");
 await turn("おはよう",null);
 await turn("このメールの敬語を修正してください",null);
 await turn("履歴書の誤字を修正して",null);
 await turn("https://github.com/foo/bar/pull/34 をレビューして","review");
 await submit("/attractor auto off");await wait(()=>output.includes("auto:off"),"disable confirmation");
 await turn("Fix the parser",null);
 await submit("/attractor auto on");await wait(()=>output.includes("Attractor auto: on"),"enable confirmation");
 await submit("/attractor auto next review");await wait(()=>output.includes("override: review"),"override confirmation");
 await turn("Look at this change","review");await turn("Look at this change",null);
 // A normal request with a tool continuation retains its one recipe.
 const workCount=wires.length+1;toolCalls.add(workCount);await submit("Fix the parser error");
 await wait(()=>wires.length===workCount+1&&output.includes("FIXTURE_ACK_"+(workCount+1)),"tool response");await delay(220);
 assertWire(workCount,"Fix the parser error","fix");assertWire(workCount+1,"Fix the parser error","fix",true);
 await submit("/attractor auto status");await wait(()=>output.includes("fix; observed tool starts before later input delivery: 1"),"actual read attributed to routed goal");
 await queued("Fix the parser bug","Stop working and read the file","\r","Steering: ",true);
 await queued("Fix the parser crash","Tell me a joke","\r","Steering: ");
 await queued("Fix the parser crash","Review the code","\x1b\r","Follow-up: ");
 await turn("おはよう、また明日",null);
 assert.equal(wires.length,18);
 // Persisted transcript must not contain the request-time recipe. Resume after
 // a routed turn, not an unrelated turn that could mask stale system state.
 await turn("Fix the parser regression","fix");
 proc.stdin.write("\x04");
 await wait(()=>proc.exitCode!==null,"first session exits");
 assert(!(await readFile(env.PI_FIXTURE_SESSION,"utf8")).includes("<attractor_workflow>"));
 await launch();assert.equal(wires.length,19,"resume never dispatches");
 await turn("Tell me a joke about Pi",null);
 assert.equal(wires.length,20);
 proc.stdin.write("\x04");await wait(()=>proc.exitCode!==null,"resume session exits");
 // Test both explicit extension load orders with another extension's opaque
 // before_agent_start replacement. Use fresh disposable sessions for each.
 env.PI_TEST_ATTRACTOR=join(root,"pi/extension.mjs");
 env.PI_TEST_FORCE=join(dir,"force-native.mjs");
 await writeFile(env.PI_TEST_FORCE,'export default pi=>{pi.on("before_agent_start",()=>({systemPrompt:"FORCED_NATIVE_PROMPT"}));};');
 for(const [order,extensions] of [
   ["force-first",' --no-extensions -e "$PI_TEST_FORCE" -e "$PI_TEST_ATTRACTOR"'],
   ["attractor-first",' --no-extensions -e "$PI_TEST_ATTRACTOR" -e "$PI_TEST_FORCE"'],
 ]){
   env.PI_FIXTURE_SESSION=join(dir,order+".jsonl");
   await launch(extensions);
   await submit("/attractor auto next review");await wait(()=>output.includes("override: review"),"override armed in "+order);
   const count=wires.length+1;toolCalls.add(count);
   const text="Fix the parser failure";
   await submit(text);
   await wait(()=>wires.length===count+1&&output.includes("FIXTURE_ACK_"+(count+1)),"forced model responses in "+order);await delay(220);
   assertWire(count,text,null);assertWire(count+1,text,null,true);
   for(const w of wires.slice(count-1,count+1)){
     const sys=w.messages.filter(m=>["system","developer"].includes(m.role)).map(m=>m.content).join("");
     assert.equal(sys,"FORCED_NATIVE_PROMPT");
   }
   output="";
   await submit("/attractor auto status");await wait(()=>output.includes("Next override: review. Last projected route: none"),"forced prompt not attributed and override retained: "+order);
   proc.stdin.write("\x04");await wait(()=>proc.exitCode!==null,"forced session exits");
 }
 assert.equal(wires.length,24);
 console.log("Pi TUI: 20 ordinary prompts, 24 loopback requests (four native read-tool continuations); route Japanese fix/PR review and explicit override, skip writing/chat/off, remove guidance and stop attribution on steering/follow-up deliveries. Resume sends nothing; transcript has no recipe. Both registration orders of a full native prompt override preserve its exact wire text and report no projected route. No extra requests.");
}finally{
 release?.();
 if(proc&&proc.exitCode===null){proc.stdin.end("\x03\x03");const child=proc;await Promise.race([new Promise(ok=>child.once("exit",ok)),delay(1500)]);if(proc.exitCode===null)proc.kill("SIGTERM");}
 local.closeAllConnections();await new Promise(ok=>local.close(ok));await rm(dir,{force:true,recursive:true});
}
