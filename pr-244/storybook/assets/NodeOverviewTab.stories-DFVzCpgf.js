import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{Tt as r,_t as i,n as a,t as o,vt as s,wt as c}from"./preview-D2wwZ2FX.js";import{t as l}from"./react-Dl6wxFMh.js";import{t as u}from"./jsx-runtime-DclU3Yl9.js";import{n as d,t as f}from"./NodeOverviewTab-Dl3cx3mj.js";function p(e){let[t,n]=(0,m.useState)(e.range),r=c(e.detail.node.id,t).points;return(0,h.jsx)(f,{...e,range:t,onRangeChange:n,points:r})}var m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j;function M(){return(M=e((()=>{n(),m=l(),o(),s(),r(),d(),h=u(),t(),{fn:g}=__STORYBOOK_MODULE_TEST__,_=i(1),v=i(2),y=i(4),b=a.meta({title:`Nodes/NodeOverviewTab`,component:f,args:{detail:_,points:c(1,`1h`).points,range:`1h`,onRangeChange:g(),loading:!1,error:null,onRetry:g()}}),x=b.story({render:e=>(0,h.jsx)(p,{...e})}),S=b.story({args:{detail:v,points:c(2,`1h`).points}}),C=b.story({args:{detail:y,points:c(4,`1h`,{coreConfigured:!1}).points,onOpenCoreTab:g()}}),w=b.story({args:{loading:!0,points:[]}}),T=b.story({args:{error:`Metrics database query failed (500 internal_error).`,points:[]}}),E=b.story({args:{detail:{..._,latest_metrics:null},points:[]}}),D=b.story({render:e=>(0,h.jsx)(`div`,{className:`max-w-[780px]`,children:(0,h.jsx)(f,{...e})}),args:{detail:{..._,latest_metrics:{ts:c(1,`1h`).points.at(-1).ts,cpu_pct:99.4,mem_used_bytes:Math.round(984.6*1024**3),mem_total_bytes:Math.round(1.25*1024**4),net_rx_bps:785e6,net_tx_bps:44625e4,disk_used_pct:94.8,load1:128.45,xray_up:!0,active_users:124800}},points:c(1,`1h`).points.map((e,t)=>({...e,cpu_pct:88+t%11,mem_used_bytes:Math.round((860+t*5.5)*1024**3),mem_total_bytes:Math.round(1.25*1024**4),net_rx_bps:Math.round((620+t*8)*1e6),net_tx_bps:Math.round((390+t*4)*1e6),disk_used_pct:91.2+t*.15,load1:112.4+t*.75,active_users:118500+t*320}))}}),O=b.story({render:e=>(0,h.jsx)(`div`,{className:`max-w-[420px]`,children:(0,h.jsx)(f,{...e})}),args:{error:`rpc error: code = Unavailable desc = connection error: desc = transport: Error while dialing tcp [2001:db8::10]:9443: tls: server_certificate_chain_verification_failed_against_control_plane_root_ca_authority`,points:[]}}),k=b.story({render:e=>(0,h.jsx)(`div`,{className:`max-w-[358px]`,children:(0,h.jsx)(p,{...e})})}),A=b.story({globals:{locale:`ru`},render:e=>(0,h.jsx)(p,{...e})}),j=[`XrayFullTelemetry`,`HAProxyNoActiveUsers`,`AgentOnlyNode`,`LoadingTelemetry`,`TelemetryError`,`EmptyMetrics`,`LargeValuesAndLongStringsOverflow`,`LongErrorMessageOverflow`,`MobileViewport`,`RussianLocale`],x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <NodeOverviewTabDemo {...args} />,
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: haproxyDetail,
    points: buildMockTimeseries(2, '1h').points,
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: agentOnlyDetail,
    points: buildMockTimeseries(4, '1h', { coreConfigured: false }).points,
    onOpenCoreTab: fn(),
  },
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
  args: {
    detail: {
      ...xrayDetail,
      latest_metrics: null,
    },
    points: [],
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[780px]">
      <NodeOverviewTab {...args} />
    </div>
  ),
  args: {
    detail: {
      ...xrayDetail,
      latest_metrics: {
        ts: buildMockTimeseries(1, '1h').points.at(-1)!.ts,
        cpu_pct: 99.4,
        mem_used_bytes: Math.round(984.6 * 1024 ** 3),
        mem_total_bytes: Math.round(1.25 * 1024 ** 4),
        net_rx_bps: 785_000_000,
        net_tx_bps: 446_250_000,
        disk_used_pct: 94.8,
        load1: 128.45,
        xray_up: true,
        active_users: 124_800,
      },
    },
    points: buildMockTimeseries(1, '1h').points.map((pt, idx) => ({
      ...pt,
      cpu_pct: 88 + (idx % 11),
      mem_used_bytes: Math.round((860 + idx * 5.5) * 1024 ** 3),
      mem_total_bytes: Math.round(1.25 * 1024 ** 4),
      net_rx_bps: Math.round((620 + idx * 8) * 1_000_000),
      net_tx_bps: Math.round((390 + idx * 4) * 1_000_000),
      disk_used_pct: 91.2 + idx * 0.15,
      load1: 112.4 + idx * 0.75,
      active_users: 118_500 + idx * 320,
    })),
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[420px]">
      <NodeOverviewTab {...args} />
    </div>
  ),
  args: {
    error:
      'rpc error: code = Unavailable desc = connection error: desc = transport: Error while dialing tcp [2001:db8::10]:9443: tls: server_certificate_chain_verification_failed_against_control_plane_root_ca_authority',
    points: [],
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <NodeOverviewTabDemo {...args} />
    </div>
  ),
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <NodeOverviewTabDemo {...args} />,
})`,...A.input.parameters?.docs?.source}}}})))()}M();export{C as AgentOnlyNode,E as EmptyMetrics,S as HAProxyNoActiveUsers,D as LargeValuesAndLongStringsOverflow,w as LoadingTelemetry,O as LongErrorMessageOverflow,k as MobileViewport,A as RussianLocale,T as TelemetryError,x as XrayFullTelemetry,j as __namedExportsOrder};