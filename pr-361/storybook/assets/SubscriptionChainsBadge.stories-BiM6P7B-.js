import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CskstIP5.js";import{c as a}from"./fixtures-BzAWiTYN.js";import{a as o,r as s}from"./fixturesEntities-BWABlNUK.js";import{n as c,t as l}from"./SubscriptionChainsBadge-rciRUWtQ.js";var u,d,f,p,m,h,g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),i(),o(),a(),c(),t(),{expect:u,screen:d,within:f}=__STORYBOOK_MODULE_TEST__,p=[...s[0].chains,{chain_id:4,chain_name:`sg-low-latency`,chain_label:`SG Low Latency`,client_uuid:`11111111-2222-4333-8444-555555555510`},{chain_id:5,chain_name:`jp-edge-xhttp`,chain_label:`JP Edge XHTTP`,client_uuid:`11111111-2222-4333-8444-555555555511`},{chain_id:6,chain_name:`nl-mesh-primary`,chain_label:`NL Mesh Primary`,client_uuid:`11111111-2222-4333-8444-555555555512`},{chain_id:7,chain_name:`fi-direct-exit`,chain_label:`FI Direct Exit`,client_uuid:`11111111-2222-4333-8444-555555555513`},{chain_id:8,chain_name:`uk-vision-edge`,chain_label:`UK Vision Edge`,client_uuid:`11111111-2222-4333-8444-555555555514`},{chain_id:9,chain_name:`ch-privacy-relay`,chain_label:`CH Privacy Relay`,client_uuid:`11111111-2222-4333-8444-555555555515`},{chain_id:10,chain_name:`ca-fallback-exit`,chain_label:`CA Fallback Exit`,client_uuid:`11111111-2222-4333-8444-555555555516`}],m=r.meta({title:`Subscriptions/SubscriptionChainsBadge`,component:l,args:{chains:s[0].chains}}),h=m.story({args:{chains:p.slice(0,4)},play:async({canvas:e,userEvent:t})=>{await u(e.getByRole(`link`,{name:`eu-xhttp-relay`})).toBeVisible(),await u(e.getByRole(`link`,{name:`de-direct-vision`})).toBeVisible(),await u(e.queryByText(/11111111/)).toBeNull();let n=e.getByTestId(`subscription-chains-trigger`);await u(n).toHaveTextContent(`+2 more`),await t.click(n);let r=await d.findByTestId(`subscription-chains-popover`);await u(r).toBeVisible(),await u(f(r).getByRole(`link`,{name:`us-backup-vision`})).toBeVisible(),await u(f(r).getByRole(`link`,{name:`sg-low-latency`})).toBeVisible(),await u(f(r).queryByText(/11111111/)).toBeNull()}}),g=m.story({args:{chains:s[0].chains.slice(0,2)}}),_=m.story({args:{chains:s[1].chains}}),v=m.story({args:{chains:[]}}),y=m.story({args:{chains:[{chain_id:21,chain_name:`eu-frankfurt-primary-multihop-xhttp-relay-01`,chain_label:`Long EU Relay`,client_uuid:`11111111-2222-4333-8444-555555555521`},{chain_id:22,chain_name:`us-virginia-secondary-vision-egress-02`,chain_label:`Long US Exit`,client_uuid:`11111111-2222-4333-8444-555555555522`},{chain_id:23,chain_name:`ap-singapore-failover-multihop-exit-03`,chain_label:`Long SG Exit`,client_uuid:`11111111-2222-4333-8444-555555555523`}]}}),b=m.story({args:{chains:p},play:async({canvas:e,userEvent:t})=>{let n=e.getByTestId(`subscription-chains-trigger`);await u(n).toHaveTextContent(`+8 more`),await t.click(n);let r=await d.findByTestId(`subscription-chains-popover`);await u(r).toBeVisible(),await u(f(r).getAllByRole(`link`)).toHaveLength(8)}}),x=m.story({args:{chains:p.slice(0,4)},globals:{locale:`ru`},play:async({canvas:e,userEvent:t})=>{let n=e.getByTestId(`subscription-chains-trigger`);await u(n).toHaveTextContent(`+ещё 2`),await t.click(n);let r=await d.findByTestId(`subscription-chains-popover`);await u(f(r).getByText(`Ещё цепочки`)).toBeVisible()}}),S=m.story({args:{chains:p.slice(0,4)},globals:{viewport:{value:`mobile2`,isRotated:!1}}}),C=[`OverflowMorePopover`,`TwoChains`,`SingleChain`,`Unbound`,`LongChainNames`,`ManyChainsScrollable`,`RussianLocale`,`MobileViewport`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chains: MANY_CHAINS.slice(0, 4),
  },
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByRole('link', { name: 'eu-xhttp-relay' })).toBeVisible();
    await expect(canvas.getByRole('link', { name: 'de-direct-vision' })).toBeVisible();
    await expect(canvas.queryByText(/11111111/)).toBeNull();

    const trigger = canvas.getByTestId('subscription-chains-trigger');
    await expect(trigger).toHaveTextContent('+2 more');
    await userEvent.click(trigger);

    const popover = await screen.findByTestId('subscription-chains-popover');
    await expect(popover).toBeVisible();
    await expect(within(popover).getByRole('link', { name: 'us-backup-vision' })).toBeVisible();
    await expect(within(popover).getByRole('link', { name: 'sg-low-latency' })).toBeVisible();
    await expect(within(popover).queryByText(/11111111/)).toBeNull();
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chains: MOCK_SUBSCRIPTIONS[0]!.chains.slice(0, 2),
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chains: MOCK_SUBSCRIPTIONS[1]!.chains,
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chains: [],
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chains: [
      {
        chain_id: 21,
        chain_name: 'eu-frankfurt-primary-multihop-xhttp-relay-01',
        chain_label: 'Long EU Relay',
        client_uuid: '11111111-2222-4333-8444-555555555521',
      },
      {
        chain_id: 22,
        chain_name: 'us-virginia-secondary-vision-egress-02',
        chain_label: 'Long US Exit',
        client_uuid: '11111111-2222-4333-8444-555555555522',
      },
      {
        chain_id: 23,
        chain_name: 'ap-singapore-failover-multihop-exit-03',
        chain_label: 'Long SG Exit',
        client_uuid: '11111111-2222-4333-8444-555555555523',
      },
    ],
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chains: MANY_CHAINS,
  },
  play: async ({ canvas, userEvent }) => {
    const trigger = canvas.getByTestId('subscription-chains-trigger');
    await expect(trigger).toHaveTextContent('+8 more');
    await userEvent.click(trigger);

    const popover = await screen.findByTestId('subscription-chains-popover');
    await expect(popover).toBeVisible();
    await expect(within(popover).getAllByRole('link')).toHaveLength(8);
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chains: MANY_CHAINS.slice(0, 4),
  },
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas, userEvent }) => {
    const trigger = canvas.getByTestId('subscription-chains-trigger');
    await expect(trigger).toHaveTextContent('+ещё 2');
    await userEvent.click(trigger);
    const popover = await screen.findByTestId('subscription-chains-popover');
    await expect(within(popover).getByText('Ещё цепочки')).toBeVisible();
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chains: MANY_CHAINS.slice(0, 4),
  },
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{y as LongChainNames,b as ManyChainsScrollable,S as MobileViewport,h as OverflowMorePopover,x as RussianLocale,_ as SingleChain,g as TwoChains,v as Unbound,C as __namedExportsOrder};