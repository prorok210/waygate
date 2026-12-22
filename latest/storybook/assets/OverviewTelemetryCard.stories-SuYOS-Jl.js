import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-B23eCoSa.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{c as s,r as c,s as l}from"./fixtures-BzAWiTYN.js";import{f as u,p as d}from"./fixturesOps-Bni2LXtI.js";import{a as f,i as p,n as m,r as h,t as g}from"./OverviewTelemetryCard-CA7kRou4.js";function _(){return Array.from({length:16},(e,t)=>({ts:l-(15-t)*180,cpu_pct:12+t%5,mem_used_bytes:512*1024**2+t*16*1024**2,mem_total_bytes:2*1024**3,net_rx_bps:35e3+Math.round(Math.sin(t*.5)*15e3),net_tx_bps:22e3+Math.round(Math.cos(t*.4)*1e4),disk_used_pct:24,load1:.18,xray_up_ratio:1,active_users:3+t%4}))}function v(){return Array.from({length:16},(e,t)=>({ts:l-(15-t)*180,cpu_pct:64+Math.sin(t*.4)*12,mem_used_bytes:Math.round((8.4+Math.sin(t*.35)*1.1)*1024**3),mem_total_bytes:12*1024**3,net_rx_bps:Math.round((180+Math.sin(t*.5)*45)*1e6),net_tx_bps:Math.round((140+Math.cos(t*.4)*32)*1e6),disk_used_pct:42,load1:1.85,xray_up_ratio:1,active_users:145+t*3}))}function y(e){let[t,n]=(0,b.useState)(e.selectedTarget??`all`),[r,i]=(0,b.useState)(e.activeMetric??`throughput`),[a,o]=(0,b.useState)(e.range??`1h`),s=(0,b.useMemo)(()=>e.rawPoints?e.rawPoints:t===`all`?h(c.map(e=>u(e.id,a).points),a):u(t,a).points,[e.rawPoints,a,t]),l=(0,b.useMemo)(()=>p(s,r),[r,s]),d=(0,b.useMemo)(()=>r===`throughput`?{primary:`RX`,secondary:`TX (dashed)`}:r===`cpu`?{primary:`CPU %`,secondary:null}:r===`ram`?{primary:`RAM`,secondary:null}:{primary:`Active Users`,secondary:null},[r]);return(0,x.jsx)(g,{...e,selectedTarget:t,onSelectTarget:n,activeMetric:r,onMetricChange:i,range:a,onRangeChange:o,series:l,labels:d})}var b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L,R;function z(){return(z=e((()=>{n(),b=a(),i(),s(),d(),f(),m(),x=o(),t(),{expect:S,fn:C}=__STORYBOOK_MODULE_TEST__,w=h(c.map(e=>u(e.id,`1h`).points),`1h`),T=[{value:`throughput`,label:`Throughput`},{value:`cpu`,label:`CPU %`},{value:`ram`,label:`RAM`},{value:`users`,label:`Active Users`}],E=r.meta({title:`Overview/OverviewTelemetryCard`,component:g,args:{nodes:c,selectedTarget:`all`,onSelectTarget:C(),activeMetric:`throughput`,onMetricChange:C(),range:`1h`,onRangeChange:C(),series:p(w,`throughput`),labels:{primary:`RX`,secondary:`TX (dashed)`},tabs:T,loading:!1,error:null,onRetry:C()}}),D=E.story({render:e=>(0,x.jsx)(y,{...e}),play:async({canvas:e,userEvent:t})=>{await t.click(e.getByRole(`tab`,{name:`RAM`}));let n=e.getByTestId(`telemetry-chart-tooltip`);await S(n.textContent).toMatch(/GiB|MiB/),await S(n.textContent).not.toContain(`% vs avg`),await t.click(e.getByRole(`tab`,{name:`Active Users`})),await S(e.getByTestId(`telemetry-chart-tooltip`)).toHaveTextContent(/users/)}}),O=E.story({args:{activeMetric:`ram`,series:p(w,`ram`),labels:{primary:`RAM`,secondary:null}}}),k=E.story({args:{selectedTarget:1,series:p(u(1,`1h`).points,`throughput`)}}),A=E.story({args:{series:p(v(),`throughput`)}}),j=E.story({args:{series:p(_(),`throughput`)}}),M=E.story({args:{loading:!0,series:p([],`throughput`)}}),N=E.story({args:{error:`Unable to aggregate timeseries from 2 unreachable agents.`,series:p([],`throughput`)}}),P=E.story({args:{series:p([],`throughput`)}}),F=E.story({render:e=>(0,x.jsx)(`div`,{className:`max-w-[358px]`,children:(0,x.jsx)(y,{...e})})}),I=E.story({globals:{locale:`ru`},args:{activeMetric:`ram`,series:p(w,`ram`),labels:{primary:`RAM`,secondary:null},tabs:[{value:`throughput`,label:`Трафик`},{value:`cpu`,label:`CPU %`},{value:`ram`,label:`RAM`},{value:`users`,label:`Активные пользователи`}]}}),L=E.story({args:{nodes:c.map((e,t)=>({...e,name:`eu-west-frankfurt-high-density-gateway-relay-${t+1}-production`,public_domain:`edge-${t+1}.cluster-relay.example.com`})),selectedTarget:c[0].id,labels:{primary:`Inbound Client Ingress (RX bps)`,secondary:`Outbound Upstream Transit (TX bps)`},series:p(u(c[0].id,`1h`).points,`throughput`)}}),R=[`ClusterInteractive`,`RamCapacityView`,`SingleNodeSelected`,`HighTrafficGbps`,`LowTrafficKbps`,`LoadingState`,`ErrorState`,`EmptyState`,`MobileViewport`,`RussianLocale`,`LongNodeNamesOverflow`],D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <OverviewTelemetryCardDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole('tab', { name: 'RAM' }));
    const tooltip = canvas.getByTestId('telemetry-chart-tooltip');
    await expect(tooltip.textContent).toMatch(/GiB|MiB/);
    await expect(tooltip.textContent).not.toContain('% vs avg');

    await userEvent.click(canvas.getByRole('tab', { name: 'Active Users' }));
    await expect(canvas.getByTestId('telemetry-chart-tooltip')).toHaveTextContent(/users/);
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    activeMetric: 'ram' as const,
    series: extractOverviewTelemetrySeries(CLUSTER_RAW_POINTS, 'ram'),
    labels: { primary: 'RAM', secondary: null },
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    selectedTarget: 1,
    series: extractOverviewTelemetrySeries(buildMockTimeseries(1, '1h').points, 'throughput'),
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    series: extractOverviewTelemetrySeries(buildHighTrafficPoints(), 'throughput'),
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    series: extractOverviewTelemetrySeries(buildLowTrafficPoints(), 'throughput'),
  },
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    loading: true,
    series: extractOverviewTelemetrySeries([], 'throughput'),
  },
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    error: 'Unable to aggregate timeseries from 2 unreachable agents.',
    series: extractOverviewTelemetrySeries([], 'throughput'),
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    series: extractOverviewTelemetrySeries([], 'throughput'),
  },
})`,...P.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <OverviewTelemetryCardDemo {...args} />
    </div>
  ),
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    activeMetric: 'ram' as const,
    series: extractOverviewTelemetrySeries(CLUSTER_RAW_POINTS, 'ram'),
    labels: { primary: 'RAM', secondary: null },
    tabs: [
      { value: 'throughput', label: 'Трафик' },
      { value: 'cpu', label: 'CPU %' },
      { value: 'ram', label: 'RAM' },
      { value: 'users', label: 'Активные пользователи' },
    ],
  },
})`,...I.input.parameters?.docs?.source}}},L.input.parameters={...L.input.parameters,docs:{...L.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: MOCK_NODES.map((node, index) => ({
      ...node,
      name: \`eu-west-frankfurt-high-density-gateway-relay-\${index + 1}-production\`,
      public_domain: \`edge-\${index + 1}.cluster-relay.example.com\`,
    })),
    selectedTarget: MOCK_NODES[0]!.id,
    labels: {
      primary: 'Inbound Client Ingress (RX bps)',
      secondary: 'Outbound Upstream Transit (TX bps)',
    },
    series: extractOverviewTelemetrySeries(buildMockTimeseries(MOCK_NODES[0]!.id, '1h').points, 'throughput'),
  },
})`,...L.input.parameters?.docs?.source}}}})))()}z();export{D as ClusterInteractive,P as EmptyState,N as ErrorState,A as HighTrafficGbps,M as LoadingState,L as LongNodeNamesOverflow,j as LowTrafficKbps,F as MobileViewport,O as RamCapacityView,I as RussianLocale,k as SingleNodeSelected,R as __namedExportsOrder};