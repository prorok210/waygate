import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{Nt as r,Ot as i,Tt as a,a as o,gt as s,ht as c,i as l,kt as u,n as d,t as f}from"./preview-d1mH9DQG.js";import{n as p,t as m}from"./NodeCoreTab-DJpkHOEl.js";var h,g,_,v,y,b,x,S,C,w;function T(){return(T=e((()=>{n(),f(),r(),i(),s(),o(),p(),t(),{fn:h}=__STORYBOOK_MODULE_TEST__,g=c(1),_=c(2),v=d.meta({title:`Nodes/NodeCoreTab`,component:m,beforeEach({msw:e}){e.use(...l)},args:{detail:{...g,node:{...g.node,core_type:`xray`,core_configured:!0,core_running:!0,last_core_version:`25.5.1`,installed_cores:[{type:`xray`,available:!0,version:`25.5.1`,service_active:!0,managed:!0},{type:`haproxy`,available:!1,service_active:!1,managed:!1}]}},chains:u,nodes:a,activatingCore:null,coreSwitchPending:!1,syncPending:!1,restartPending:!1,coreInstallStatus:null,coreInstallActive:!1,onActivateCore:h(),onDeactivateCore:h(),onSync:h(),onRestart:h(),onOpenXrayInstall:h(),onDismissCoreInstall:h(),onDirtyChange:h()}}),y=v.story({}),b=v.story({args:{coreInstallActive:!0,coreInstallStatus:{job_id:`inst-core-tab-1`,core_type:`xray`,state:`testing`,version:`v25.6.0`,previous_version:`v25.5.1`,progress_pct:72}}}),x=v.story({args:{detail:{..._,node:{..._.node,core_type:`haproxy`,core_configured:!0,core_running:!0,last_core_version:`2.8.5`,installed_cores:[{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!0,managed:!1},{type:`xray`,available:!1,service_active:!1,managed:!1}]}}}}),S=v.story({args:{detail:{...g,node:{...g.node,core_type:`none`,core_configured:!1,core_running:!1,installed_cores:[{type:`xray`,available:!1,service_active:!1,managed:!1},{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!1,managed:!1}]}}}}),C=v.story({globals:{locale:`ru`}}),w=[`ActiveXray`,`ActiveXrayWithInstallProgress`,`ActiveHAProxy`,`UnconfiguredCoreSetup`,`RussianLocale`],y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    coreInstallActive: true,
    coreInstallStatus: {
      job_id: 'inst-core-tab-1',
      core_type: 'xray',
      state: 'testing',
      version: 'v25.6.0',
      previous_version: 'v25.5.1',
      progress_pct: 72,
    },
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...haproxyDetail,
      node: {
        ...haproxyDetail.node,
        core_type: 'haproxy',
        core_configured: true,
        core_running: true,
        last_core_version: '2.8.5',
        installed_cores: [
          { type: 'haproxy', available: true, version: '2.8.5', service_active: true, managed: false },
          { type: 'xray', available: false, service_active: false, managed: false },
        ],
      },
    },
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'none',
        core_configured: false,
        core_running: false,
        installed_cores: [
          { type: 'xray', available: false, service_active: false, managed: false },
          { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
        ],
      },
    },
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...C.input.parameters?.docs?.source}}}})))()}T();export{x as ActiveHAProxy,y as ActiveXray,b as ActiveXrayWithInstallProgress,C as RussianLocale,S as UnconfiguredCoreSetup,w as __namedExportsOrder};