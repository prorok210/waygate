import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{At as r,Ct as i,Tt as a,jt as o,n as s,t as c}from"./preview-DSK8Nd-S.js";import{t as l}from"./react-Dl6wxFMh.js";import{t as u}from"./jsx-runtime-DclU3Yl9.js";import{n as d,t as f}from"./NodeTelemetryTab-CNrIn1JA.js";function p(e){let[t,n]=(0,m.useState)(e.range),i=r(e.detail.node.id,t).points;return(0,h.jsx)(f,{...e,range:t,onRangeChange:n,points:i})}var m,h,g,_,v,y,b,x,S,C,w,T,E,D;function O(){return(O=e((()=>{n(),m=l(),c(),a(),o(),d(),h=u(),t(),{fn:g}=__STORYBOOK_MODULE_TEST__,_=i(1),v=i(2),y=s.meta({title:`Nodes/NodeTelemetryTab`,component:f,args:{detail:_,points:r(1,`24h`).points,range:`24h`,onRangeChange:g(),loading:!1,error:null,onRetry:g()}}),b=y.story({render:e=>(0,h.jsx)(p,{...e})}),x=y.story({args:{detail:v,points:r(2,`24h`).points}}),S=y.story({args:{detail:{..._,node:{..._.node,core_type:`singbox`,core_configured:!0,core_running:!0,last_core_version:`1.12.0`,last_xray_version:``},xray_status:{..._.xray_status,xray_up:!0,last_xray_version:``}},points:r(1,`24h`).points},render:e=>(0,h.jsx)(p,{...e})}),C=y.story({args:{loading:!0,points:[]}}),w=y.story({args:{error:`Metrics database query failed (500 internal_error).`,points:[]}}),T=y.story({render:e=>(0,h.jsx)(`div`,{className:`max-w-[358px]`,children:(0,h.jsx)(p,{...e})})}),E=y.story({globals:{locale:`ru`},render:e=>(0,h.jsx)(p,{...e})}),D=[`XrayTelemetry`,`HAProxyTelemetry`,`SingboxTelemetry`,`LoadingTelemetry`,`TelemetryError`,`MobileViewport`,`RussianLocale`],b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <NodeTelemetryTabDemo {...args} />,
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: haproxyDetail,
    points: buildMockTimeseries(2, '24h').points,
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'singbox',
        core_configured: true,
        core_running: true,
        last_core_version: '1.12.0',
        last_xray_version: '',
      },
      xray_status: {
        ...xrayDetail.xray_status,
        xray_up: true,
        last_xray_version: '',
      },
    },
    points: buildMockTimeseries(1, '24h').points,
  },
  render: (args) => <NodeTelemetryTabDemo {...args} />,
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    loading: true,
    points: [],
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    error: 'Metrics database query failed (500 internal_error).',
    points: [],
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <NodeTelemetryTabDemo {...args} />
    </div>
  ),
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <NodeTelemetryTabDemo {...args} />,
})`,...E.input.parameters?.docs?.source}}}})))()}O();export{x as HAProxyTelemetry,C as LoadingTelemetry,T as MobileViewport,E as RussianLocale,S as SingboxTelemetry,w as TelemetryError,b as XrayTelemetry,D as __namedExportsOrder};