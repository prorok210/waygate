import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{at as r,n as i,nt as a,ot as o,st as s,t as c}from"./preview-C0fXNQKK.js";import{t as l}from"./jsx-runtime-DclU3Yl9.js";import{n as u,t as d}from"./UserExpandedSubscriptions-BT77dVBw.js";var f,p,m,h,g,_,v,y,b,x,S,C,w,T,E,D;function O(){return(O=e((()=>{n(),c(),s(),a(),u(),f=l(),t(),{expect:p,fn:m,within:h}=__STORYBOOK_MODULE_TEST__,g=o[0],_=[r[0],{...r[2],id:102,user_id:g.id,username:g.username,name:`iphone-travel`,xray_email:`alice/iphone-travel`,status:`limited`,traffic_limit_bytes:50*1024**3,traffic_used_bytes:50*1024**3}],v=i.meta({title:`Users/UserExpandedSubscriptions`,component:d,args:{user:g,subscriptions:_,loading:!1,error:null,onRetry:m(),onAddSubscription:m(),onOpenDelivery:m(),onEditSubscription:m()}}),y=v.story({play:async({canvas:e,userEvent:t,args:n})=>{let r=e.getByTestId(`user-expanded-sub-1`);await p(r).toBeVisible(),await t.click(h(r).getByRole(`button`,{name:`Delivery & QR`})),await p(n.onOpenDelivery).toHaveBeenCalledWith(_[0])}}),b={...g,subscriptions_count:0,active_subscriptions_count:0},x=v.story({args:{user:b,subscriptions:[]},play:async({canvas:e,userEvent:t,args:n})=>{await t.click(e.getByRole(`button`,{name:`Add Subscription`})),await p(n.onAddSubscription).toHaveBeenCalledWith(b)}}),S=v.story({args:{loading:!0,subscriptions:[]}}),C=v.story({args:{error:`Unable to load subscriptions.`,subscriptions:[]},play:async({canvas:e,userEvent:t,args:n})=>{await t.click(e.getByRole(`button`,{name:`Retry`})),await p(n.onRetry).toHaveBeenCalled()}}),w=v.story({args:{user:{...g,username:`alexandra.bartholomew-kowalski-eu-ops`},subscriptions:[{...r[0],id:201,name:`engineering-corporate-workstation-eu-central-primary-node`,traffic_limit_bytes:0,traffic_used_bytes:42.5*1024**3,chains:[{chain_id:1,chain_name:`eu-central-multi-hop-prod`,chain_label:`EU Central Production Multi-Hop Relay`,client_uuid:`550e8400-e29b-41d4-a716-446655440001`},{chain_id:2,chain_name:`de-frankfurt-failover`,chain_label:`Frankfurt Secondary Gateway`,client_uuid:`550e8400-e29b-41d4-a716-446655440002`}],chain_ids:[1,2]}]}}),T=v.story({render:e=>(0,f.jsx)(`div`,{className:`max-w-[340px]`,children:(0,f.jsx)(d,{...e})})}),E=v.story({globals:{locale:`ru`}}),D=[`MultipleSubscriptions`,`Empty`,`Loading`,`LoadError`,`LongStringsAndManyChains`,`NarrowMobileContainer`,`RussianLocale`],y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas, userEvent, args }) => {
    const firstRow = canvas.getByTestId('user-expanded-sub-1');
    await expect(firstRow).toBeVisible();
    await userEvent.click(within(firstRow).getByRole('button', { name: 'Delivery & QR' }));
    await expect(args.onOpenDelivery).toHaveBeenCalledWith(MULTI_SUBS[0]);
  },
})`,...y.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    user: EMPTY_USER,
    subscriptions: [],
  },
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Add Subscription' }));
    await expect(args.onAddSubscription).toHaveBeenCalledWith(EMPTY_USER);
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    loading: true,
    subscriptions: [],
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    error: 'Unable to load subscriptions.',
    subscriptions: [],
  },
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Retry' }));
    await expect(args.onRetry).toHaveBeenCalled();
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    user: {
      ...ALICE,
      username: 'alexandra.bartholomew-kowalski-eu-ops',
    },
    subscriptions: [
      {
        ...MOCK_SUBSCRIPTIONS[0]!,
        id: 201,
        name: 'engineering-corporate-workstation-eu-central-primary-node',
        traffic_limit_bytes: 0,
        traffic_used_bytes: 42.5 * 1024 ** 3,
        chains: [
          {
            chain_id: 1,
            chain_name: 'eu-central-multi-hop-prod',
            chain_label: 'EU Central Production Multi-Hop Relay',
            client_uuid: '550e8400-e29b-41d4-a716-446655440001',
          },
          {
            chain_id: 2,
            chain_name: 'de-frankfurt-failover',
            chain_label: 'Frankfurt Secondary Gateway',
            client_uuid: '550e8400-e29b-41d4-a716-446655440002',
          },
        ],
        chain_ids: [1, 2],
      },
    ],
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[340px]">
      <UserExpandedSubscriptions {...args} />
    </div>
  ),
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...E.input.parameters?.docs?.source}}}})))()}O();export{x as Empty,C as LoadError,S as Loading,w as LongStringsAndManyChains,y as MultipleSubscriptions,T as NarrowMobileContainer,E as RussianLocale,D as __namedExportsOrder};