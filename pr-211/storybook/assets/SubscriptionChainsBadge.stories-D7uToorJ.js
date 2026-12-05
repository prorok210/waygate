import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{G as r,V as i,W as a,n as o,t as s}from"./preview-Cw74-0eq.js";import{n as c,t as l}from"./SubscriptionChainsBadge-BCS4zcSY.js";var u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),s(),r(),i(),c(),t(),{expect:u,screen:d}=__STORYBOOK_MODULE_TEST__,f=o.meta({title:`Subscriptions/SubscriptionChainsBadge`,component:l,args:{chains:a[0].chains}}),p=f.story({play:async({canvas:e,userEvent:t})=>{let n=e.getByTestId(`subscription-chains-trigger`);await t.click(n);let r=await d.findByTestId(`subscription-chains-popover`);await u(r).toBeVisible()}}),m=f.story({args:{chains:a[1].chains}}),h=f.story({args:{chains:[]}}),g=[`MultipleChains`,`SingleChain`,`Unbound`],p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas, userEvent }) => {
    const trigger = canvas.getByTestId('subscription-chains-trigger');
    await userEvent.click(trigger);
    const popover = await screen.findByTestId('subscription-chains-popover');
    await expect(popover).toBeVisible();
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chains: MOCK_SUBSCRIPTIONS[1]!.chains,
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chains: [],
  },
})`,...h.input.parameters?.docs?.source}}}})))()}_();export{p as MultipleChains,m as SingleChain,h as Unbound,g as __namedExportsOrder};