import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{$t as r,Qt as i,Ut as a,Wt as o,a as s,i as c,n as l,t as u}from"./preview-DaDEc0C3.js";import{t as d}from"./jsx-runtime-DclU3Yl9.js";import{i as f,n as p,s as m,t as h}from"./overview-DyMzYLmt.js";import{It as g,J as _,Mt as v,Pt as y,St as b,X as x,Yn as S,j as C,mr as w,r as T,u as E,un as D}from"./queryString-C_JwaEUr.js";import{i as O,r as k}from"./is-common-asset-request-Bln-NyXz.js";import{i as A,s as j}from"./chains-Dq3DXCAl.js";import{t as M}from"./LiveFleetList-L0gRFV19.js";import{t as N}from"./OverviewKpiGrid-DYfca_SH.js";import{t as P}from"./OverviewTelemetryCard-C5w48aSq.js";function F({onAddNode:e}){let t=r(),{t:n}=w(),i=m();return(0,I.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,I.jsx)(C,{title:n(`overview.title`),freshness:n(`overview.updatedAt`,{time:_(i.freshTs,!0),sse:i.sseStatusLabel})}),i.overviewError?(0,I.jsx)(y,{severity:`error`,code:n(`overview.fetchErrorCode`),message:i.overviewError,action:{label:n(`overview.retry`),onClick:i.refetchOverview}}):null,i.isInitialLoading?(0,I.jsxs)(`div`,{"data-testid":`overview-skeleton`,className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,I.jsx)(`div`,{className:`col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-3 xl:col-span-12 xl:grid-cols-5`,children:Array.from({length:5},(e,t)=>(0,I.jsx)(v,{variant:`card`},t))}),(0,I.jsx)(v,{variant:`chart`,className:`col-span-1 md:col-span-8 xl:col-span-12`}),(0,I.jsx)(v,{variant:`row`,className:`col-span-1 h-64 md:col-span-8 xl:col-span-7`}),(0,I.jsxs)(`div`,{className:`col-span-1 grid grid-cols-1 gap-4 md:col-span-8 md:grid-cols-2 xl:col-span-5 xl:flex xl:flex-col`,children:[(0,I.jsx)(v,{variant:`row`,className:`h-44`}),(0,I.jsx)(v,{variant:`row`,className:`h-44`})]})]}):(0,I.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,I.jsx)(N,{aggregates:i.fleetAggregates,traffic:i.trafficSummary,subscriptions:i.subCounts,alerts:i.alertSummary}),i.nodes.length===0?(0,I.jsx)(b,{className:`col-span-1 md:col-span-8 xl:col-span-12`,icon:(0,I.jsx)(S,{size:20}),headingLevel:`h2`,title:n(`overview.emptyClusterTitle`),description:n(`overview.emptyClusterDesc`),primaryAction:{label:n(`overview.addNodeCta`),leftIcon:(0,I.jsx)(D,{size:14}),onClick:()=>e?e():void t({to:`/nodes`,search:{action:`new`}})},secondaryAction:{label:n(`overview.configureProviders`),onClick:()=>void t({to:`/providers`})}}):null,(0,I.jsx)(P,{className:`col-span-1 md:col-span-8 xl:col-span-12`,nodes:i.nodes,selectedTarget:i.effectiveTarget,onSelectTarget:i.setSelectedTarget,activeMetric:i.activeMetric,onMetricChange:i.setActiveMetric,range:i.range,onRangeChange:i.setRange,series:i.chartSeries,labels:i.chartLabels,tabs:i.chartTabs,loading:i.timeseriesLoading,error:i.timeseriesError,onRetry:i.refetchTimeseries}),(0,I.jsx)(M,{className:`col-span-1 self-start md:col-span-8 xl:col-span-7`,rows:i.visibleFleetRows,totalNodesCount:i.nodes.length,enabledNodesCount:i.fleetAggregates.enabledCount,scope:i.fleetScope,onScopeChange:i.setFleetScope,washedNodeIds:i.washedNodeIds,reducedMotion:i.reducedMotion,busyActions:i.nodeBusyActions,rowErrors:i.nodeRowErrors,onSyncNode:i.syncNode,onRequestRestart:i.setRestartTarget}),(0,I.jsxs)(`div`,{className:`col-span-1 grid grid-cols-1 items-start gap-4 md:col-span-8 md:grid-cols-2 xl:col-span-5 xl:flex xl:flex-col`,children:[(0,I.jsx)(f,{className:`w-full`,firingEvents:i.alertSummary.firing,resolvedEvents:i.alertSummary.resolved,activeMutes:i.activeMutes,mutedAlertIds:i.mutedAlertIds,mutingAlertId:i.mutingAlertId,washedAlertIds:i.washedAlertIds,reducedMotion:i.reducedMotion,totalNodesCount:i.nodes.length,needsAttentionCount:i.fleetAggregates.needsAttentionCount,unmutedFiringCount:i.alertSummary.unmutedFiringCount,onMuteAlert1h:i.muteAlert1h}),(0,I.jsx)(p,{className:`w-full`,entries:i.recentAudit,loading:i.auditLoading,error:i.auditError,onRetry:i.refetchAudit})]})]}),(0,I.jsx)(g,{open:i.restartTarget!==null,onOpenChange:e=>!e&&!i.restarting&&i.setRestartTarget(null),variant:`destructive`,title:i.restartTarget?n(`overview.restartTitle`,{name:i.restartTarget.name}):n(`overview.restartTitleFallback`),description:n(`overview.restartDescription`),confirmLabel:n(`overview.restartConfirm`),loading:i.restarting,onConfirm:i.confirmRestartNode})]})}var I;function L(){return(L=e((()=>{i(),x(),E(),T(),h(),I=d()})))()}var R,z,B,V,H,U,W,G;function K(){return(K=e((()=>{n(),o(),O(),u(),s(),A(),L(),R=d(),t(),{expect:z}=__STORYBOOK_MODULE_TEST__,B=l.meta({title:`Pages/OverviewPage`,component:F,parameters:{layout:`padded`},decorators:[e=>(0,R.jsx)(j,{enabled:!1,children:(0,R.jsx)(e,{})})],beforeEach({msw:e}){e.use(...c)}}),V=B.story({play:async({canvas:e})=>{await z(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await z(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument(),await z(e.queryByRole(`button`,{name:/Add Node/i})).not.toBeInTheDocument(),await z(e.getByText(`Cluster Throughput`).closest(`a`)).toHaveAttribute(`href`,`/nodes`),await z(e.queryByText(/Quota Pool/i)).not.toBeInTheDocument(),await z(e.queryByText(/Unlimited/i)).not.toBeInTheDocument()}}),H=B.story({beforeEach({msw:e}){e.use(a.get(`/api/v1/metrics/summary`,()=>k.json({active_alerts_count:0,active_subscriptions:0,active_users:0,total_subscriptions:0,total_users:0,nodes:[]})),a.get(`/api/v1/nodes`,()=>k.json({items:[]})),a.get(`/api/v1/gateways`,()=>k.json({items:[]})),a.get(`/api/v1/alerts/events`,()=>k.json({items:[]})),a.get(`/api/v1/alerts/mutes`,()=>k.json({items:[]})),a.get(`/api/v1/subscriptions`,()=>k.json({items:[]})),a.get(`/api/v1/audit`,()=>k.json({items:[]})),a.get(`/api/v1/ip/checks`,()=>k.json({items:[]})),a.get(`/api/v1/ip/rotations`,()=>k.json({items:[]})))},play:async({canvas:e})=>{await z(await e.findByRole(`heading`,{name:`No nodes registered yet`})).toBeVisible(),await z(e.getAllByRole(`button`,{name:`Add Node`})).toHaveLength(1),await z(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument()}}),U=B.story({beforeEach({msw:e}){e.use(a.get(`/api/v1/metrics/summary`,()=>k.json({code:`internal_error`,error:`Database read failed`},{status:500})))},play:async({canvas:e})=>{await z(await e.findByText(`OVERVIEW FETCH ERROR`)).toBeVisible()}}),W=B.story({globals:{locale:`ru`},play:async({canvas:e})=>{await z(await e.findByRole(`heading`,{name:`Обзор кластера`})).toBeVisible(),await z(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await z(e.queryByRole(`button`,{name:/Проверить IP/i})).not.toBeInTheDocument(),await z(e.queryByRole(`button`,{name:/Добавить узел/i})).not.toBeInTheDocument()}}),G=[`DefaultCluster`,`EmptyCluster`,`FetchError`,`RussianLocale`],V.input.parameters={...V.input.parameters,docs:{...V.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('fleet-node-row-1')).toBeVisible();
    await expect(canvas.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
    await expect(canvas.queryByRole('button', { name: /Add Node/i })).not.toBeInTheDocument();
    await expect(canvas.getByText('Cluster Throughput').closest('a')).toHaveAttribute('href', '/nodes');
    await expect(canvas.queryByText(/Quota Pool/i)).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Unlimited/i)).not.toBeInTheDocument();
  },
})`,...V.input.parameters?.docs?.source}}},H.input.parameters={...H.input.parameters,docs:{...H.input.parameters?.docs,source:{originalSource:`meta.story({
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
      http.get('/api/v1/ip/checks', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/ip/rotations', () => HttpResponse.json({ items: [] })),
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'No nodes registered yet' })).toBeVisible();
    await expect(canvas.getAllByRole('button', { name: 'Add Node' })).toHaveLength(1);
    await expect(canvas.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
  },
})`,...H.input.parameters?.docs?.source}}},U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...U.input.parameters?.docs?.source}}},W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'Обзор кластера' })).toBeVisible();
    await expect(await canvas.findByTestId('fleet-node-row-1')).toBeVisible();
    await expect(canvas.queryByRole('button', { name: /Проверить IP/i })).not.toBeInTheDocument();
    await expect(canvas.queryByRole('button', { name: /Добавить узел/i })).not.toBeInTheDocument();
  },
})`,...W.input.parameters?.docs?.source}}}})))()}K();export{V as DefaultCluster,H as EmptyCluster,U as FetchError,W as RussianLocale,G as __namedExportsOrder};