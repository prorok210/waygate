import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{J as r,K as i,Y as a,a as o,i as s,n as c,q as l,t as u}from"./preview-DLgyHq4X.js";import{t as d}from"./jsx-runtime-DclU3Yl9.js";import{s as f,u as p}from"./NodeCoreTab-Dxs0oqOq.js";import{i as m,n as h,s as g,t as _}from"./overview-CMf0XyhY.js";import{D as v,Dt as y,K as b,Qt as x,Tt as S,W as C,c as w,ht as T,kn as E,kt as D,qn as O,t as k}from"./i18n-B8mwG6dH.js";import{i as A,r as j}from"./is-common-asset-request-Bln-NyXz.js";import{t as M}from"./FleetHealthCard-Uzu-Kzow.js";import{t as N}from"./LiveFleetList-C31pkiJl.js";import{t as P}from"./OverviewKpiGrid-DWShrEy_.js";import{t as F}from"./OverviewTelemetryCard-D59PrL_F.js";function I({onAddNode:e}){let t=a(),{t:n}=O(),r=g();return(0,L.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,L.jsx)(v,{title:n(`overview.title`),freshness:n(`overview.updatedAt`,{time:C(r.freshTs,!0),sse:r.sseStatusLabel})}),r.overviewError?(0,L.jsx)(y,{severity:`error`,code:n(`overview.fetchErrorCode`),message:r.overviewError,action:{label:n(`overview.retry`),onClick:r.refetchOverview}}):null,r.isInitialLoading?(0,L.jsxs)(`div`,{"data-testid":`overview-skeleton`,className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,L.jsx)(`div`,{className:`col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-6 xl:col-span-12 xl:grid-cols-5`,children:[`lg:col-span-3 xl:col-span-1`,`lg:col-span-3 xl:col-span-1`,`lg:col-span-2 xl:col-span-1`,`lg:col-span-2 xl:col-span-1`,`sm:col-span-2 lg:col-span-2 xl:col-span-1`].map((e,t)=>(0,L.jsx)(S,{variant:`card`,className:e},t))}),(0,L.jsx)(S,{variant:`chart`,className:`col-span-1 md:col-span-8 xl:col-span-8`}),(0,L.jsx)(S,{variant:`chart`,className:`col-span-1 md:col-span-4 xl:col-span-4`}),[`xl:col-span-5`,`xl:col-span-4`,`xl:col-span-3`].map(e=>(0,L.jsx)(S,{variant:`row`,className:`col-span-1 h-44 md:col-span-4 ${e}`},e))]}):(0,L.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,L.jsx)(P,{aggregates:r.fleetAggregates,traffic:r.trafficSummary,subscriptions:r.subCounts,alerts:r.alertSummary}),r.nodes.length===0?(0,L.jsx)(T,{className:`col-span-1 md:col-span-8 xl:col-span-12`,icon:(0,L.jsx)(E,{size:20}),headingLevel:`h2`,title:n(`overview.emptyClusterTitle`),description:n(`overview.emptyClusterDesc`),primaryAction:{label:n(`overview.addNodeCta`),leftIcon:(0,L.jsx)(x,{size:14}),onClick:()=>e?e():void t({to:`/nodes`,search:{action:`new`}})},secondaryAction:{label:n(`overview.configureProviders`),onClick:()=>void t({to:`/providers`})}}):null,(0,L.jsx)(F,{className:`col-span-1 md:col-span-8 xl:col-span-8`,nodes:r.nodes,selectedTarget:r.effectiveTarget,onSelectTarget:r.setSelectedTarget,activeMetric:r.activeMetric,onMetricChange:r.setActiveMetric,range:r.range,onRangeChange:r.setRange,series:r.chartSeries,labels:r.chartLabels,tabs:r.chartTabs,loading:r.timeseriesLoading,error:r.timeseriesError,onRetry:r.refetchTimeseries}),(0,L.jsx)(M,{className:`col-span-1 md:col-span-4 xl:col-span-4`,aggregates:r.fleetAggregates,gatewaysCount:r.gateways.length,unmutedFiringAlerts:r.alertSummary.unmutedFiringCount}),(0,L.jsx)(N,{className:`col-span-1 md:col-span-8 xl:col-span-5`,rows:r.visibleFleetRows,totalNodesCount:r.nodes.length,enabledNodesCount:r.fleetAggregates.enabledCount,scope:r.fleetScope,onScopeChange:r.setFleetScope,washedNodeIds:r.washedNodeIds,reducedMotion:r.reducedMotion,busyActions:r.nodeBusyActions,rowErrors:r.nodeRowErrors,onSyncNode:r.syncNode,onRequestRestart:r.setRestartTarget}),(0,L.jsx)(m,{className:`col-span-1 md:col-span-4 xl:col-span-4`,firingEvents:r.alertSummary.firing,resolvedEvents:r.alertSummary.resolved,activeMutes:r.activeMutes,mutedAlertIds:r.mutedAlertIds,mutingAlertId:r.mutingAlertId,washedAlertIds:r.washedAlertIds,reducedMotion:r.reducedMotion,totalNodesCount:r.nodes.length,needsAttentionCount:r.fleetAggregates.needsAttentionCount,unmutedFiringCount:r.alertSummary.unmutedFiringCount,onMuteAlert1h:r.muteAlert1h}),(0,L.jsx)(h,{className:`col-span-1 md:col-span-4 xl:col-span-3`,entries:r.recentAudit,loading:r.auditLoading,error:r.auditError,onRetry:r.refetchAudit})]}),(0,L.jsx)(D,{open:r.restartTarget!==null,onOpenChange:e=>!e&&!r.restarting&&r.setRestartTarget(null),variant:`destructive`,title:r.restartTarget?n(`overview.restartTitle`,{name:r.restartTarget.name}):n(`overview.restartTitleFallback`),description:n(`overview.restartDescription`),confirmLabel:n(`overview.restartConfirm`),loading:r.restarting,onConfirm:r.confirmRestartNode})]})}var L;function R(){return(R=e((()=>{r(),b(),w(),k(),_(),L=d()})))()}var z,B,V,H,U,W,G,K;function q(){return(q=e((()=>{n(),l(),A(),u(),o(),f(),R(),z=d(),t(),{expect:B}=__STORYBOOK_MODULE_TEST__,V=c.meta({title:`Pages/OverviewPage`,component:I,parameters:{layout:`padded`},decorators:[e=>(0,z.jsx)(p,{enabled:!1,children:(0,z.jsx)(e,{})})],beforeEach({msw:e}){e.use(...s)}}),H=V.story({play:async({canvas:e})=>{await B(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await B(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument(),await B(e.queryByRole(`button`,{name:/Add Node/i})).not.toBeInTheDocument(),await B(e.getByText(`Cluster Throughput`).closest(`a`)).toHaveAttribute(`href`,`/nodes`),await B(e.queryByText(/Quota Pool/i)).not.toBeInTheDocument(),await B(e.queryByText(/Unlimited/i)).not.toBeInTheDocument()}}),U=V.story({beforeEach({msw:e}){e.use(i.get(`/api/v1/metrics/summary`,()=>j.json({active_alerts_count:0,active_subscriptions:0,active_users:0,total_subscriptions:0,total_users:0,nodes:[]})),i.get(`/api/v1/nodes`,()=>j.json({items:[]})),i.get(`/api/v1/gateways`,()=>j.json({items:[]})),i.get(`/api/v1/alerts/events`,()=>j.json({items:[]})),i.get(`/api/v1/alerts/mutes`,()=>j.json({items:[]})),i.get(`/api/v1/subscriptions`,()=>j.json({items:[]})),i.get(`/api/v1/audit`,()=>j.json({items:[]})))},play:async({canvas:e})=>{await B(await e.findByRole(`heading`,{name:`No nodes registered yet`})).toBeVisible(),await B(e.getAllByRole(`button`,{name:`Add Node`})).toHaveLength(1),await B(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument()}}),W=V.story({beforeEach({msw:e}){e.use(i.get(`/api/v1/metrics/summary`,()=>j.json({code:`internal_error`,error:`Database read failed`},{status:500})))},play:async({canvas:e})=>{await B(await e.findByText(`OVERVIEW FETCH ERROR`)).toBeVisible()}}),G=V.story({globals:{locale:`ru`},play:async({canvas:e})=>{await B(await e.findByRole(`heading`,{name:`Обзор кластера`})).toBeVisible(),await B(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await B(e.queryByRole(`button`,{name:/Проверить IP/i})).not.toBeInTheDocument(),await B(e.queryByRole(`button`,{name:/Добавить узел/i})).not.toBeInTheDocument()}}),K=[`DefaultCluster`,`EmptyCluster`,`FetchError`,`RussianLocale`],H.input.parameters={...H.input.parameters,docs:{...H.input.parameters?.docs,source:{originalSource:`meta.story({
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