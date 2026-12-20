import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BccOa6-W.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{n as s,o as c}from"./fixturesProviders-DLOmFyik.js";import{n as l,t as u}from"./ProviderServerPicker-ZufwR2bs.js";function d(e){let[t,n]=(0,f.useState)(e.selectedServerId);return(0,p.jsx)(u,{...e,selectedServerId:t,onSelectServer:t=>{n(t.id),e.onSelectServer(t)},onClearServer:()=>{n(``),e.onClearServer?.()}})}var f,p,m,h,g,_,v,y,b,x,S,C,w,T,E,D;function O(){return(O=e((()=>{n(),f=a(),i(),c(),l(),p=o(),t(),{fn:m}=__STORYBOOK_MODULE_TEST__,h=s[1]??[],g=new Map([[`100201`,{nodeId:1,nodeName:`core-de-02`}],[`100101`,{nodeId:2,nodeName:`edge-eu-01`}]]),_=new Map(h.map((e,t)=>[e.id,{nodeId:t+1,nodeName:`node-0${t+1}`}])),v=r.meta({title:`Nodes/ProviderServerPicker`,component:u,args:{idPrefix:`story-picker`,servers:h,boundServers:g,selectedServerId:`100401`,nodePublicIpv4:`198.51.100.105`,nodePublicIpv6:`2001:db8::105`,loading:!1,refreshing:!1,error:null,fillingIps:!1,onRefresh:m(),onSelectServer:m(),onClearServer:m(),onFillNodeIps:m()}}),y=v.story({render:e=>(0,p.jsx)(d,{...e})}),b=v.story({render:e=>(0,p.jsx)(d,{...e}),args:{boundServers:_,selectedServerId:``,nodePublicIpv4:``,nodePublicIpv6:``}}),x=v.story({render:e=>(0,p.jsx)(d,{...e}),args:{selectedServerId:`100401`,nodePublicIpv4:``,nodePublicIpv6:``}}),S=v.story({args:{servers:[],selectedServerId:``,loading:!0}}),C=v.story({args:{servers:[],selectedServerId:``,error:`bad_gateway: failed to list servers from provider`}}),w=v.story({args:{servers:[],selectedServerId:``}}),T=v.story({render:e=>(0,p.jsx)(`div`,{className:`max-w-[345px]`,children:(0,p.jsx)(d,{...e})}),args:{nodePublicIpv4:``,nodePublicIpv6:``,selectedServerId:`100401`}}),E=v.story({globals:{locale:`ru`},render:e=>(0,p.jsx)(d,{...e}),args:{selectedServerId:`100401`,nodePublicIpv4:``,nodePublicIpv6:``}}),D=[`WithBoundAndFreeServers`,`AllServersBound`,`EmptyNodeIPsBehindNAT`,`Loading`,`ProviderError`,`EmptyServers`,`MobileNarrow`,`RussianLocale`],y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractivePicker {...args} />,
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractivePicker {...args} />,
  args: {
    boundServers: ALL_BOUND_SERVERS,
    selectedServerId: '',
    nodePublicIpv4: '',
    nodePublicIpv6: '',
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractivePicker {...args} />,
  args: {
    selectedServerId: '100401',
    nodePublicIpv4: '',
    nodePublicIpv6: '',
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    servers: [],
    selectedServerId: '',
    loading: true,
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    servers: [],
    selectedServerId: '',
    error: 'bad_gateway: failed to list servers from provider',
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    servers: [],
    selectedServerId: '',
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[345px]">
      <InteractivePicker {...args} />
    </div>
  ),
  args: {
    nodePublicIpv4: '',
    nodePublicIpv6: '',
    selectedServerId: '100401',
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <InteractivePicker {...args} />,
  args: {
    selectedServerId: '100401',
    nodePublicIpv4: '',
    nodePublicIpv6: '',
  },
})`,...E.input.parameters?.docs?.source}}}})))()}O();export{b as AllServersBound,x as EmptyNodeIPsBehindNAT,w as EmptyServers,S as Loading,T as MobileNarrow,C as ProviderError,E as RussianLocale,y as WithBoundAndFreeServers,D as __namedExportsOrder};