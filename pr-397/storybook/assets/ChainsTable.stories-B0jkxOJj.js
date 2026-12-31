import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BO_HHm7X.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{_ as s,a as c,d as l,p as u,v as d,y as f}from"./fixtures-BSet8O4w.js";import{n as p,t as m}from"./ChainsTable-DStjWHhQ.js";function h({chains:e=b,loading:t=!1,error:n=null,subsError:r=!1,initialFilter:i=`all`,initialSearch:a=``}){let[o,s]=(0,g.useState)(i),[c,l]=(0,g.useState)(a),u=e.filter(e=>{if(o===`enabled`&&!e.enabled||o===`disabled`&&e.enabled)return!1;if(!c.trim())return!0;let t=c.trim().toLowerCase();return e.name.toLowerCase().includes(t)||(e.label??``).toLowerCase().includes(t)});return(0,_.jsx)(m,{chains:e,filteredChains:u,nodesById:S,gatewaysById:C,subCountByChainId:w,subsError:r,probeResultsByChainId:x,probeErrorByChainId:{},probingChainIds:new Set([2]),statusFilter:o,onStatusFilterChange:s,searchQuery:c,onSearchQueryChange:l,loading:t,error:n,onRetry:y(),onCreate:y(),onOpenChain:y(),onProbeChain:y(),onDeleteChain:y()})}var g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j,M,N;function P(){return(P=e((()=>{n(),g=a(),i(),s(),f(),l(),p(),_=o(),t(),{expect:v,fn:y}=__STORYBOOK_MODULE_TEST__,b=[d[0],d[1],{...d[2],id:3,name:`us-backup-blackhole`,label:`US Backup Drop`,entry_port:0,egress_mode:`blackhole`,gateway_id:null,enabled:!1,last_probe_ok:!1,last_probe_status:`failed`,last_probe_rtt_ms:0,last_probe_error:`hop 1: handshake timeout`,last_probe_at:`2026-12-02T14:50:00Z`},d[3],d[4]],x={1:{chain_id:1,ok:!0,degraded:!1,status:`ok`,probed_at:`2026-12-02T14:58:00Z`,hops:[{hop_order:0,from_kind:`node`,from_node_id:2,from_node_name:`edge-eu-01`,from_gateway_id:null,from_gateway_name:null,to_kind:`node`,to_node_id:1,to_node_name:`core-de-02`,to_gateway_id:null,to_gateway_name:null,transit_family:`wg0`,target:`10.250.0.2:8444`,ok:!0,rtt_ms:14,skipped:!0}],gateway_probe:{ok:!0,rtt_ms:28,egress_ip:`203.0.113.55`,probed_at:`2026-12-02T14:58:00Z`}}},S=new Map(c.map(e=>[e.id,e])),C=new Map(u.map(e=>[e.id,e])),w=new Map([[1,14],[2,6],[3,0],[4,3]]),T=r.meta({title:`Chains/ChainsTable`,component:m,render:()=>(0,_.jsx)(h,{})}),E=T.story({render:()=>(0,_.jsx)(h,{}),play:async({canvasElement:e})=>{await v(e.textContent).not.toMatch(/\b\d+\s+hops?\b/i),await v(e.textContent).toContain(`Protocols`),await v(e.textContent).toContain(`Hops`),await v(e.textContent).not.toContain(`Route`),await v(e.textContent).not.toContain(`Cores`),await v(e.textContent).not.toContain(`Egress`);let t=e.querySelector(`tbody tr`);await v(t).not.toBeNull(),await v(t?.querySelector(`[data-testid="chain-hops-1"]`)?.textContent?.trim()).toBe(`2`),await v(t?.querySelector(`button[aria-label="Probe"]`)).not.toBeNull(),await v(t?.querySelector(`button[aria-label="Delete"]`)).not.toBeNull(),await v(t?.querySelector(`button[aria-label*="More actions"]`)).toBeNull()}}),D=T.story({globals:{locale:`ru`},render:()=>(0,_.jsx)(h,{}),play:async({canvasElement:e})=>{await v(e.textContent).toContain(`Протоколы`),await v(e.textContent).toContain(`Хопы`),await v(e.textContent).not.toContain(`Маршрут`),await v(e.textContent).not.toContain(`Ядра`),await v(e.textContent).not.toMatch(/\b\d+\s+хоп/i)}}),O=T.story({render:()=>(0,_.jsx)(h,{initialSearch:`non-existent-chain`})}),k=T.story({render:()=>(0,_.jsx)(h,{chains:[]})}),A=T.story({render:()=>(0,_.jsx)(h,{chains:[],loading:!0})}),j=T.story({render:()=>(0,_.jsx)(h,{error:`control plane returned HTTP 503 while listing chains`,subsError:!0})}),M=T.story({render:()=>(0,_.jsx)(`div`,{className:`max-w-[390px]`,children:(0,_.jsx)(h,{})})}),N=[`Default`,`RussianLocale`,`FilteredEmpty`,`Empty`,`Loading`,`ErrorState`,`NarrowMobileCardLayout`],E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <InteractiveChainsTableStory />,
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).not.toMatch(/\\b\\d+\\s+hops?\\b/i);
    await expect(canvasElement.textContent).toContain('Protocols');
    await expect(canvasElement.textContent).toContain('Hops');
    await expect(canvasElement.textContent).not.toContain('Route');
    await expect(canvasElement.textContent).not.toContain('Cores');
    await expect(canvasElement.textContent).not.toContain('Egress');
    const firstRow = canvasElement.querySelector('tbody tr');
    await expect(firstRow).not.toBeNull();
    await expect(firstRow?.querySelector('[data-testid="chain-hops-1"]')?.textContent?.trim()).toBe('2');
    await expect(firstRow?.querySelector('button[aria-label="Probe"]')).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label="Delete"]')).not.toBeNull();
    await expect(firstRow?.querySelector('button[aria-label*="More actions"]')).toBeNull();
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => <InteractiveChainsTableStory />,
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('Протоколы');
    await expect(canvasElement.textContent).toContain('Хопы');
    await expect(canvasElement.textContent).not.toContain('Маршрут');
    await expect(canvasElement.textContent).not.toContain('Ядра');
    await expect(canvasElement.textContent).not.toMatch(/\\b\\d+\\s+хоп/i);
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <InteractiveChainsTableStory initialSearch="non-existent-chain" />,
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <InteractiveChainsTableStory chains={[]} />,
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <InteractiveChainsTableStory chains={[]} loading />,
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <InteractiveChainsTableStory error="control plane returned HTTP 503 while listing chains" subsError />
  ),
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="max-w-[390px]">
      <InteractiveChainsTableStory />
    </div>
  ),
})`,...M.input.parameters?.docs?.source}}}})))()}P();export{E as Default,k as Empty,j as ErrorState,O as FilteredEmpty,A as Loading,M as NarrowMobileCardLayout,D as RussianLocale,N as __namedExportsOrder};