import assert from "node:assert/strict";
import {test} from "node:test";
import {autoRoute,registerAuto} from "../extension.mjs";
function host(preset){
  const hooks={},badge=[];
  const ctx={mode:"tui",hasUI:true,isIdle:()=>true,hasPendingMessages:()=>false,sessionManager:{getSessionId:()=>"one"},ui:{setStatus:(_key,text)=>badge.push(text)}};
  const api=registerAuto({on:(id,fn)=>{hooks[id]=fn;}},preset);
  const input=(text,other={})=>hooks.input({source:"interactive",text,...other},ctx);
  const start=(prompt,options={sections:{}},other={})=>{
    hooks.before_agent_start({prompt,messageType:"user",systemPromptOptions:options,...other},ctx);
    return options;
  };
  return {hooks,ctx,input,start,control:(...args)=>api.control(args,ctx),badge};
}
test("route fixed instructions; never lift request text into system context",()=>{
 for(const [text,route] of [["このバグを直して","fix"],["Review PR 42","review"],["描画を高速化して","perf"],["Implement --json","feature"],["接続失敗を調査して","investigate"],["bonjour",null],["Review this movie",null],["Add milk to my shopping list",null],["Can you fix the parser?","fix"],["What is a bug?",null],["/skill:fix hi",null],["!fix a",null],["Do not fix the tests",null],["Attractor everyday | fix",null]])assert.equal(autoRoute(text),route,text);
 const h=host("on"), text="fix the bug SECRET";
 h.hooks.session_start({},h.ctx);assert.match(h.badge.at(-1),/auto:on/);
 h.input(text);const options=h.start(text,{sections:{other:"preserve"},selectedTools:["read"]});
 assert.equal(options.sections.other,"preserve");assert.deepEqual(options.selectedTools,["read"]);assert.match(options.sections.attractor_workflow,/^fix:/);assert(!options.sections.attractor_workflow.includes("SECRET"));
 h.hooks.tool_execution_start();h.hooks.agent_settled();
 assert.match(h.control(),/fix; observed tool starts: 1; result not verified/);
 assert(!h.start(text).sections.attractor_workflow);
});
test("session settings and vetoes cannot leak into unrelated or queued turns",()=>{
 const h=host("off"), t="fix failure",no=()=>assert.equal(h.start(t).sections.attractor_workflow,undefined);
 h.input(t);no();h.control("on");
 for(const other of [{source:"extension"},{source:"rpc"},{images:[{}]},{streamingBehavior:"steer"},{streamingBehavior:"followUp"}]){h.input(t,other);no();}
 h.ctx.hasPendingMessages=()=>true;h.input(t);no();h.ctx.hasPendingMessages=()=>false;
 for(const m of ["rpc","print","json"]){h.ctx.mode=m;h.input(t);no();}
 h.ctx.mode="tui";h.input(t);assert(!h.start(t,undefined,{messageType:"custom"}).sections.attractor_workflow);no();
 h.input(t);assert(!h.start("transformed").sections.attractor_workflow);no();
 h.input(t);h.ctx.sessionManager.getSessionId=()=>"two";no();
 h.input(t);h.hooks.session_start({},h.ctx);no();
 h.control("on");h.control("next","review");h.input("/help");assert(!h.start("/help").sections.attractor_workflow);
 h.input("Read this change");assert.match(h.start("Read this change").sections.attractor_workflow,/^review:/);
 h.input("Read this change");assert(!h.start("Read this change").sections.attractor_workflow);
 h.input(t);assert.equal(h.start(t,{sections:{attractor_workflow:"existing"}}).sections.attractor_workflow,"existing");
 h.input(t);assert(!h.start(t,{forceSystemPrompt:"private",sections:{}}).sections.attractor_workflow);
 h.input(t);h.control("off");no();assert.match(h.badge.at(-1),/auto:off/);
});
