import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BPhwHI6z.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{B as s,J as c,Q as l,V as u,q as d}from"./i18n-kFbpQZF5.js";import{i as f,n as p,r as m,t as h}from"./telemetryScale--qom42iU.js";import{n as g,t as _}from"./TelemetryChart-CKnK_19w.js";function v(e){let[t,n]=(0,y.useState)(`1h`),[r,i]=(0,y.useState)(`throughput`);return(0,b.jsx)(g,{...e,range:t,onRangeChange:n,activeTab:r,onTabChange:i,tabs:[{value:`throughput`,label:`Throughput`},{value:`cpu`,label:`CPU %`},{value:`ram`,label:`RAM`}],tableToggleLabels:{showTable:`Show Table`,showChart:`Show Chart`}})}var y,b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L,R,z,B,V,H,U,W,G,K;function q(){return(q=e((()=>{n(),y=a(),i(),l(),h(),_(),b=o(),t(),{expect:x,fireEvent:S,fn:C}=__STORYBOOK_MODULE_TEST__,w=0x6b103270,T=Array.from({length:18},(e,t)=>({ts:w-(17-t)*180,primary:Math.round((85+Math.sin(t*.5)*42+t*2.5)*1e6),secondary:Math.round((62+Math.cos(t*.4)*28+t*1.8)*1e6)})),E=1024**3,D=Array.from({length:16},(e,t)=>({ts:w-(15-t)*180,primary:Math.round((1.6+Math.sin(t*.45)*.45+t*.04)*E),total:4*E})),O=Array.from({length:14},(e,t)=>({ts:w-(13-t)*180,primary:Math.max(2,Math.round(14+Math.sin(t*.6)*8+t*.4))})),k=[{ts:0x6b1026b8,primary:38e6,secondary:24e6},{ts:0x6b1026f4,primary:52e6,secondary:31e6},{ts:0x6b102730,primary:64e6,secondary:4e7},{ts:0x6b10276c,primary:49e6,secondary:34e6},{ts:0x6b102d48,primary:74e6,secondary:52e6},{ts:0x6b102d84,primary:92e6,secondary:6e7},{ts:0x6b102dc0,primary:81e6,secondary:54e6}],A=m(16e7),j=p(3*E,4*E),M=f(24),N=r.meta({title:`UI/TelemetryChart`,component:g,args:{title:`Cluster Throughput`,points:T,primaryLabel:`Inbound RX`,secondaryLabel:`Outbound TX`,unit:`bps`,yAxisMax:A,formatValue:c,formatAxisTick:e=>d(e,A)}}),P=N.story({render:e=>(0,b.jsx)(v,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByTestId(`telemetry-plot-surface`),r=n.getBoundingClientRect();await S.pointerMove(n,{clientX:r.left+r.width*.42,clientY:r.top+r.height*.5});let i=e.getByTestId(`telemetry-chart-tooltip`);await x(i).toBeVisible(),await x(i.textContent).not.toContain(`% vs avg`),await S.pointerLeave(n);let a=e.getByRole(`button`,{name:`Show Table`});await t.click(a),await x(e.getByRole(`table`)).toBeVisible(),await t.click(e.getByRole(`button`,{name:`Show Chart`}))}}),F=N.story({args:{title:`Memory Usage`,points:D,primaryLabel:`RAM`,secondaryLabel:null,primaryColor:`purple`,unit:`bytes`,yAxisMax:j,headlineValue:`2.2`,headlineUnit:`GiB / 4.0 GiB`,formatValue:s,formatTotal:s,formatAxisTick:e=>u(e,j),onRangeChange:C()}}),I=N.story({args:{title:`Active Users`,points:O,primaryLabel:`Active Users`,secondaryLabel:null,primaryColor:`purple`,unit:`users`,yAxisMax:M,headlineValue:`19`,headlineUnit:`users`,formatValue:e=>`${Math.round(e)} users`,formatAxisTick:e=>e===0?`0`:`${Math.round(e)} users`,onRangeChange:C()}}),L=N.story({args:{title:`Throughput With Collector Gap`,points:k,primaryLabel:`Inbound RX`,secondaryLabel:`Outbound TX`,unit:`bps`,yAxisMax:m(1e8),formatValue:c,formatAxisTick:e=>d(e,m(1e8)),onRangeChange:C()},play:async({canvas:e})=>{let t=e.getByTestId(`telemetry-plot-surface`),n=t.getBoundingClientRect();await S.pointerMove(t,{clientX:n.left+n.width*.5,clientY:n.top+n.height*.5}),await x(e.getByTestId(`telemetry-chart-tooltip`)).toHaveTextContent(`No sample`)}}),R=N.story({args:{title:`Single Telemetry Sample`,points:[T[0]],onRangeChange:C()}}),z=N.story({args:{title:`Cluster Throughput`,points:[],onRangeChange:C()}}),B=N.story({args:{title:`Cluster Throughput`,points:[],loading:!0,onRangeChange:C()}}),V=N.story({args:{title:`Cluster Throughput`,points:[],error:`Control plane metrics collector timed out after 5s.`,onRetry:C(),onRangeChange:C()}}),H=N.story({render:e=>(0,b.jsx)(`div`,{className:`max-w-[358px]`,children:(0,b.jsx)(v,{...e})})}),U=N.story({globals:{locale:`ru`},args:{title:`Трафик кластера`,primaryLabel:`Входящий RX`,secondaryLabel:`Исходящий TX`,labels:{peak:`Пик`,vsAvg:`к сред.`,vsPrefix:`к`,noSample:`Нет данных`,timestampUtc:`Время (UTC)`,telemetryError:`ОШИБКА ТЕЛЕМЕТРИИ`,retry:`Повторить`,windowAvg:`Среднее за окно`},tableToggleLabels:{showTable:`Таблица`,showChart:`График`},onRangeChange:C()}}),W=N.story({args:{title:`Cluster Inbound & Outbound Relay Telemetry Throughput Window`,badge:`eu-frankfurt-high-capacity-relay-01.subdomain.example.com`,primaryLabel:`Inbound Client Ingress (RX bps)`,secondaryLabel:`Outbound Upstream Transit (TX bps)`,unit:`bps`,yAxisMax:A,formatValue:c,formatAxisTick:e=>d(e,A),averageLabel:`Rolling 60-minute Cluster Mean`,onRangeChange:C()}}),G=N.story({args:{badge:`xray`,headlineValue:`148.4`,headlineUnit:`Mbps`},render:e=>(0,b.jsx)(v,{...e}),play:async({canvasElement:e})=>{let t=e.querySelector(`.waygate-pill .waygate-pill-label-lower`);await x(t).not.toBeNull(),await x(e.querySelectorAll(`.waygate-pill`).length).toBeGreaterThanOrEqual(3)}}),K=[`Interactive`,`MemoryBytesWithCapacity`,`ActiveUsersIntegerScale`,`DataGapsAndNoSample`,`SinglePoint`,`EmptyState`,`LoadingState`,`ErrorState`,`MobileViewport`,`RussianLocale`,`LongStringsOverflow`,`WithBadgeAndDeltaPill`],P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <TelemetryChartDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    const plotSurface = canvas.getByTestId('telemetry-plot-surface');
    const rect = plotSurface.getBoundingClientRect();
    await fireEvent.pointerMove(plotSurface, {
      clientX: rect.left + rect.width * 0.42,
      clientY: rect.top + rect.height * 0.5,
    });
    const tooltip = canvas.getByTestId('telemetry-chart-tooltip');
    await expect(tooltip).toBeVisible();
    await expect(tooltip.textContent).not.toContain('% vs avg');

    await fireEvent.pointerLeave(plotSurface);
    const tableBtn = canvas.getByRole('button', { name: 'Show Table' });
    await userEvent.click(tableBtn);
    await expect(canvas.getByRole('table')).toBeVisible();
    await userEvent.click(canvas.getByRole('button', { name: 'Show Chart' }));
  },
})`,...P.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...I.input.parameters?.docs?.source}}},L.input.parameters={...L.input.parameters,docs:{...L.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...L.input.parameters?.docs?.source}}},R.input.parameters={...R.input.parameters,docs:{...R.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Single Telemetry Sample',
    points: [THROUGHPUT_POINTS[0]!],
    onRangeChange: fn(),
  },
})`,...R.input.parameters?.docs?.source}}},z.input.parameters={...z.input.parameters,docs:{...z.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Cluster Throughput',
    points: [],
    onRangeChange: fn(),
  },
})`,...z.input.parameters?.docs?.source}}},B.input.parameters={...B.input.parameters,docs:{...B.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Cluster Throughput',
    points: [],
    loading: true,
    onRangeChange: fn(),
  },
})`,...B.input.parameters?.docs?.source}}},V.input.parameters={...V.input.parameters,docs:{...V.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Cluster Throughput',
    points: [],
    error: 'Control plane metrics collector timed out after 5s.',
    onRetry: fn(),
    onRangeChange: fn(),
  },
})`,...V.input.parameters?.docs?.source}}},H.input.parameters={...H.input.parameters,docs:{...H.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <TelemetryChartDemo {...args} />
    </div>
  ),
})`,...H.input.parameters?.docs?.source}}},U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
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
    tableToggleLabels: { showTable: 'Таблица', showChart: 'График' },
    onRangeChange: fn(),
  },
})`,...U.input.parameters?.docs?.source}}},W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...W.input.parameters?.docs?.source}}},G.input.parameters={...G.input.parameters,docs:{...G.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...G.input.parameters?.docs?.source}}}})))()}q();export{I as ActiveUsersIntegerScale,L as DataGapsAndNoSample,z as EmptyState,V as ErrorState,P as Interactive,B as LoadingState,W as LongStringsOverflow,F as MemoryBytesWithCapacity,H as MobileViewport,U as RussianLocale,R as SinglePoint,G as WithBadgeAndDeltaPill,K as __namedExportsOrder};