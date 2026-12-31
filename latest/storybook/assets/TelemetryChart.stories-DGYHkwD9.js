import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-3Qfxfbj3.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{bt as s,dt as c,ft as l,wt as u,yt as d}from"./ui-BSvTms5n.js";import{i as f,n as p,r as m,t as h}from"./telemetryScale-Cj9uRKXl.js";import{n as g,t as _}from"./TelemetryChart-Br0woYCF.js";function v(e){let[t,n]=(0,y.useState)(`1h`),[r,i]=(0,y.useState)(`throughput`);return(0,b.jsx)(g,{...e,range:t,onRangeChange:n,activeTab:r,onTabChange:i,tabs:[{value:`throughput`,label:`Throughput`},{value:`cpu`,label:`CPU %`},{value:`ram`,label:`RAM`}]})}var y,b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L,R,z,B,V,H,U,W,G,K,q;function J(){return(J=e((()=>{n(),y=a(),i(),u(),h(),_(),b=o(),t(),{expect:x,fireEvent:S,fn:C,waitFor:w}=__STORYBOOK_MODULE_TEST__,T=0x6b103270,E=Array.from({length:18},(e,t)=>({ts:T-(17-t)*180,primary:Math.round((85+Math.sin(t*.5)*42+t*2.5)*1e6),secondary:Math.round((62+Math.cos(t*.4)*28+t*1.8)*1e6)})),D=1024**3,O=Array.from({length:16},(e,t)=>({ts:T-(15-t)*180,primary:Math.round((1.6+Math.sin(t*.45)*.45+t*.04)*D),total:4*D})),k=Array.from({length:14},(e,t)=>({ts:T-(13-t)*180,primary:Math.max(2,Math.round(14+Math.sin(t*.6)*8+t*.4))})),A=[{ts:0x6b1026b8,primary:38e6,secondary:24e6},{ts:0x6b1026f4,primary:52e6,secondary:31e6},{ts:0x6b102730,primary:64e6,secondary:4e7},{ts:0x6b10276c,primary:49e6,secondary:34e6},{ts:0x6b102d48,primary:74e6,secondary:52e6},{ts:0x6b102d84,primary:92e6,secondary:6e7},{ts:0x6b102dc0,primary:81e6,secondary:54e6}],j=m(16e7),M=p(3*D,4*D),N=f(24),P=r.meta({title:`UI/TelemetryChart`,component:g,args:{title:`Cluster Throughput`,points:E,primaryLabel:`Inbound RX`,secondaryLabel:`Outbound TX`,unit:`bps`,yAxisMax:j,formatValue:s,formatAxisTick:e=>d(e,j)}}),F=P.story({render:e=>(0,b.jsx)(v,{...e}),play:async({canvas:e})=>{let t=e.getByTestId(`telemetry-plot-surface`),n=t.getBoundingClientRect();await S.pointerMove(t,{clientX:n.left+n.width*.42,clientY:n.top+n.height*.5});let r=e.getByTestId(`telemetry-chart-tooltip`);await x(r).toBeVisible(),await x(r.textContent).not.toContain(`% vs avg`),await S.pointerOut(t),await w(()=>x(e.queryByTestId(`telemetry-chart-tooltip`)).toBeNull()),await x(e.queryByRole(`button`,{name:`Show Table`})).toBeNull()}}),I=P.story({args:{title:`Memory Usage`,points:O,primaryLabel:`RAM`,secondaryLabel:null,primaryColor:`purple`,unit:`bytes`,yAxisMax:M,headlineValue:`2.2`,headlineUnit:`GiB / 4.0 GiB`,formatValue:c,formatTotal:c,formatAxisTick:e=>l(e,M),onRangeChange:C()}}),L=P.story({args:{title:`Active Users`,points:k,primaryLabel:`Active Users`,secondaryLabel:null,primaryColor:`purple`,unit:`users`,yAxisMax:N,headlineValue:`19`,headlineUnit:`users`,formatValue:e=>`${Math.round(e)} users`,formatAxisTick:e=>e===0?`0`:`${Math.round(e)} users`,onRangeChange:C()}}),R=P.story({args:{title:`Throughput With Collector Gap`,points:A,primaryLabel:`Inbound RX`,secondaryLabel:`Outbound TX`,unit:`bps`,yAxisMax:m(1e8),formatValue:s,formatAxisTick:e=>d(e,m(1e8)),onRangeChange:C()},play:async({canvas:e})=>{let t=e.getByTestId(`telemetry-plot-surface`),n=t.getBoundingClientRect();await S.pointerMove(t,{clientX:n.left+n.width*.5,clientY:n.top+n.height*.5}),await x(e.getByTestId(`telemetry-chart-tooltip`)).toHaveTextContent(`No sample`)}}),z=P.story({args:{title:`Single Telemetry Sample`,points:[E[0]],onRangeChange:C()}}),B=P.story({args:{title:`Cluster Throughput`,points:[],onRangeChange:C()}}),V=P.story({args:{title:`Cluster Throughput`,points:[],loading:!0,onRangeChange:C()}}),H=P.story({args:{title:`Cluster Throughput`,points:[],error:`Control plane metrics collector timed out after 5s.`,onRetry:C(),onRangeChange:C()}}),U=P.story({render:e=>(0,b.jsx)(`div`,{className:`max-w-[358px]`,children:(0,b.jsx)(v,{...e})})}),W=P.story({globals:{locale:`ru`},args:{title:`Трафик кластера`,primaryLabel:`Входящий RX`,secondaryLabel:`Исходящий TX`,labels:{peak:`Пик`,vsAvg:`к сред.`,vsPrefix:`к`,noSample:`Нет данных`,timestampUtc:`Время (UTC)`,telemetryError:`ОШИБКА ТЕЛЕМЕТРИИ`,retry:`Повторить`,windowAvg:`Среднее за окно`},onRangeChange:C()}}),G=P.story({args:{title:`Cluster Inbound & Outbound Relay Telemetry Throughput Window`,badge:`eu-frankfurt-high-capacity-relay-01.subdomain.example.com`,primaryLabel:`Inbound Client Ingress (RX bps)`,secondaryLabel:`Outbound Upstream Transit (TX bps)`,unit:`bps`,yAxisMax:j,formatValue:s,formatAxisTick:e=>d(e,j),averageLabel:`Rolling 60-minute Cluster Mean`,onRangeChange:C()}}),K=P.story({args:{badge:`xray`,headlineValue:`148.4`,headlineUnit:`Mbps`},render:e=>(0,b.jsx)(v,{...e}),play:async({canvasElement:e})=>{let t=e.querySelector(`.waygate-pill .waygate-pill-label-lower`);await x(t).not.toBeNull(),await x(e.querySelectorAll(`.waygate-pill`).length).toBeGreaterThanOrEqual(3)}}),q=[`Interactive`,`MemoryBytesWithCapacity`,`ActiveUsersIntegerScale`,`DataGapsAndNoSample`,`SinglePoint`,`EmptyState`,`LoadingState`,`ErrorState`,`MobileViewport`,`RussianLocale`,`LongStringsOverflow`,`WithBadgeAndDeltaPill`],F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <TelemetryChartDemo {...args} />,
  play: async ({ canvas }) => {
    const plotSurface = canvas.getByTestId('telemetry-plot-surface');
    const rect = plotSurface.getBoundingClientRect();
    await fireEvent.pointerMove(plotSurface, {
      clientX: rect.left + rect.width * 0.42,
      clientY: rect.top + rect.height * 0.5,
    });
    const tooltip = canvas.getByTestId('telemetry-chart-tooltip');
    await expect(tooltip).toBeVisible();
    await expect(tooltip.textContent).not.toContain('% vs avg');

    await fireEvent.pointerOut(plotSurface);
    await waitFor(() => expect(canvas.queryByTestId('telemetry-chart-tooltip')).toBeNull());
    await expect(canvas.queryByRole('button', { name: 'Show Table' })).toBeNull();
  },
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Memory Usage',
    points: RAM_POINTS,
    primaryLabel: 'RAM',
    secondaryLabel: null,
    primaryColor: 'purple',
    unit: 'bytes',
    yAxisMax: ramYMax,
    headlineValue: '2.2',
    headlineUnit: 'GiB / 4.0 GiB',
    formatValue: formatBytes,
    formatTotal: formatBytes,
    formatAxisTick: (v: number) => formatBytesAxisTick(v, ramYMax),
    onRangeChange: fn(),
  },
})`,...I.input.parameters?.docs?.source}}},L.input.parameters={...L.input.parameters,docs:{...L.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Active Users',
    points: USERS_POINTS,
    primaryLabel: 'Active Users',
    secondaryLabel: null,
    primaryColor: 'purple',
    unit: 'users',
    yAxisMax: usersYMax,
    headlineValue: '19',
    headlineUnit: 'users',
    formatValue: (v: number) => \`\${Math.round(v)} users\`,
    formatAxisTick: (v: number) => (v === 0 ? '0' : \`\${Math.round(v)} users\`),
    onRangeChange: fn(),
  },
})`,...L.input.parameters?.docs?.source}}},R.input.parameters={...R.input.parameters,docs:{...R.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Throughput With Collector Gap',
    points: GAPPED_POINTS,
    primaryLabel: 'Inbound RX',
    secondaryLabel: 'Outbound TX',
    unit: 'bps',
    yAxisMax: niceDecimalMax(100_000_000),
    formatValue: formatThroughputBitsPerSec,
    formatAxisTick: (v: number) => formatThroughputAxisTick(v, niceDecimalMax(100_000_000)),
    onRangeChange: fn(),
  },
  play: async ({ canvas }) => {
    const plotSurface = canvas.getByTestId('telemetry-plot-surface');
    const rect = plotSurface.getBoundingClientRect();
    await fireEvent.pointerMove(plotSurface, {
      clientX: rect.left + rect.width * 0.5,
      clientY: rect.top + rect.height * 0.5,
    });
    await expect(canvas.getByTestId('telemetry-chart-tooltip')).toHaveTextContent('No sample');
  },
})`,...R.input.parameters?.docs?.source}}},z.input.parameters={...z.input.parameters,docs:{...z.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Single Telemetry Sample',
    points: [THROUGHPUT_POINTS[0]!],
    onRangeChange: fn(),
  },
})`,...z.input.parameters?.docs?.source}}},B.input.parameters={...B.input.parameters,docs:{...B.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Cluster Throughput',
    points: [],
    onRangeChange: fn(),
  },
})`,...B.input.parameters?.docs?.source}}},V.input.parameters={...V.input.parameters,docs:{...V.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Cluster Throughput',
    points: [],
    loading: true,
    onRangeChange: fn(),
  },
})`,...V.input.parameters?.docs?.source}}},H.input.parameters={...H.input.parameters,docs:{...H.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Cluster Throughput',
    points: [],
    error: 'Control plane metrics collector timed out after 5s.',
    onRetry: fn(),
    onRangeChange: fn(),
  },
})`,...H.input.parameters?.docs?.source}}},U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <TelemetryChartDemo {...args} />
    </div>
  ),
})`,...U.input.parameters?.docs?.source}}},W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    title: 'Трафик кластера',
    primaryLabel: 'Входящий RX',
    secondaryLabel: 'Исходящий TX',
    labels: {
      peak: 'Пик',
      vsAvg: 'к сред.',
      vsPrefix: 'к',
      noSample: 'Нет данных',
      timestampUtc: 'Время (UTC)',
      telemetryError: 'ОШИБКА ТЕЛЕМЕТРИИ',
      retry: 'Повторить',
      windowAvg: 'Среднее за окно',
    },
    onRangeChange: fn(),
  },
})`,...W.input.parameters?.docs?.source}}},G.input.parameters={...G.input.parameters,docs:{...G.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Cluster Inbound & Outbound Relay Telemetry Throughput Window',
    badge: 'eu-frankfurt-high-capacity-relay-01.subdomain.example.com',
    primaryLabel: 'Inbound Client Ingress (RX bps)',
    secondaryLabel: 'Outbound Upstream Transit (TX bps)',
    unit: 'bps',
    yAxisMax: throughputYMax,
    formatValue: formatThroughputBitsPerSec,
    formatAxisTick: (v: number) => formatThroughputAxisTick(v, throughputYMax),
    averageLabel: 'Rolling 60-minute Cluster Mean',
    onRangeChange: fn(),
  },
})`,...G.input.parameters?.docs?.source}}},K.input.parameters={...K.input.parameters,docs:{...K.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    badge: 'xray',
    headlineValue: '148.4',
    headlineUnit: 'Mbps',
  },
  render: (args) => <TelemetryChartDemo {...args} />,
  play: async ({ canvasElement }) => {
    const lowerBadge = canvasElement.querySelector('.waygate-pill .waygate-pill-label-lower');
    await expect(lowerBadge).not.toBeNull();
    await expect(canvasElement.querySelectorAll('.waygate-pill').length).toBeGreaterThanOrEqual(3);
  },
})`,...K.input.parameters?.docs?.source}}}})))()}J();export{L as ActiveUsersIntegerScale,R as DataGapsAndNoSample,B as EmptyState,H as ErrorState,F as Interactive,V as LoadingState,G as LongStringsOverflow,I as MemoryBytesWithCapacity,U as MobileViewport,W as RussianLocale,z as SinglePoint,K as WithBadgeAndDeltaPill,q as __namedExportsOrder};