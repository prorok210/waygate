import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./SubscriptionIpHistorySection-BZUwIu3p.js";import{n as r,t as i}from"./http-response-BkOidJ8Q.js";import{n as a,t as o}from"./http-T9733LiY.js";import{n as s,t as c}from"./delay-By76GLbV.js";import{r as l,t as u}from"./handlers-BTQMZ23T.js";var d,f,p,m,h,g,_,v,y;function b(){return(b=e((()=>{s(),a(),r(),l(),t(),d={title:`Modules/Subscriptions/SubscriptionIpHistorySection`,component:n,args:{subscriptionId:1,open:!0},parameters:{msw:{handlers:[...u]}}},f={},p={args:{subscriptionId:3}},m={parameters:{msw:{handlers:[o.get(`/api/v1/subscriptions/:id/ip-history`,async()=>(await c(`infinite`),i.json({items:[],total:0}))),...u]}}},h={parameters:{msw:{handlers:[o.get(`/api/v1/subscriptions/:id/ip-history`,()=>i.json({code:`internal_error`,error:`Database unavailable`},{status:500})),...u]}}},g={parameters:{msw:{handlers:[o.get(`/api/v1/subscriptions/:id/ip-history`,()=>i.json({total:52,items:[{id:901,subscription_id:1,subscription_name:`ultra-long-workstation-subscription-profile-name-2026`,ip:`2001:0db8:85a3:0000:0000:8a2e:0370:7334`,last_node_id:1,last_node_name:`eu-central-frankfurt-primary-relay-node-production-01`,first_seen_at:`2026-11-01T00:00:00Z`,last_seen_at:`2026-12-02T15:00:00Z`,seen_count:1420,online:!0}]})),...u]}}},_={globals:{viewport:{value:`mobile1`,isRotated:!1}}},v={globals:{locale:`ru`}},y=[`Default`,`Empty`,`Loading`,`LoadError`,`LongStringsAndPagination`,`MobileViewport`,`RussianLocale`],f.parameters={...f.parameters,docs:{...f.parameters?.docs,source:{originalSource:`{}`,...f.parameters?.docs?.source}}},p.parameters={...p.parameters,docs:{...p.parameters?.docs,source:{originalSource:`{ args: { subscriptionId: 3 } }`,...p.parameters?.docs?.source}}},m.parameters={...m.parameters,docs:{...m.parameters?.docs,source:{originalSource:`{
  parameters: {
    msw: {
      handlers: [
        http.get('/api/v1/subscriptions/:id/ip-history', async () => {
          await delay('infinite');
          return HttpResponse.json({ items: [], total: 0 });
        }),
        ...handlers,
      ],
    },
  },
}`,...m.parameters?.docs?.source}}},h.parameters={...h.parameters,docs:{...h.parameters?.docs,source:{originalSource:`{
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
}`,...h.parameters?.docs?.source}}},g.parameters={...g.parameters,docs:{...g.parameters?.docs,source:{originalSource:`{
  parameters: {
    msw: {
      handlers: [
        http.get('/api/v1/subscriptions/:id/ip-history', () =>
          HttpResponse.json({
            total: 52,
            items: [
              {
                id: 901,
                subscription_id: 1,
                subscription_name: 'ultra-long-workstation-subscription-profile-name-2026',
                ip: '2001:0db8:85a3:0000:0000:8a2e:0370:7334',
                last_node_id: 1,
                last_node_name: 'eu-central-frankfurt-primary-relay-node-production-01',
                first_seen_at: '2026-11-01T00:00:00Z',
                last_seen_at: '2026-12-02T15:00:00Z',
                seen_count: 1420,
                online: true,
              },
            ],
          }),
        ),
        ...handlers,
      ],
    },
  },
}`,...g.parameters?.docs?.source}}},_.parameters={..._.parameters,docs:{..._.parameters?.docs,source:{originalSource:`{
  globals: { viewport: { value: 'mobile1', isRotated: false } },
}`,..._.parameters?.docs?.source}}},v.parameters={...v.parameters,docs:{...v.parameters?.docs,source:{originalSource:`{
  globals: { locale: 'ru' },
}`,...v.parameters?.docs?.source}}}})))()}b();export{f as Default,p as Empty,h as LoadError,m as Loading,g as LongStringsAndPagination,_ as MobileViewport,v as RussianLocale,y as __namedExportsOrder,d as default};