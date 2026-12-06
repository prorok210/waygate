import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{dt as r,ht as i,n as a,pt as o,t as s,vt as c}from"./preview-DhfAGrUr.js";import{i as l,t as u}from"./fleetStatus-LesS2X4y.js";import{n as d,t as f}from"./LiveFleetList-krsDe1GX.js";var p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),s(),c(),o(),l(),d(),t(),{fn:p}=__STORYBOOK_MODULE_TEST__,m=new Map(r.nodes.map(e=>[e.node_id,e])),h=u(i,m),g=a.meta({title:`Overview/LiveFleetList`,component:f,args:{rows:h,totalNodesCount:i.length,enabledNodesCount:i.filter(e=>e.enabled).length,scope:`all`,onScopeChange:p(),washedNodeIds:new Set,reducedMotion:!0,busyActions:{},rowErrors:{},onSyncNode:p(),onRequestRestart:p()}}),_=g.story({}),v=g.story({args:{rows:[],totalNodesCount:i.length,enabledNodesCount:0,scope:`enabled`}}),y=g.story({globals:{locale:`ru`}}),b=[`MixedWithAgentOnly`,`EmptyFiltered`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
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