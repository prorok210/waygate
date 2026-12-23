import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DFvVe1Lq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{c as o}from"./fixtures-BzAWiTYN.js";import{a as s,i as c,r as l}from"./fixturesEntities-BWABlNUK.js";import{n as u,t as d}from"./UserExpandedSubscriptions-tWibtlT-.js";var f,p,m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A;function j(){return(j=e((()=>{n(),i(),s(),o(),u(),f=a(),t(),{expect:p,fn:m,within:h}=__STORYBOOK_MODULE_TEST__,g=c[0],_=[l[0],{...l[2],id:102,user_id:g.id,username:g.username,name:`iphone-travel`,xray_email:`alice/iphone-travel`,status:`limited`,traffic_limit_bytes:50*1024**3,traffic_used_bytes:50*1024**3}],v=r.meta({title:`Users/UserExpandedSubscriptions`,component:d,args:{user:g,subscriptions:_,loading:!1,error:null,onRetry:m(),onAddSubscription:m(),onOpenDelivery:m(),onEditSubscription:m()}}),y=v.story({play:async({canvas:e,userEvent:t,args:n})=>{let r=e.getByTestId(`user-expanded-sub-1`);await p(r).toBeVisible(),await t.click(h(r).getByRole(`button`,{name:`Delivery & QR`})),await p(n.onOpenDelivery).toHaveBeenCalledWith(_[0])}}),b=l[0].chains,x=[{...l[0],id:301,name:`mac`,xray_email:`alice/mac`,status:`active`,traffic_limit_bytes:0,traffic_used_bytes:64.9*1024**3,traffic_reset_strategy:`none`,expire_at:null,chains:b,chain_ids:b.map(e=>e.chain_id)},{...l[0],id:302,name:`phone`,xray_email:`alice/phone`,status:`active`,traffic_limit_bytes:0,traffic_used_bytes:12.9*1024**3,traffic_reset_strategy:`none`,expire_at:null,chains:b,chain_ids:b.map(e=>e.chain_id)},{...l[0],id:303,name:`win`,xray_email:`alice/win`,status:`active`,traffic_limit_bytes:0,traffic_used_bytes:2.27*1024**3,traffic_reset_strategy:`none`,expire_at:null,chains:b.slice(0,2),chain_ids:b.slice(0,2).map(e=>e.chain_id)},{...l[0],id:304,name:`tablet-long-profile-name`,xray_email:`alice/tablet-long-profile-name`,status:`disabled`,traffic_limit_bytes:100*1024**3,traffic_used_bytes:25*1024**3,traffic_reset_strategy:`month`,expire_at:null,chains:[],chain_ids:[]}],S=v.story({args:{subscriptions:x},play:async({canvas:e})=>{let t=x.map(t=>e.getByTestId(`user-expanded-sub-${t.id}`)),n=[`user-expanded-sub-identity`,`user-expanded-sub-status`,`user-expanded-sub-quota`,`user-expanded-sub-chains`,`user-expanded-sub-actions`];if(window.innerWidth>=1024)for(let e of n){let n=t.map(t=>Math.round(h(t).getByTestId(e).getBoundingClientRect().left));for(let e of n.slice(1))await p(Math.abs(e-n[0])).toBeLessThanOrEqual(1)}}}),C={...g,subscriptions_count:0,active_subscriptions_count:0},w=v.story({args:{user:C,subscriptions:[]},play:async({canvas:e,userEvent:t,args:n})=>{await t.click(e.getByRole(`button`,{name:`Add Subscription`})),await p(n.onAddSubscription).toHaveBeenCalledWith(C)}}),T=v.story({args:{loading:!0,subscriptions:[]}}),E=v.story({args:{error:`Unable to load subscriptions.`,subscriptions:[]},play:async({canvas:e,userEvent:t,args:n})=>{await t.click(e.getByRole(`button`,{name:`Retry`})),await p(n.onRetry).toHaveBeenCalled()}}),D=v.story({args:{user:{...g,username:`alexandra.bartholomew-kowalski-eu-ops`},subscriptions:[{...l[0],id:201,name:`engineering-corporate-workstation-eu-central-primary-node`,traffic_limit_bytes:0,traffic_used_bytes:42.5*1024**3,chains:[{chain_id:1,chain_name:`eu-central-multi-hop-prod`,chain_label:`EU Central Production Multi-Hop Relay`,client_uuid:`550e8400-e29b-41d4-a716-446655440001`},{chain_id:2,chain_name:`de-frankfurt-failover`,chain_label:`Frankfurt Secondary Gateway`,client_uuid:`550e8400-e29b-41d4-a716-446655440002`}],chain_ids:[1,2]}]}}),O=v.story({render:e=>(0,f.jsx)(`div`,{className:`max-w-[340px]`,children:(0,f.jsx)(d,{...e})})}),k=v.story({globals:{locale:`ru`}}),A=[`MultipleSubscriptions`,`MixedChainCountsAlignment`,`Empty`,`Loading`,`LoadError`,`LongStringsAndManyChains`,`NarrowMobileContainer`,`RussianLocale`],y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas, userEvent, args }) => {
    const firstRow = canvas.getByTestId('user-expanded-sub-1');
    await expect(firstRow).toBeVisible();
    await userEvent.click(within(firstRow).getByRole('button', { name: 'Delivery & QR' }));
    await expect(args.onOpenDelivery).toHaveBeenCalledWith(MULTI_SUBS[0]);
  },
})`,...y.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    subscriptions: MIXED_ALIGNMENT_SUBS,
  },
  play: async ({ canvas }) => {
    const rows = MIXED_ALIGNMENT_SUBS.map((sub) => canvas.getByTestId(\`user-expanded-sub-\${sub.id}\`));
    const columnTestIds = [
      'user-expanded-sub-identity',
      'user-expanded-sub-status',
      'user-expanded-sub-quota',
      'user-expanded-sub-chains',
      'user-expanded-sub-actions',
    ] as const;

    if (window.innerWidth >= 1024) {
      for (const colTestId of columnTestIds) {
        const lefts = rows.map((row) =>
          Math.round(within(row).getByTestId(colTestId).getBoundingClientRect().left),
        );
        for (const left of lefts.slice(1)) {
          await expect(Math.abs(left - lefts[0]!)).toBeLessThanOrEqual(1);
        }
      }
    }
  },
})`,...S.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    user: EMPTY_USER,
    subscriptions: [],
  },
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Add Subscription' }));
    await expect(args.onAddSubscription).toHaveBeenCalledWith(EMPTY_USER);
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    loading: true,
    subscriptions: [],
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    error: 'Unable to load subscriptions.',
    subscriptions: [],
  },
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Retry' }));
    await expect(args.onRetry).toHaveBeenCalled();
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[340px]">
      <UserExpandedSubscriptions {...args} />
    </div>
  ),
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...k.input.parameters?.docs?.source}}}})))()}j();export{w as Empty,E as LoadError,T as Loading,D as LongStringsAndManyChains,S as MixedChainCountsAlignment,y as MultipleSubscriptions,O as NarrowMobileContainer,k as RussianLocale,A as __namedExportsOrder};