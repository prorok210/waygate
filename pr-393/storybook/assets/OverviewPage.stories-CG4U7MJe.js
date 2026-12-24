import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-B51suljD.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{i as o,l as s,n as c,o as l,t as u}from"./overview-DznuqNPs.js";import{B as d,R as f,St as p,_ as m,mt as h,t as g}from"./ui-fzvBenCK.js";import{U as _,m as v,t as y}from"./i18n-CSbIK2kp.js";import{n as b,t as x}from"./useNavigate-B6hgDbNp.js";import{s as S,t as C}from"./auth-CNPKxrIJ.js";import{n as w,t as T}from"./http-response-BkOidJ8Q.js";import{n as E,t as D}from"./http-T9733LiY.js";import{r as O,t as k}from"./handlers-DNTBWHlX.js";import{i as A,t as j}from"./live-BiP8IKg8.js";import{t as M}from"./LiveFleetList-dFMREsAT.js";import{t as N}from"./OverviewKpiGrid-B_buvER9.js";import{t as P}from"./OverviewTelemetryCard-DUfRme3X.js";function F({onAddNode:e}){let t=b(),{t:n}=v(),{canMutate:r}=S(),i=s(),a=()=>e?e():void t({to:`/nodes`,search:{action:`new`}});return(0,I.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,I.jsx)(m,{title:n(`overview.title`),freshness:n(`overview.updatedAt`,{time:f(i.freshTs,!0),sse:i.sseStatusLabel})}),i.overviewError?(0,I.jsx)(_,{severity:`error`,code:n(`overview.fetchErrorCode`),message:i.overviewError,action:{label:n(`overview.retry`),onClick:i.refetchOverview}}):null,i.isInitialLoading?(0,I.jsxs)(`div`,{"data-testid":`overview-skeleton`,className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,I.jsx)(`div`,{className:`col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-6 xl:col-span-12 xl:grid-cols-5`,children:Array.from({length:5},(e,t)=>(0,I.jsx)(`div`,{className:t<3?`sm:col-span-1 lg:col-span-2 xl:col-span-1`:t===3?`sm:col-span-1 lg:col-span-3 xl:col-span-1`:`sm:col-span-2 lg:col-span-3 xl:col-span-1`,children:(0,I.jsx)(h,{variant:`card`})},t))}),(0,I.jsx)(h,{variant:`chart`,className:`col-span-1 md:col-span-8 xl:col-span-12`}),(0,I.jsx)(h,{variant:`row`,className:`col-span-1 h-64 md:col-span-8 xl:col-span-4`}),(0,I.jsx)(h,{variant:`row`,className:`col-span-1 h-64 md:col-span-4 xl:col-span-4`}),(0,I.jsx)(h,{variant:`row`,className:`col-span-1 h-64 md:col-span-4 xl:col-span-4`})]}):!i.overviewError&&i.nodes.length===0?(0,I.jsx)(l,{hasNodes:!1,hasConfiguredCore:!1,hasChains:i.onboarding.hasChains,hasSubscriptions:i.onboarding.hasSubscriptions,canMutate:r,onAddNode:a}):(0,I.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[!i.overviewError&&i.onboarding.show?(0,I.jsx)(l,{className:`col-span-1 md:col-span-8 xl:col-span-12`,hasNodes:i.onboarding.hasNodes,hasConfiguredCore:i.onboarding.hasConfiguredCore,hasChains:i.onboarding.hasChains,hasSubscriptions:i.onboarding.hasSubscriptions,firstUnconfiguredNodeId:i.onboarding.firstUnconfiguredNodeId,canMutate:r,onAddNode:a,onDismiss:i.onboarding.dismiss}):null,(0,I.jsx)(N,{aggregates:i.fleetAggregates,traffic:i.trafficSummary,subscriptions:i.subCounts,alerts:i.alertSummary}),(0,I.jsx)(P,{className:`col-span-1 md:col-span-8 xl:col-span-12`,nodes:i.nodes,selectedTarget:i.effectiveTarget,onSelectTarget:i.setSelectedTarget,activeMetric:i.activeMetric,onMetricChange:i.setActiveMetric,range:i.range,onRangeChange:i.setRange,series:i.chartSeries,labels:i.chartLabels,tabs:i.chartTabs,loading:i.timeseriesLoading,error:i.timeseriesError,onRetry:i.refetchTimeseries}),(0,I.jsx)(M,{className:`col-span-1 md:col-span-8 xl:col-span-4`,rows:i.visibleFleetRows,totalNodesCount:i.nodes.length,enabledNodesCount:i.fleetAggregates.enabledCount,scope:i.fleetScope,onScopeChange:i.setFleetScope,washedNodeIds:i.washedNodeIds,reducedMotion:i.reducedMotion,busyActions:i.nodeBusyActions,rowErrors:i.nodeRowErrors,onSyncNode:i.syncNode,onRequestRestart:i.setRestartTarget,canMutate:r,error:i.overviewError,onRetry:i.refetchOverview}),(0,I.jsx)(o,{className:`col-span-1 md:col-span-4 xl:col-span-4`,firingEvents:i.alertSummary.firing,resolvedEvents:i.alertSummary.resolved,activeMutes:i.activeMutes,mutedAlertIds:i.mutedAlertIds,mutingAlertId:i.mutingAlertId,washedAlertIds:i.washedAlertIds,reducedMotion:i.reducedMotion,totalNodesCount:i.nodes.length,needsAttentionCount:i.fleetAggregates.needsAttentionCount,unmutedFiringCount:i.alertSummary.unmutedFiringCount,onMuteAlert1h:i.muteAlert1h,canMutate:r}),(0,I.jsx)(c,{className:`col-span-1 md:col-span-4 xl:col-span-4`,entries:i.recentAudit,loading:i.auditLoading,error:i.auditError,onRetry:i.refetchAudit})]}),(0,I.jsx)(p,{open:i.restartTarget!==null,onOpenChange:e=>!e&&!i.restarting&&i.setRestartTarget(null),variant:`destructive`,title:i.restartTarget?n(`overview.restartTitle`,{name:i.restartTarget.name}):n(`overview.restartTitleFallback`),description:n(`overview.restartDescription`),confirmLabel:n(`overview.restartConfirm`),loading:i.restarting,onConfirm:i.confirmRestartNode})]})}var I;function L(){return(L=e((()=>{x(),d(),g(),y(),C(),u(),I=a()})))()}var R,z,B,V,H,U,W,G,K;function q(){return(q=e((()=>{n(),E(),w(),i(),O(),j(),L(),R=a(),t(),{expect:z,within:B}=__STORYBOOK_MODULE_TEST__,V=r.meta({title:`Pages/OverviewPage`,component:F,parameters:{layout:`padded`,useMsw:!0},decorators:[e=>(0,R.jsx)(A,{enabled:!1,children:(0,R.jsx)(e,{})})],beforeEach({msw:e}){e.use(...k)}}),H=V.story({play:async({canvas:e})=>{await z(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await z(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument(),await z(e.queryByRole(`button`,{name:/Add Node/i})).not.toBeInTheDocument(),await z(e.getByText(`Cluster Throughput`).closest(`a`)).toHaveAttribute(`href`,`/nodes`),await z(e.queryByText(/Quota Pool/i)).not.toBeInTheDocument(),await z(e.queryByText(/Unlimited/i)).not.toBeInTheDocument()}}),U=V.story({beforeEach({msw:e}){e.use(D.get(`/api/v1/metrics/summary`,()=>T.json({active_alerts_count:0,active_subscriptions:0,active_users:0,total_subscriptions:0,total_users:0,nodes:[]})),D.get(`/api/v1/nodes`,()=>T.json({items:[]})),D.get(`/api/v1/gateways`,()=>T.json({items:[]})),D.get(`/api/v1/alerts/events`,()=>T.json({items:[]})),D.get(`/api/v1/alerts/mutes`,()=>T.json({items:[]})),D.get(`/api/v1/subscriptions`,()=>T.json({items:[],total:0})),D.get(`/api/v1/audit`,()=>T.json({items:[]})),D.get(`/api/v1/ip/checks`,()=>T.json({items:[]})))},play:async({canvas:e})=>{let t=await e.findByTestId(`empty-cluster-onboarding`);await z(t).toBeVisible(),await z(B(t).getByRole(`heading`,{name:`Cluster setup checklist`})).toBeVisible(),await z(B(t).getAllByRole(`button`,{name:`Add Node`})).toHaveLength(1),await z(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument()}}),W=V.story({beforeEach({msw:e}){e.use(D.get(`/api/v1/metrics/summary`,()=>T.json({code:`internal_error`,error:`Database read failed`},{status:500})))},play:async({canvas:e})=>{await z(await e.findByText(`OVERVIEW FETCH ERROR`)).toBeVisible()}}),G=V.story({globals:{locale:`ru`},play:async({canvas:e})=>{await z(await e.findByRole(`heading`,{name:`Обзор кластера`})).toBeVisible(),await z(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await z(e.queryByRole(`button`,{name:/Проверить IP/i})).not.toBeInTheDocument(),await z(e.queryByRole(`button`,{name:/Добавить узел/i})).not.toBeInTheDocument()}}),K=[`DefaultCluster`,`EmptyCluster`,`FetchError`,`RussianLocale`],H.input.parameters={...H.input.parameters,docs:{...H.input.parameters?.docs,source:{originalSource:`meta.story({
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
      http.get('/api/v1/subscriptions', () => HttpResponse.json({ items: [], total: 0 })),
      http.get('/api/v1/audit', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/ip/checks', () => HttpResponse.json({ items: [] })),
    );
  },
  play: async ({ canvas }) => {
    const onboarding = await canvas.findByTestId('empty-cluster-onboarding');
    await expect(onboarding).toBeVisible();
    await expect(within(onboarding).getByRole('heading', { name: 'Cluster setup checklist' })).toBeVisible();
    await expect(within(onboarding).getAllByRole('button', { name: 'Add Node' })).toHaveLength(1);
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