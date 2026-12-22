import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-caT_5A_K.js";import{f as r,p as i}from"./fixturesOps-BmdOHqxE.js";import{a,o,r as s,t as c}from"./nodeTelemetry-DqOe4m77.js";import{n as l,t as u}from"./NodeCoreAvailabilityStrip-zmkwuwBp.js";var d,f,p,m,h,g,_,v,y,b,x,S;function C(){return(C=e((()=>{n(),i(),o(),l(),d=r(1,`24h`).points,f=c(d),p=s(a(d),f),m=d.map((e,t)=>t===8||t===9?{...e,xray_up_ratio:0}:t===10?{...e,xray_up_ratio:.65}:e),h=c(m),g=s(a(m),h),_=t.meta({title:`Nodes/NodeCoreAvailabilityStrip`,component:u,args:{buckets:f,summary:p,range:`24h`,coreLabel:`Xray`,loading:!1,error:null}}),v=_.story({}),y=_.story({args:{buckets:h,summary:g}}),b=_.story({args:{loading:!0,buckets:[],summary:null}}),x=_.story({globals:{locale:`ru`},args:{buckets:h,summary:g}}),S=[`Healthy100Pct`,`WithIncidents`,`Loading`,`RussianLocale`],v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    buckets: incidentBuckets,
    summary: incidentSummary,
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    loading: true,
    buckets: [],
    summary: null,
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    buckets: incidentBuckets,
    summary: incidentSummary,
  },
})`,...x.input.parameters?.docs?.source}}}})))()}C();export{v as Healthy100Pct,b as Loading,x as RussianLocale,y as WithIncidents,S as __namedExportsOrder};