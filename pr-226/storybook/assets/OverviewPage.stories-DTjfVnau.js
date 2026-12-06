import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{At as r,a as i,bt as a,i as o,kt as s,n as c,t as l,xt as u}from"./preview-Cara1p0n.js";import{t as d}from"./jsx-runtime-DclU3Yl9.js";import{i as f,n as p,s as m,t as h}from"./overview-CCXxMFOP.js";import{$n as g,At as _,Fn as v,J as y,K as b,Mt as x,Pt as S,bt as C,k as w,r as T,rn as E,u as D}from"./queryString-iEK3LcCe.js";import{i as O,r as k}from"./is-common-asset-request-Bln-NyXz.js";import{i as A,s as j}from"./chains-CoLRzr4-.js";import{t as M}from"./FleetHealthCard-BR9DXEjB.js";import{t as N}from"./LiveFleetList-Cy3liNpd.js";import{t as P}from"./OverviewKpiGrid-CotvHIU1.js";import{t as F}from"./OverviewTelemetryCard-CvjSrEIs.js";function I({onAddNode:e}){let t=r(),{t:n}=g(),i=m();return(0,L.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,L.jsx)(w,{title:n(`overview.title`),freshness:n(`overview.updatedAt`,{time:b(i.freshTs,!0),sse:i.sseStatusLabel})}),i.overviewError?(0,L.jsx)(x,{severity:`error`,code:n(`overview.fetchErrorCode`),message:i.overviewError,action:{label:n(`overview.retry`),onClick:i.refetchOverview}}):null,i.isInitialLoading?(0,L.jsxs)(`div`,{"data-testid":`overview-skeleton`,className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,L.jsx)(`div`,{className:`col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-6 xl:col-span-12 xl:grid-cols-5`,children:[`lg:col-span-3 xl:col-span-1`,`lg:col-span-3 xl:col-span-1`,`lg:col-span-2 xl:col-span-1`,`lg:col-span-2 xl:col-span-1`,`sm:col-span-2 lg:col-span-2 xl:col-span-1`].map((e,t)=>(0,L.jsx)(_,{variant:`card`,className:e},t))}),(0,L.jsx)(_,{variant:`chart`,className:`col-span-1 md:col-span-8 xl:col-span-8`}),(0,L.jsx)(_,{variant:`chart`,className:`col-span-1 md:col-span-4 xl:col-span-4`}),[`xl:col-span-5`,`xl:col-span-4`,`xl:col-span-3`].map(e=>(0,L.jsx)(_,{variant:`row`,className:`col-span-1 h-44 md:col-span-4 ${e}`},e))]}):(0,L.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,L.jsx)(P,{aggregates:i.fleetAggregates,traffic:i.trafficSummary,subscriptions:i.subCounts,alerts:i.alertSummary}),i.nodes.length===0?(0,L.jsx)(C,{className:`col-span-1 md:col-span-8 xl:col-span-12`,icon:(0,L.jsx)(v,{size:20}),headingLevel:`h2`,title:n(`overview.emptyClusterTitle`),description:n(`overview.emptyClusterDesc`),primaryAction:{label:n(`overview.addNodeCta`),leftIcon:(0,L.jsx)(E,{size:14}),onClick:()=>e?e():void t({to:`/nodes`,search:{action:`new`}})},secondaryAction:{label:n(`overview.configureProviders`),onClick:()=>void t({to:`/providers`})}}):null,(0,L.jsx)(F,{className:`col-span-1 md:col-span-8 xl:col-span-8`,nodes:i.nodes,selectedTarget:i.effectiveTarget,onSelectTarget:i.setSelectedTarget,activeMetric:i.activeMetric,onMetricChange:i.setActiveMetric,range:i.range,onRangeChange:i.setRange,series:i.chartSeries,labels:i.chartLabels,tabs:i.chartTabs,loading:i.timeseriesLoading,error:i.timeseriesError,onRetry:i.refetchTimeseries}),(0,L.jsx)(M,{className:`col-span-1 md:col-span-4 xl:col-span-4`,aggregates:i.fleetAggregates,gatewaysCount:i.gateways.length,unmutedFiringAlerts:i.alertSummary.unmutedFiringCount}),(0,L.jsx)(N,{className:`col-span-1 md:col-span-8 xl:col-span-5`,rows:i.visibleFleetRows,totalNodesCount:i.nodes.length,enabledNodesCount:i.fleetAggregates.enabledCount,scope:i.fleetScope,onScopeChange:i.setFleetScope,washedNodeIds:i.washedNodeIds,reducedMotion:i.reducedMotion,busyActions:i.nodeBusyActions,rowErrors:i.nodeRowErrors,onSyncNode:i.syncNode,onRequestRestart:i.setRestartTarget}),(0,L.jsx)(f,{className:`col-span-1 md:col-span-4 xl:col-span-4`,firingEvents:i.alertSummary.firing,resolvedEvents:i.alertSummary.resolved,activeMutes:i.activeMutes,mutedAlertIds:i.mutedAlertIds,mutingAlertId:i.mutingAlertId,washedAlertIds:i.washedAlertIds,reducedMotion:i.reducedMotion,totalNodesCount:i.nodes.length,needsAttentionCount:i.fleetAggregates.needsAttentionCount,unmutedFiringCount:i.alertSummary.unmutedFiringCount,onMuteAlert1h:i.muteAlert1h}),(0,L.jsx)(p,{className:`col-span-1 md:col-span-4 xl:col-span-3`,entries:i.recentAudit,loading:i.auditLoading,error:i.auditError,onRetry:i.refetchAudit})]}),(0,L.jsx)(S,{open:i.restartTarget!==null,onOpenChange:e=>!e&&!i.restarting&&i.setRestartTarget(null),variant:`destructive`,title:i.restartTarget?n(`overview.restartTitle`,{name:i.restartTarget.name}):n(`overview.restartTitleFallback`),description:n(`overview.restartDescription`),confirmLabel:n(`overview.restartConfirm`),loading:i.restarting,onConfirm:i.confirmRestartNode})]})}var L;function R(){return(R=e((()=>{s(),y(),D(),T(),h(),L=d()})))()}var z,B,V,H,U,W,G,K;function q(){return(q=e((()=>{n(),u(),O(),l(),i(),A(),R(),z=d(),t(),{expect:B}=__STORYBOOK_MODULE_TEST__,V=c.meta({title:`Pages/OverviewPage`,component:I,parameters:{layout:`padded`},decorators:[e=>(0,z.jsx)(j,{enabled:!1,children:(0,z.jsx)(e,{})})],beforeEach({msw:e}){e.use(...o)}}),H=V.story({play:async({canvas:e})=>{await B(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await B(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument(),await B(e.queryByRole(`button`,{name:/Add Node/i})).not.toBeInTheDocument(),await B(e.getByText(`Cluster Throughput`).closest(`a`)).toHaveAttribute(`href`,`/nodes`),await B(e.queryByText(/Quota Pool/i)).not.toBeInTheDocument(),await B(e.queryByText(/Unlimited/i)).not.toBeInTheDocument()}}),U=V.story({beforeEach({msw:e}){e.use(a.get(`/api/v1/metrics/summary`,()=>k.json({active_alerts_count:0,active_subscriptions:0,active_users:0,total_subscriptions:0,total_users:0,nodes:[]})),a.get(`/api/v1/nodes`,()=>k.json({items:[]})),a.get(`/api/v1/gateways`,()=>k.json({items:[]})),a.get(`/api/v1/alerts/events`,()=>k.json({items:[]})),a.get(`/api/v1/alerts/mutes`,()=>k.json({items:[]})),a.get(`/api/v1/subscriptions`,()=>k.json({items:[]})),a.get(`/api/v1/audit`,()=>k.json({items:[]})))},play:async({canvas:e})=>{await B(await e.findByRole(`heading`,{name:`No nodes registered yet`})).toBeVisible(),await B(e.getAllByRole(`button`,{name:`Add Node`})).toHaveLength(1),await B(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument()}}),W=V.story({beforeEach({msw:e}){e.use(a.get(`/api/v1/metrics/summary`,()=>k.json({code:`internal_error`,error:`Database read failed`},{status:500})))},play:async({canvas:e})=>{await B(await e.findByText(`OVERVIEW FETCH ERROR`)).toBeVisible()}}),G=V.story({globals:{locale:`ru`},play:async({canvas:e})=>{await B(await e.findByRole(`heading`,{name:`Обзор кластера`})).toBeVisible(),await B(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await B(e.queryByRole(`button`,{name:/Проверить IP/i})).not.toBeInTheDocument(),await B(e.queryByRole(`button`,{name:/Добавить узел/i})).not.toBeInTheDocument()}}),K=[`DefaultCluster`,`EmptyCluster`,`FetchError`,`RussianLocale`],H.input.parameters={...H.input.parameters,docs:{...H.input.parameters?.docs,source:{originalSource:`meta.story({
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