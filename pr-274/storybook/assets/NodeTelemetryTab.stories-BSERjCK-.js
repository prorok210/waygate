import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{Ct as r,Mt as i,Tt as a,jt as o,n as s,t as c}from"./preview-_Re7YDuW.js";import{t as l}from"./react-Dl6wxFMh.js";import{t as u}from"./jsx-runtime-DclU3Yl9.js";import{n as d,t as f}from"./NodeTelemetryTab-7UlValy2.js";function p(e){let[t,n]=(0,m.useState)(e.range),r=o(e.detail.node.id,t).points;return(0,h.jsx)(f,{...e,range:t,onRangeChange:n,points:r})}var m,h,g,_,v,y,b,x,S,C,w,T,E;function D(){return(D=e((()=>{n(),m=l(),c(),a(),i(),d(),h=u(),t(),{fn:g}=__STORYBOOK_MODULE_TEST__,_=r(1),v=r(2),y=s.meta({title:`Nodes/NodeTelemetryTab`,component:f,args:{detail:_,points:o(1,`24h`).points,range:`24h`,onRangeChange:g(),loading:!1,error:null,onRetry:g()}}),b=y.story({render:e=>(0,h.jsx)(p,{...e})}),x=y.story({args:{detail:v,points:o(2,`24h`).points}}),S=y.story({args:{loading:!0,points:[]}}),C=y.story({args:{error:`Metrics database query failed (500 internal_error).`,points:[]}}),w=y.story({render:e=>(0,h.jsx)(`div`,{className:`max-w-[358px]`,children:(0,h.jsx)(p,{...e})})}),T=y.story({globals:{locale:`ru`},render:e=>(0,h.jsx)(p,{...e})}),E=[`XrayTelemetry`,`HAProxyTelemetry`,`LoadingTelemetry`,`TelemetryError`,`MobileViewport`,`RussianLocale`],b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <NodeTelemetryTabDemo {...args} />,
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: haproxyDetail,
    points: buildMockTimeseries(2, '24h').points,
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    loading: true,
    points: [],
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    error: 'Metrics database query failed (500 internal_error).',
    points: [],
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <NodeTelemetryTabDemo {...args} />
    </div>
  ),
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <NodeTelemetryTabDemo {...args} />,
})`,...T.input.parameters?.docs?.source}}}})))()}D();export{x as HAProxyTelemetry,S as LoadingTelemetry,w as MobileViewport,T as RussianLocale,C as TelemetryError,b as XrayTelemetry,E as __namedExportsOrder};