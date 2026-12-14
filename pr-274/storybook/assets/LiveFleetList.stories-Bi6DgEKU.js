import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{Ft as r,jt as i,kt as a,n as o,t as s,zt as c}from"./preview-ZjaSkJtU.js";import{i as l,t as u}from"./fleetStatus-KGOr0TlN.js";import{n as d,t as f}from"./LiveFleetList-D5L5gHQl.js";var p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),s(),c(),i(),l(),d(),t(),{fn:p}=__STORYBOOK_MODULE_TEST__,m=new Map(a.nodes.map(e=>[e.node_id,e])),h=u(r,m),g=o.meta({title:`Overview/LiveFleetList`,component:f,args:{rows:h,totalNodesCount:r.length,enabledNodesCount:r.filter(e=>e.enabled).length,scope:`all`,onScopeChange:p(),washedNodeIds:new Set,reducedMotion:!0,busyActions:{},rowErrors:{},onSyncNode:p(),onRequestRestart:p()}}),_=g.story({}),v=g.story({args:{rows:[],totalNodesCount:r.length,enabledNodesCount:0,scope:`enabled`}}),y=g.story({globals:{locale:`ru`}}),b=[`MixedWithAgentOnly`,`EmptyFiltered`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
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