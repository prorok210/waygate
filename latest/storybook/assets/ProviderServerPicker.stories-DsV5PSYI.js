import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,pt as i,t as a,ut as o}from"./preview-FX-8PjqN.js";import{t as s}from"./react-Dl6wxFMh.js";import{t as c}from"./jsx-runtime-DclU3Yl9.js";import{n as l,t as u}from"./ProviderServerPicker-C9lCMiMh.js";function d(e){let[t,n]=(0,f.useState)(e.selectedServerId),[r,i]=(0,f.useState)(e.expanded);return(0,p.jsx)(u,{...e,expanded:r,selectedServerId:t,onExpand:()=>{i(!0),e.onExpand()},onSelectServer:t=>{n(t.id),e.onSelectServer(t)}})}var f,p,m,h,g,_,v,y,b,x,S,C,w,T;function E(){return(E=e((()=>{n(),f=s(),a(),i(),l(),p=c(),t(),{fn:m}=__STORYBOOK_MODULE_TEST__,h=o[1]??[],g=r.meta({title:`Nodes/ProviderServerPicker`,component:u,args:{idPrefix:`story-picker`,expanded:!0,servers:h,selectedServerId:`100201`,nodePublicIpv4:`192.0.2.10`,nodePublicIpv6:`2001:db8::10`,loading:!1,refreshing:!1,error:null,fillingIps:!1,onExpand:m(),onRefresh:m(),onSelectServer:m(),onFillNodeIps:m()}}),_=g.story({render:e=>(0,p.jsx)(d,{...e}),args:{expanded:!1}}),v=g.story({render:e=>(0,p.jsx)(d,{...e})}),y=g.story({render:e=>(0,p.jsx)(d,{...e}),args:{selectedServerId:`100101`,nodePublicIpv4:``,nodePublicIpv6:``}}),b=g.story({args:{servers:[],selectedServerId:``,loading:!0}}),x=g.story({args:{servers:[],selectedServerId:``,error:`bad_gateway: failed to list servers from provider`}}),S=g.story({args:{servers:[],selectedServerId:``}}),C=g.story({render:e=>(0,p.jsx)(`div`,{className:`max-w-[345px]`,children:(0,p.jsx)(d,{...e})}),args:{nodePublicIpv4:``,nodePublicIpv6:``,selectedServerId:`100301`}}),w=g.story({globals:{locale:`ru`},render:e=>(0,p.jsx)(d,{...e}),args:{selectedServerId:`100201`,nodePublicIpv4:``,nodePublicIpv6:``}}),T=[`CollapsedTrigger`,`MatchedByNodeIP`,`EmptyNodeIPsBehindNAT`,`Loading`,`ProviderError`,`EmptyServers`,`MobileNarrow`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractivePicker {...args} />,
  args: {
    expanded: false,
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractivePicker {...args} />,
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractivePicker {...args} />,
  args: {
    selectedServerId: '100101',
    nodePublicIpv4: '',
    nodePublicIpv6: '',
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    servers: [],
    selectedServerId: '',
    loading: true,
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    servers: [],
    selectedServerId: '',
    error: 'bad_gateway: failed to list servers from provider',
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    servers: [],
    selectedServerId: '',
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[345px]">
      <InteractivePicker {...args} />
    </div>
  ),
  args: {
    nodePublicIpv4: '',
    nodePublicIpv6: '',
    selectedServerId: '100301',
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <InteractivePicker {...args} />,
  args: {
    selectedServerId: '100201',
    nodePublicIpv4: '',
    nodePublicIpv6: '',
  },
})`,...w.input.parameters?.docs?.source}}}})))()}E();export{_ as CollapsedTrigger,y as EmptyNodeIPsBehindNAT,S as EmptyServers,b as Loading,v as MatchedByNodeIP,C as MobileNarrow,x as ProviderError,w as RussianLocale,T as __namedExportsOrder};