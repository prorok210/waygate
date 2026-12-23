import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CCwAc4GL.js";import{n as a,t as o}from"./NodeDnsSyncResultBanner-ajMZLB67.js";var s,c,l,u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),i(),a(),t(),{expect:s,fn:c,within:l}=__STORYBOOK_MODULE_TEST__,u={ok:!0,node_id:1,provider_id:2,provider_name:`cf-example-dns`,provider_kind:`cloudflare`,domain:`edge-eu-01.example.com`,zone_id:`zone-example-001`,changes:[{type:`A`,name:`edge-eu-01.example.com`,action:`created`,zone_id:`zone-example-001`,record_id:`rec-a-1`,content:`198.51.100.10`,ttl:120,proxied:!1},{type:`A`,name:`alt-eu-01.example.com`,action:`updated`,zone_id:`zone-example-001`,record_id:`rec-a-2`,previous_content:`192.0.2.99`,content:`198.51.100.11`,ttl:1,proxied:!0},{type:`AAAA`,name:`edge-eu-01.example.com`,action:`unchanged`,zone_id:`zone-example-001`,record_id:`rec-aaaa-1`,content:`2001:db8::10`,ttl:60,proxied:!1}]},d=r.meta({title:`Nodes/NodeDnsSyncResultBanner`,component:o,parameters:{layout:`padded`},args:{result:u,error:null,retrying:!1,onRetry:c(),onDismiss:c()}}),f=d.story({play:async({canvasElement:e})=>{let t=l(e).getByTestId(`node-dns-sync-result`);await s(t).toHaveTextContent(`1 created · 1 updated · 1 unchanged`),await s(t).toHaveTextContent(`192.0.2.99 → 198.51.100.11`),await s(t).toHaveTextContent(`TTL 120s`),await s(t).toHaveTextContent(`TTL Auto`),await s(t).toHaveTextContent(`Proxied`)}}),p=d.story({args:{result:{...u,changes:[]}},play:async({canvasElement:e})=>{let t=l(e);await s(t.getByTestId(`node-dns-sync-result`)).toHaveTextContent(/No DNS record changes were reported/i)}}),m=d.story({args:{result:null,error:`cloudflare API error HTTP 502: upstream timeout`},play:async({canvasElement:e})=>{let t=l(e);await s(t.getByTestId(`node-dns-sync-result`)).toHaveTextContent(`upstream timeout`),await s(t.getByRole(`button`,{name:`Retry`})).toBeEnabled()}}),h=d.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{let t=l(e).getByTestId(`node-dns-sync-result`);await s(t).toHaveTextContent(`DNS синхронизирован`),await s(t).toHaveTextContent(`TTL 120 с`),await s(t).toHaveTextContent(`TTL Авто`)}}),g=[`CreatedUpdatedUnchanged`,`EmptyChanges`,`ErrorWithRetry`,`RussianLocale`],f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const banner = canvas.getByTestId('node-dns-sync-result');
    await expect(banner).toHaveTextContent('1 created · 1 updated · 1 unchanged');
    await expect(banner).toHaveTextContent('192.0.2.99 → 198.51.100.11');
    await expect(banner).toHaveTextContent('TTL 120s');
    await expect(banner).toHaveTextContent('TTL Auto');
    await expect(banner).toHaveTextContent('Proxied');
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    result: {
      ...MIXED_RESULT,
      changes: [],
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('node-dns-sync-result')).toHaveTextContent(
      /No DNS record changes were reported/i,
    );
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    result: null,
    error: 'cloudflare API error HTTP 502: upstream timeout',
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('node-dns-sync-result')).toHaveTextContent('upstream timeout');
    await expect(canvas.getByRole('button', { name: 'Retry' })).toBeEnabled();
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const banner = canvas.getByTestId('node-dns-sync-result');
    await expect(banner).toHaveTextContent('DNS синхронизирован');
    await expect(banner).toHaveTextContent('TTL 120 с');
    await expect(banner).toHaveTextContent('TTL Авто');
  },
})`,...h.input.parameters?.docs?.source}}}})))()}_();export{f as CreatedUpdatedUnchanged,p as EmptyChanges,m as ErrorWithRetry,h as RussianLocale,g as __namedExportsOrder};