// Browser regression test for the grouped sidebar. Use a mocked DBX bridge;
// nothing connects to Portainer. Run: node tools/verify-stack-layout.cjs
const assert = require("node:assert/strict");
const {pathToFileURL} = require("node:url");
const path = require("node:path");
const {chromium} = require("playwright");

(async () => {
  const browser = await chromium.launch({headless:true, ...(process.env.CHROMIUM_PATH ? {executablePath:process.env.CHROMIUM_PATH} : {})});
  try {
    const page = await browser.newPage({viewport:{width:1100,height:560}});
    await page.addInitScript(() => {
      const services = Array.from({length:8},(_,i) => ({
        name:"demo_service_"+i,
        tasks:Array.from({length:5},(_,j) => ({
          id:"task-"+i+"-"+j,
          state:j===0?"running":"complete",
          containerId:(i*5+j+1).toString(16).padStart(64,"0"),
          node:"test-worker",slot:1,updatedAt:"2026-01-01T00:00:00Z"
        }))
      }));
      const containers = services.flatMap(service => service.tasks.map(task => ({
        id:task.containerId,taskId:task.id,service:service.name,stack:"demo",name:task.id,
        state:task.state,image:"test:latest",node:"test-worker"
      })));
      let inspections = 0;
      window.dbxPlugin = {
        ready:Promise.resolve(),locale:"en",context:{connectionId:"fixture"},
        request:async()=>({}),
        invoke: async(method,params) => {
          if(method==="portainer/endpoints") return {items:[{id:11,name:"Test",type:2,status:1}]};
          if(method==="portainer/containers") return {items:containers};
          if(method==="portainer/stacks") return {items:[{id:1,name:"demo",typeLabel:"swarm",managed:true,services:8,containers:40,running:8}],containerItems:containers};
          if(method==="portainer/stackServices") return {items:services};
          if(method==="portainer/inspect") {
            if (++inspections === 1) throw new Error("Mock inspect failure");
            const c=containers.find(item=>item.id===params.containerId);
            return {id:c.id,name:c.name,state:c.state,canContainerActions:false};
          }
          throw new Error("Unexpected mock RPC: "+method);
        }
      };
    });
    await page.goto(pathToFileURL(path.resolve(__dirname,"../ui/index.html")).href);
    await page.waitForFunction(()=>document.querySelectorAll("#items > .card").length===40);
    await page.locator("#view-stacks").click();
    await page.locator("#items .stack-name").filter({hasText:"demo"}).click();
    await page.waitForFunction(()=>document.querySelectorAll("#items .task-row").length===40);
    // Expand every service, then force a viewport smaller than the total list.
    for (let i=0;i<8;i++) await page.locator(".service-group summary").nth(i).click();
    await page.waitForFunction(()=>document.querySelectorAll(".service-group details[open]").length===8);
    const geometry = await page.evaluate(()=>{
      const list=document.getElementById("items");
      return {
        scrollHeight:list.scrollHeight,clientHeight:list.clientHeight,
        groups:[...list.querySelectorAll(".service-group")].map(group=>{
          const children=[...group.querySelectorAll(".task-row")];
          return {count:children.length,lastInside:children.at(-1).getBoundingClientRect().bottom<=group.getBoundingClientRect().bottom+1};
        })
      };
    });
    assert.equal(geometry.groups.length,8);
    for(const group of geometry.groups){assert.equal(group.count,5);assert(group.lastInside,"expanded task was clipped");}
    assert(geometry.scrollHeight>geometry.clientHeight*2,"sidebar must scroll, not compress groups");
    await page.locator("#items").evaluate(el=>el.scrollTop=0);
    await page.locator("#items").hover();
    await page.mouse.wheel(0,650);
    await page.waitForFunction(()=>document.getElementById("items").scrollTop>300);
    // Click a task already inside viewport and verify that selection doesn't jump to top.
    const visibleIndex=await page.evaluate(()=>{
      const box=document.getElementById("items").getBoundingClientRect();
      return [...document.querySelectorAll(".task-row")].findIndex(row=>{
        const r=row.getBoundingClientRect();return r.top>=box.top+5&&r.bottom<=box.bottom-5;
      });
    });
    assert(visibleIndex>=0);
    const before=await page.locator("#items").evaluate(el=>el.scrollTop);
    await page.locator(".task-row").nth(visibleIndex).click();
    await page.waitForFunction(()=>document.querySelector(".task-row.selected"));
    assert.equal(await page.locator(".service-group details[open]").count(),8);
    const after=await page.locator("#items").evaluate(el=>el.scrollTop);
    assert(Math.abs(before-after)<3,"selecting a task changed scroll position");
    await page.locator(".container-action-message").filter({hasText:"Could not load container state: Mock inspect failure"}).waitFor({state:"visible"});
    await page.getByRole("button",{name:"Retry Inspect"}).click();
    await page.waitForFunction(()=>document.querySelector(".container-action-message")?.textContent.includes("Actions disabled"));
    assert.equal(await page.getByRole("button",{name:"Retry Inspect"}).count(),0);
    // Scroll to the bottom and verify the final task is reachable, even after narrowing the window.
    await page.setViewportSize({width:780,height:390});
    await page.locator("#items").evaluate(el=>el.scrollTop=el.scrollHeight);
    const lastVisible=await page.evaluate(()=>{
      const list=document.getElementById("items").getBoundingClientRect();
      const last=document.querySelectorAll(".task-row").item(39).getBoundingClientRect();
      return last.top>=list.top&&last.bottom<=list.bottom+1;
    });
    assert(lastVisible,"final task cannot be reached in narrow workbench");
    console.log("Grouped sidebar regression passed: all 40 tasks, mouse wheel, selection and narrow viewport.");
  } finally { await browser.close(); }
})().catch(err=>{console.error(err);process.exitCode=1;});
