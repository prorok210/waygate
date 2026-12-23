import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CZFxdoDw.js";import{a,r as o}from"./fixturesNodeDetail-Da5MnCda.js";import{n as s,t as c}from"./NodePkiRevokeDialog-Dmwg5MCG.js";var l,u,d,f,p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),i(),a(),s(),t(),{expect:l,fn:u,screen:d,within:f}=__STORYBOOK_MODULE_TEST__,p={...o(1).node,name:`edge-rev-eu-01`,connection_mode:`reverse`,last_cert_serial_hex:`04a1b201`,last_cert_expires_at:`2027-06-01T00:00:00Z`},m=r.meta({title:`Nodes/NodePkiRevokeDialog`,component:c,args:{open:!0,onOpenChange:u(),node:p,mtlsCert:{status:`valid`,days_left:180,serial:`04a1b201`,not_after:`2027-06-01T00:00:00Z`,subject_cn:`edge-rev-eu-01`},reason:``,onReasonChange:u(),manualSerial:``,onManualSerialChange:u(),error:null,result:null,isPending:!1,onConfirm:u(),onCreateJoinToken:u()}}),h=m.story({play:async()=>{let e=await d.findByRole(`dialog`);await l(f(e).getByTestId(`revoke-pki-known-serial`)).toHaveTextContent(`04a1b201`),await l(f(e).getByTestId(`confirm-revoke-pki-btn`)).toBeVisible()}}),g=m.story({args:{node:{...p,last_cert_serial_hex:``,last_cert_expires_at:null},mtlsCert:{status:`unavailable`}},play:async()=>{let e=await d.findByRole(`dialog`);await l(f(e).getByTestId(`revoke-pki-serial-input`)).toBeVisible()}}),_=m.story({args:{result:{ok:!0,node_id:p.id,serial_hex:`04a1b201`,revoked_at:`2026-12-22T20:00:00Z`,sessions_closed:1}},play:async()=>{let e=await d.findByRole(`dialog`);await l(f(e).getByTestId(`revoke-pki-success-state`)).toHaveTextContent(`04a1b201`),await l(f(e).getByTestId(`post-revoke-reenroll-btn`)).toBeVisible()}}),v=m.story({args:{node:{...p,name:`edge-direct-eu-01`,connection_mode:`direct`},result:{ok:!0,node_id:p.id,serial_hex:`04a1b201`,revoked_at:`2026-12-22T20:00:00Z`,sessions_closed:0},onCreateJoinToken:void 0},play:async()=>{let e=await d.findByRole(`dialog`);await l(f(e).getByTestId(`revoke-pki-success-state`)).toHaveTextContent(`waygated pki rotate-node --name edge-direct-eu-01`),await l(f(e).queryByTestId(`post-revoke-reenroll-btn`)).toBeNull()}}),y=m.story({globals:{locale:`ru`},play:async()=>{let e=await d.findByRole(`dialog`);await l(f(e).getByTestId(`confirm-revoke-pki-btn`)).toHaveTextContent(/Отозвать сертификат/i)}}),b=[`ConfirmKnownSerial`,`ConfirmUnknownSerialManual`,`PostRevokeReenrollReady`,`PostRevokeDirectNodeCliGuidance`,`RussianLocale`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('revoke-pki-known-serial')).toHaveTextContent('04a1b201');
    await expect(within(dialog).getByTestId('confirm-revoke-pki-btn')).toBeVisible();
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: {
      ...sampleNode,
      last_cert_serial_hex: '',
      last_cert_expires_at: null,
    },
    mtlsCert: {
      status: 'unavailable',
    },
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('revoke-pki-serial-input')).toBeVisible();
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    result: {
      ok: true,
      node_id: sampleNode.id,
      serial_hex: '04a1b201',
      revoked_at: '2026-12-22T20:00:00Z',
      sessions_closed: 1,
    },
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('revoke-pki-success-state')).toHaveTextContent('04a1b201');
    await expect(within(dialog).getByTestId('post-revoke-reenroll-btn')).toBeVisible();
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: {
      ...sampleNode,
      name: 'edge-direct-eu-01',
      connection_mode: 'direct',
    },
    result: {
      ok: true,
      node_id: sampleNode.id,
      serial_hex: '04a1b201',
      revoked_at: '2026-12-22T20:00:00Z',
      sessions_closed: 0,
    },
    onCreateJoinToken: undefined,
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('revoke-pki-success-state')).toHaveTextContent(
      'waygated pki rotate-node --name edge-direct-eu-01',
    );
    await expect(within(dialog).queryByTestId('post-revoke-reenroll-btn')).toBeNull();
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('confirm-revoke-pki-btn')).toHaveTextContent(
      /Отозвать сертификат/i,
    );
  },
})`,...y.input.parameters?.docs?.source}}}})))()}x();export{h as ConfirmKnownSerial,g as ConfirmUnknownSerialManual,v as PostRevokeDirectNodeCliGuidance,_ as PostRevokeReenrollReady,y as RussianLocale,b as __namedExportsOrder};