import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{jt as r,kt as i,n as a,t as o}from"./preview-CbaTKpVX.js";import{c as s,r as c}from"./fixtures-BbhOHahP.js";import{i as l,t as u}from"./fleetStatus-oSrptdK_.js";import{n as d,t as f}from"./LiveFleetList-DIl58Mmi.js";var p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),o(),s(),r(),l(),d(),t(),{fn:p}=__STORYBOOK_MODULE_TEST__,m=new Map(i.nodes.map(e=>[e.node_id,e])),h=u(c,m),g=a.meta({title:`Overview/LiveFleetList`,component:f,args:{rows:h,totalNodesCount:c.length,enabledNodesCount:c.filter(e=>e.enabled).length,scope:`all`,onScopeChange:p(),washedNodeIds:new Set,reducedMotion:!0,busyActions:{},rowErrors:{},onSyncNode:p(),onRequestRestart:p()}}),_=g.story({}),v=g.story({args:{rows:[],totalNodesCount:c.length,enabledNodesCount:0,scope:`enabled`}}),y=g.story({globals:{locale:`ru`}}),b=[`MixedWithAgentOnly`,`EmptyFiltered`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    rows: [],
    totalNodesCount: MOCK_NODES.length,
    enabledNodesCount: 0,
    scope: 'enabled' as const,
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...y.input.parameters?.docs?.source}}}})))()}x();export{v as EmptyFiltered,_ as MixedWithAgentOnly,y as RussianLocale,b as __namedExportsOrder};