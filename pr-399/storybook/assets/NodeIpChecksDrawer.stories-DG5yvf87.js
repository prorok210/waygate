import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{a as o,r as s}from"./fixturesNodeDetail-CRaLYHRR.js";import{i as c,n as l,r as u,t as d}from"./NodeIpDriftBanner-DqJKyrDo.js";var f,p,m,h,g,_,v,y,b,x,S,C,w,T,E;function D(){return(D=e((()=>{n(),i(),o(),c(),l(),f=a(),t(),{expect:p,fn:m,userEvent:h,within:g}=__STORYBOOK_MODULE_TEST__,_=s(1),v=s(3),y=Array.from({length:42},(e,t)=>{let n=t%2==1,r=t===1;return{id:500+t,node_id:_.node.id,node_name:_.node.name,family:n?`ipv6`:`ipv4`,ip:n?`2001:db8::10`:`192.0.2.10`,port:8443,ok:!r,rtt_ms:r?0:n?19:14,detail:r?`dial tcp6 [2001:db8::10]:8443: connect: network is unreachable`:`TLS handshake verified`,checked_at:`2026-12-02T14:${String(59-t%60).padStart(2,`0`)}:00Z`}}),b=r.meta({title:`Nodes/NodeIpChecksDrawer`,component:u,parameters:{layout:`fullscreen`},args:{open:!0,onOpenChange:m(),node:_.node,checks:y,checksLoading:!1,latestIpv4Check:y[0],latestIpv6Check:y[1],runCheckPending:!1,applyDetectedPending:!1,canSyncDnsAfterApply:!1,syncDnsReadyAfterApply:!1,onRunCheck:m(),onApplyDetectedIp:m()}}),x=b.story({play:async()=>{let e=await g(document.body).findByRole(`dialog`);await p(g(e).getByTestId(`drawer-run-ip-check-btn`)).toBeVisible(),await p(g(e).getByTestId(`node-ip-card-ipv4`)).toHaveTextContent(`14 ms ✓`),await p(g(e).getByText(`dial tcp6 [2001:db8::10]:8443: connect: network is unreachable`)).toBeVisible();let t=g(e).getByTestId(`ip-checks-load-more-btn`);await h.click(t),await p(g(e).queryByTestId(`ip-checks-load-more-btn`)).toBeNull()}}),S=b.story({args:{node:v.node,checks:y.slice(0,4),canSyncDnsAfterApply:!0,syncDnsReadyAfterApply:!0}}),C=b.story({args:{checks:[],latestIpv4Check:null,latestIpv6Check:null}}),w=b.story({parameters:{layout:`padded`},render:()=>(0,f.jsx)(d,{node:v.node,canSyncDnsAfterApply:!0,syncDnsReadyAfterApply:!0,onApplyDetectedIp:m()})}),T=b.story({globals:{locale:`ru`}}),E=[`ProgressiveHistoryWithFailure`,`WithDriftAndDnsSync`,`EmptyHistory`,`DriftBannerStandalone`,`RussianLocale`],x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const body = within(document.body);
    const dialog = await body.findByRole('dialog');
    await expect(within(dialog).getByTestId('drawer-run-ip-check-btn')).toBeVisible();
    await expect(within(dialog).getByTestId('node-ip-card-ipv4')).toHaveTextContent('14 ms ✓');
    await expect(
      within(dialog).getByText('dial tcp6 [2001:db8::10]:8443: connect: network is unreachable'),
    ).toBeVisible();
    const loadMore = within(dialog).getByTestId('ip-checks-load-more-btn');
    await userEvent.click(loadMore);
    await expect(within(dialog).queryByTestId('ip-checks-load-more-btn')).toBeNull();
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: detail3.node,
    checks: MANY_CHECKS.slice(0, 4),
    canSyncDnsAfterApply: true,
    syncDnsReadyAfterApply: true,
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    checks: [],
    latestIpv4Check: null,
    latestIpv6Check: null,
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  parameters: { layout: 'padded' },
  render: () => (
    <NodeIpDriftBanner
      node={detail3.node}
      canSyncDnsAfterApply
      syncDnsReadyAfterApply
      onApplyDetectedIp={fn()}
    />
  ),
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...T.input.parameters?.docs?.source}}}})))()}D();export{w as DriftBannerStandalone,C as EmptyHistory,x as ProgressiveHistoryWithFailure,T as RussianLocale,S as WithDriftAndDnsSync,E as __namedExportsOrder};