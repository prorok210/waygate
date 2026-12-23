import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BfyfdU_-.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{a as s,r as c}from"./fixturesNodeDetail-DgW-2Bvx.js";import{f as l,p as u}from"./fixturesOps-Be1L2KDf.js";import{n as d,t as f}from"./NodeTelemetryTab-B_gw8B1X.js";function p(e){let[t,n]=(0,m.useState)(e.range),r=l(e.detail.node.id,t).points;return(0,h.jsx)(f,{...e,range:t,onRangeChange:n,points:r})}var m,h,g,_,v,y,b,x,S,C,w,T,E,D,O;function k(){return(k=e((()=>{n(),m=a(),i(),s(),u(),d(),h=o(),t(),{fn:g}=__STORYBOOK_MODULE_TEST__,_=c(1),v=c(2),y=r.meta({title:`Nodes/NodeTelemetryTab`,component:f,args:{detail:_,points:l(1,`24h`).points,range:`24h`,onRangeChange:g(),loading:!1,error:null,onRetry:g()}}),b=y.story({render:e=>(0,h.jsx)(p,{...e})}),x=y.story({args:{detail:v,points:l(2,`24h`).points}}),S=y.story({args:{detail:{..._,node:{..._.node,core_type:`singbox`,core_configured:!0,core_running:!0,traffic_stats_mode:`v2ray_api`,last_core_version:`1.12.0`,last_xray_version:``,installed_cores:[{type:`singbox`,available:!0,version:`1.12.0`,service_active:!0,managed:!0,build_tags:{known:!0,has_v2ray_api:!0,has_clash_api:!0}}]},xray_status:{..._.xray_status,xray_up:!0,last_xray_version:``}},points:l(1,`24h`).points},render:e=>(0,h.jsx)(p,{...e})}),C=y.story({args:{detail:{..._,node:{..._.node,core_type:`singbox`,core_configured:!0,core_running:!0,traffic_stats_mode:`clash_api`,last_core_version:`1.12.0`,last_xray_version:``,installed_cores:[{type:`singbox`,available:!0,version:`1.12.0`,service_active:!0,managed:!0,build_tags:{known:!0,has_v2ray_api:!1,has_clash_api:!0}}]},xray_status:{..._.xray_status,xray_up:!0,last_xray_version:``}},points:l(1,`24h`).points},render:e=>(0,h.jsx)(p,{...e})}),w=y.story({args:{loading:!0,points:[]}}),T=y.story({args:{error:`Metrics database query failed (500 internal_error).`,points:[]}}),E=y.story({render:e=>(0,h.jsx)(`div`,{className:`max-w-[358px]`,children:(0,h.jsx)(p,{...e})})}),D=y.story({globals:{locale:`ru`},render:e=>(0,h.jsx)(p,{...e})}),O=[`XrayTelemetry`,`HAProxyTelemetry`,`SingboxTelemetry`,`SingboxOfficialBuildTelemetry`,`LoadingTelemetry`,`TelemetryError`,`MobileViewport`,`RussianLocale`],b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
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
        traffic_stats_mode: 'v2ray_api',
        last_core_version: '1.12.0',
        last_xray_version: '',
        installed_cores: [
          {
            type: 'singbox',
            available: true,
            version: '1.12.0',
            service_active: true,
            managed: true,
            build_tags: { known: true, has_v2ray_api: true, has_clash_api: true },
          },
        ],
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
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'singbox',
        core_configured: true,
        core_running: true,
        traffic_stats_mode: 'clash_api',
        last_core_version: '1.12.0',
        last_xray_version: '',
        installed_cores: [
          {
            type: 'singbox',
            available: true,
            version: '1.12.0',
            service_active: true,
            managed: true,
            build_tags: { known: true, has_v2ray_api: false, has_clash_api: true },
          },
        ],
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
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    loading: true,
    points: [],
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    error: 'Metrics database query failed (500 internal_error).',
    points: [],
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <NodeTelemetryTabDemo {...args} />
    </div>
  ),
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <NodeTelemetryTabDemo {...args} />,
})`,...D.input.parameters?.docs?.source}}}})))()}k();export{x as HAProxyTelemetry,w as LoadingTelemetry,E as MobileViewport,D as RussianLocale,C as SingboxOfficialBuildTelemetry,S as SingboxTelemetry,T as TelemetryError,b as XrayTelemetry,O as __namedExportsOrder};