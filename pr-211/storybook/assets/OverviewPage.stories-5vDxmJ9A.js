import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{Dr as t,Ht as n,In as r,Mo as i,R as a,a as o,ca as s,cn as c,di as l,fi as u,i as d,in as f,j as p,jo as m,li as h,n as g,nt as _,on as v,po as y,pr as b,r as x,sa as S,ui as C,xt as w,yt as T}from"./iframe-BSG-BJGU.js";import{i as E,n as D,s as O,t as k}from"./overview-IDtvrT5V.js";import{s as A,u as j}from"./NodeCoreTab-DNklc4Pt.js";import{t as M}from"./FleetHealthCard-DtQvv04c.js";import{t as N}from"./LiveFleetList-1UGG1OHK.js";import{t as P}from"./OverviewKpiGrid-B0pDT9vy.js";import{t as F}from"./OverviewTelemetryCard-CRVn1m8i.js";function I({onAddNode:e}){let i=s(),{t:a}=t(),o=O();return(0,L.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,L.jsx)(_,{title:a(`overview.title`),freshness:a(`overview.updatedAt`,{time:T(o.freshTs,!0),sse:o.sseStatusLabel})}),o.overviewError?(0,L.jsx)(v,{severity:`error`,code:a(`overview.fetchErrorCode`),message:o.overviewError,action:{label:a(`overview.retry`),onClick:o.refetchOverview}}):null,o.isInitialLoading?(0,L.jsxs)(`div`,{"data-testid":`overview-skeleton`,className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,L.jsx)(`div`,{className:`col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-6 xl:col-span-12 xl:grid-cols-5`,children:[`lg:col-span-3 xl:col-span-1`,`lg:col-span-3 xl:col-span-1`,`lg:col-span-2 xl:col-span-1`,`lg:col-span-2 xl:col-span-1`,`sm:col-span-2 lg:col-span-2 xl:col-span-1`].map((e,t)=>(0,L.jsx)(f,{variant:`card`,className:e},t))}),(0,L.jsx)(f,{variant:`chart`,className:`col-span-1 md:col-span-8 xl:col-span-8`}),(0,L.jsx)(f,{variant:`chart`,className:`col-span-1 md:col-span-4 xl:col-span-4`}),[`xl:col-span-5`,`xl:col-span-4`,`xl:col-span-3`].map(e=>(0,L.jsx)(f,{variant:`row`,className:`col-span-1 h-44 md:col-span-4 ${e}`},e))]}):(0,L.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,L.jsx)(P,{aggregates:o.fleetAggregates,traffic:o.trafficSummary,subscriptions:o.subCounts,alerts:o.alertSummary}),o.nodes.length===0?(0,L.jsx)(n,{className:`col-span-1 md:col-span-8 xl:col-span-12`,icon:(0,L.jsx)(b,{size:20}),headingLevel:`h2`,title:a(`overview.emptyClusterTitle`),description:a(`overview.emptyClusterDesc`),primaryAction:{label:a(`overview.addNodeCta`),leftIcon:(0,L.jsx)(r,{size:14}),onClick:()=>e?e():void i({to:`/nodes`,search:{action:`new`}})},secondaryAction:{label:a(`overview.configureProviders`),onClick:()=>void i({to:`/providers`})}}):null,(0,L.jsx)(F,{className:`col-span-1 md:col-span-8 xl:col-span-8`,nodes:o.nodes,selectedTarget:o.effectiveTarget,onSelectTarget:o.setSelectedTarget,activeMetric:o.activeMetric,onMetricChange:o.setActiveMetric,range:o.range,onRangeChange:o.setRange,series:o.chartSeries,labels:o.chartLabels,tabs:o.chartTabs,loading:o.timeseriesLoading,error:o.timeseriesError,onRetry:o.refetchTimeseries}),(0,L.jsx)(M,{className:`col-span-1 md:col-span-4 xl:col-span-4`,aggregates:o.fleetAggregates,gatewaysCount:o.gateways.length,unmutedFiringAlerts:o.alertSummary.unmutedFiringCount}),(0,L.jsx)(N,{className:`col-span-1 md:col-span-8 xl:col-span-5`,rows:o.visibleFleetRows,totalNodesCount:o.nodes.length,enabledNodesCount:o.fleetAggregates.enabledCount,scope:o.fleetScope,onScopeChange:o.setFleetScope,washedNodeIds:o.washedNodeIds,reducedMotion:o.reducedMotion,busyActions:o.nodeBusyActions,rowErrors:o.nodeRowErrors,onSyncNode:o.syncNode,onRequestRestart:o.setRestartTarget}),(0,L.jsx)(E,{className:`col-span-1 md:col-span-4 xl:col-span-4`,firingEvents:o.alertSummary.firing,resolvedEvents:o.alertSummary.resolved,activeMutes:o.activeMutes,mutedAlertIds:o.mutedAlertIds,mutingAlertId:o.mutingAlertId,washedAlertIds:o.washedAlertIds,reducedMotion:o.reducedMotion,totalNodesCount:o.nodes.length,needsAttentionCount:o.fleetAggregates.needsAttentionCount,unmutedFiringCount:o.alertSummary.unmutedFiringCount,onMuteAlert1h:o.muteAlert1h}),(0,L.jsx)(D,{className:`col-span-1 md:col-span-4 xl:col-span-3`,entries:o.recentAudit,loading:o.auditLoading,error:o.auditError,onRetry:o.refetchAudit})]}),(0,L.jsx)(c,{open:o.restartTarget!==null,onOpenChange:e=>!e&&!o.restarting&&o.setRestartTarget(null),variant:`destructive`,title:o.restartTarget?a(`overview.restartTitle`,{name:o.restartTarget.name}):a(`overview.restartTitleFallback`),description:a(`overview.restartDescription`),confirmLabel:a(`overview.restartConfirm`),loading:o.restarting,onConfirm:o.confirmRestartNode})]})}var L;function R(){return(R=e((()=>{S(),w(),a(),p(),k(),L=y()})))()}var z,B,V,H,U,W,G,K;function q(){return(q=e((()=>{m(),u(),C(),g(),o(),A(),R(),z=y(),i(),{expect:B}=__STORYBOOK_MODULE_TEST__,V=x.meta({title:`Pages/OverviewPage`,component:I,parameters:{layout:`padded`},decorators:[e=>(0,z.jsx)(j,{enabled:!1,children:(0,z.jsx)(e,{})})],beforeEach({msw:e}){e.use(...d)}}),H=V.story({play:async({canvas:e})=>{await B(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await B(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument(),await B(e.queryByRole(`button`,{name:/Add Node/i})).not.toBeInTheDocument(),await B(e.getByText(`Cluster Throughput`).closest(`a`)).toHaveAttribute(`href`,`/nodes`),await B(e.queryByText(/Quota Pool/i)).not.toBeInTheDocument(),await B(e.queryByText(/Unlimited/i)).not.toBeInTheDocument()}}),U=V.story({beforeEach({msw:e}){e.use(l.get(`/api/v1/metrics/summary`,()=>h.json({active_alerts_count:0,active_subscriptions:0,active_users:0,total_subscriptions:0,total_users:0,nodes:[]})),l.get(`/api/v1/nodes`,()=>h.json({items:[]})),l.get(`/api/v1/gateways`,()=>h.json({items:[]})),l.get(`/api/v1/alerts/events`,()=>h.json({items:[]})),l.get(`/api/v1/alerts/mutes`,()=>h.json({items:[]})),l.get(`/api/v1/subscriptions`,()=>h.json({items:[]})),l.get(`/api/v1/audit`,()=>h.json({items:[]})))},play:async({canvas:e})=>{await B(await e.findByRole(`heading`,{name:`No nodes registered yet`})).toBeVisible(),await B(e.getAllByRole(`button`,{name:`Add Node`})).toHaveLength(1),await B(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument()}}),W=V.story({beforeEach({msw:e}){e.use(l.get(`/api/v1/metrics/summary`,()=>h.json({code:`internal_error`,error:`Database read failed`},{status:500})))},play:async({canvas:e})=>{await B(await e.findByText(`OVERVIEW FETCH ERROR`)).toBeVisible()}}),G=V.story({globals:{locale:`ru`},play:async({canvas:e})=>{await B(await e.findByRole(`heading`,{name:`Обзор кластера`})).toBeVisible(),await B(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await B(e.queryByRole(`button`,{name:/Проверить IP/i})).not.toBeInTheDocument(),await B(e.queryByRole(`button`,{name:/Добавить узел/i})).not.toBeInTheDocument()}}),K=[`DefaultCluster`,`EmptyCluster`,`FetchError`,`RussianLocale`],H.input.parameters={...H.input.parameters,docs:{...H.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('fleet-node-row-1')).toBeVisible();
    await expect(canvas.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
    await expect(canvas.queryByRole('button', { name: /Add Node/i })).not.toBeInTheDocument();
    await expect(canvas.getByText('Cluster Throughput').closest('a')).toHaveAttribute('href', '/nodes');
    await expect(canvas.queryByText(/Quota Pool/i)).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Unlimited/i)).not.toBeInTheDocument();
  },
})`,...H.input.parameters?.docs?.source}}},U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/metrics/summary', () =>
        HttpResponse.json({
          active_alerts_count: 0,
          active_subscriptions: 0,
          active_users: 0,
          total_subscriptions: 0,
          total_users: 0,
          nodes: [],
        }),
      ),
      http.get('/api/v1/nodes', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/gateways', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/alerts/events', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/alerts/mutes', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/subscriptions', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/audit', () => HttpResponse.json({ items: [] })),
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'No nodes registered yet' })).toBeVisible();
    await expect(canvas.getAllByRole('button', { name: 'Add Node' })).toHaveLength(1);
    await expect(canvas.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
  },
})`,...U.input.parameters?.docs?.source}}},W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/metrics/summary', () =>
        HttpResponse.json({ code: 'internal_error', error: 'Database read failed' }, { status: 500 }),
      ),
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('OVERVIEW FETCH ERROR')).toBeVisible();
  },
})`,...W.input.parameters?.docs?.source}}},G.input.parameters={...G.input.parameters,docs:{...G.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'Обзор кластера' })).toBeVisible();
    await expect(await canvas.findByTestId('fleet-node-row-1')).toBeVisible();
    await expect(canvas.queryByRole('button', { name: /Проверить IP/i })).not.toBeInTheDocument();
    await expect(canvas.queryByRole('button', { name: /Добавить узел/i })).not.toBeInTheDocument();
  },
})`,...G.input.parameters?.docs?.source}}}})))()}q();export{H as DefaultCluster,U as EmptyCluster,W as FetchError,G as RussianLocale,K as __namedExportsOrder};