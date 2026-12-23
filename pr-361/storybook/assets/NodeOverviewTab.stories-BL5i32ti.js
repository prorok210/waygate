import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CZFxdoDw.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{a as o,i as s,r as c}from"./fixturesNodeDetail-Da5MnCda.js";import{n as l,t as u}from"./NodeOverviewTab-CSeSoWjF.js";var d,f,p,m,h,g,_,v,y,b,x,S,C,w,T,E,D;function O(){return(O=e((()=>{n(),i(),o(),l(),d=a(),t(),{fn:f}=__STORYBOOK_MODULE_TEST__,p=c(1),m=c(2),h=c(4),g=s(1),_=r.meta({title:`Nodes/NodeOverviewTab`,component:u,args:{detail:p,hostInfo:g,hostInfoLoading:!1,hostInfoFetching:!1,hostInfoError:null,onRefreshHostInfo:f(),onOpenCoreTab:f(),onOpenProvidersTab:f()}}),v=_.story(),y=_.story({args:{detail:m,hostInfo:s(2)}}),b=_.story({args:{detail:h,hostInfo:s(4)}}),x=_.story({args:{hostInfo:void 0,hostInfoLoading:!0}}),S=_.story({args:{hostInfo:void 0,hostInfoError:{code:`agent_unreachable`,message:`Failed to reach node agent hostinfo endpoint (502 bad_gateway).`}}}),C=_.story({args:{detail:{...p,latest_metrics:null}}}),w=_.story({render:e=>(0,d.jsx)(`div`,{className:`max-w-[358px]`,children:(0,d.jsx)(u,{...e})})}),T=_.story({globals:{locale:`ru`}}),E=_.story({args:{canRevokeCert:!0,onRevokeCert:f()}}),D=[`XrayFullOverview`,`HAProxyNoActiveUsers`,`AgentOnlyNode`,`HostInfoLoading`,`HostInfoError`,`EmptyMetrics`,`MobileViewport`,`RussianLocale`,`OwnerCanRevokeCertificate`],v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story()`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: haproxyDetail,
    hostInfo: buildMockNodeHostInfo(2)!,
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: agentOnlyDetail,
    hostInfo: buildMockNodeHostInfo(4)!,
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    hostInfo: undefined,
    hostInfoLoading: true,
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    hostInfo: undefined,
    hostInfoError: {
      code: 'agent_unreachable',
      message: 'Failed to reach node agent hostinfo endpoint (502 bad_gateway).',
    },
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...xrayDetail,
      latest_metrics: null,
    },
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <NodeOverviewTab {...args} />
    </div>
  ),
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    canRevokeCert: true,
    onRevokeCert: fn(),
  },
})`,...E.input.parameters?.docs?.source}}}})))()}O();export{b as AgentOnlyNode,C as EmptyMetrics,y as HAProxyNoActiveUsers,S as HostInfoError,x as HostInfoLoading,w as MobileViewport,E as OwnerCanRevokeCertificate,T as RussianLocale,v as XrayFullOverview,D as __namedExportsOrder};