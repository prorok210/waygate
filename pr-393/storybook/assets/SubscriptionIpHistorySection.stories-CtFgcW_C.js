import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./http-response-BkOidJ8Q.js";import{n as r,t as i}from"./http-T9733LiY.js";import{r as a,t as o}from"./handlers-DNTBWHlX.js";import{n as s,t as c}from"./SubscriptionIpHistorySection-8Jxa6y7e.js";var l,u,d,f,p;function m(){return(m=e((()=>{r(),t(),a(),s(),l={title:`Modules/Subscriptions/SubscriptionIpHistorySection`,component:c,args:{subscriptionId:1,open:!0},parameters:{msw:{handlers:[...o]}}},u={},d={args:{subscriptionId:3}},f={parameters:{msw:{handlers:[i.get(`/api/v1/subscriptions/:id/ip-history`,()=>n.json({code:`internal_error`,error:`Database unavailable`},{status:500})),...o]}}},p=[`Default`,`Empty`,`LoadError`],u.parameters={...u.parameters,docs:{...u.parameters?.docs,source:{originalSource:`{}`,...u.parameters?.docs?.source}}},d.parameters={...d.parameters,docs:{...d.parameters?.docs,source:{originalSource:`{ args: { subscriptionId: 3 } }`,...d.parameters?.docs?.source}}},f.parameters={...f.parameters,docs:{...f.parameters?.docs,source:{originalSource:`{
  parameters: {
    msw: {
      handlers: [
        http.get('/api/v1/subscriptions/:id/ip-history', () =>
          HttpResponse.json({ code: 'internal_error', error: 'Database unavailable' }, { status: 500 }),
        ),
        ...handlers,
      ],
    },
  },
}`,...f.parameters?.docs?.source}}}})))()}m();export{u as Default,d as Empty,f as LoadError,p as __namedExportsOrder,l as default};