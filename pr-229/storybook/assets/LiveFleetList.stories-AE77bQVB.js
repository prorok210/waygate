import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{Q as r,X as i,et as a,n as o,rt as s,t as c}from"./preview-BZ09-1jd.js";import{i as l,t as u}from"./fleetStatus-DPndMoFn.js";import{n as d,t as f}from"./LiveFleetList-C4j-i_8c.js";var p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),c(),s(),r(),l(),d(),t(),{fn:p}=__STORYBOOK_MODULE_TEST__,m=new Map(i.nodes.map(e=>[e.node_id,e])),h=u(a,m),g=o.meta({title:`Overview/LiveFleetList`,component:f,args:{rows:h,totalNodesCount:a.length,enabledNodesCount:a.filter(e=>e.enabled).length,scope:`all`,onScopeChange:p(),washedNodeIds:new Set,reducedMotion:!0,busyActions:{},rowErrors:{},onSyncNode:p(),onRequestRestart:p()}}),_=g.story({}),v=g.story({args:{rows:[],totalNodesCount:a.length,enabledNodesCount:0,scope:`enabled`}}),y=g.story({globals:{locale:`ru`}}),b=[`MixedWithAgentOnly`,`EmptyFiltered`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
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