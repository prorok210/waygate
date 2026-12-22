import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CoHScTNx.js";import{n as a,t as o}from"./NodeDnsSyncDialog-C8EF7Xp8.js";var s,c,l,u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),i(),a(),t(),{expect:s,fn:c,within:l}=__STORYBOOK_MODULE_TEST__,u={domain:`edge-eu-01.example.com`,zoneId:`zone-example-001`,ipv4:`198.51.100.10`,ipv6:`2001:db8::10`,ipv6Skipped:!1,ttl:``,proxied:!1,records:[{type:`A`,name:`edge-eu-01.example.com`,content:`198.51.100.10`},{type:`AAAA`,name:`edge-eu-01.example.com`,content:`2001:db8::10`}],ready:!0,disabledReasonKey:null},d=r.meta({title:`Nodes/NodeDnsSyncDialog`,component:o,parameters:{layout:`fullscreen`},args:{open:!0,onOpenChange:c(),providerName:`cf-example-dns`,providerKind:`cloudflare`,preview:u,loading:!1,onConfirm:c()}}),f=d.story({play:async()=>{let e=await l(document.body).findByRole(`dialog`);await s(l(e).getByTestId(`node-sync-dns-confirm-btn`)).toBeEnabled(),await s(e).toHaveTextContent(`Default (120s)`),await s(e).toHaveTextContent(`DNS only`)}}),p=d.story({args:{preview:{...u,ttl:`300`,proxied:!0}},play:async()=>{let e=await l(document.body).findByRole(`dialog`);await s(e).toHaveTextContent(`Auto`),await s(e).toHaveTextContent(`Proxied`)}}),m=d.story({args:{loading:!0},play:async()=>{let e=await l(document.body).findByRole(`dialog`);await s(l(e).getByTestId(`node-sync-dns-confirm-btn`)).toBeDisabled()}}),h=d.story({args:{preview:{...u,ipv6:``,ipv6Skipped:!0,ttl:`120`,records:[{type:`A`,name:`edge-eu-01.example.com`,content:`198.51.100.10`}]}},play:async()=>{let e=await l(document.body).findByRole(`dialog`);await s(e).toHaveTextContent(`120s`),await s(e).toHaveTextContent(/AAAA will be skipped/i)}}),g=d.story({args:{preview:{...u,domain:`primary-relay-node-eu-central-01.very-long-delegated-subdomain.example.com`,ttl:`300`,records:[{type:`A`,name:`primary-relay-node-eu-central-01.very-long-delegated-subdomain.example.com`,content:`198.51.100.10`},{type:`AAAA`,name:`primary-relay-node-eu-central-01.very-long-delegated-subdomain.example.com`,content:`2001:db8:abcd:ef01::10`}]}},parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}}}),_=d.story({globals:{locale:`ru`},args:{preview:{...u,ttl:`120`}},play:async()=>{let e=await l(document.body).findByRole(`dialog`);await s(e).toHaveTextContent(`Синхронизация DNS-записей`),await s(e).toHaveTextContent(`120 с`)}}),v=[`DefaultOpen`,`ProxiedAutoTtl`,`LoadingState`,`Ipv6SkippedNotice`,`LongDomainMobile`,`RussianLocale`],f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(within(dialog).getByTestId('node-sync-dns-confirm-btn')).toBeEnabled();
    await expect(dialog).toHaveTextContent('Default (120s)');
    await expect(dialog).toHaveTextContent('DNS only');
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    preview: {
      ...DEFAULT_PREVIEW,
      ttl: '300',
      proxied: true,
    },
  },
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(dialog).toHaveTextContent('Auto');
    await expect(dialog).toHaveTextContent('Proxied');
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    loading: true,
  },
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(within(dialog).getByTestId('node-sync-dns-confirm-btn')).toBeDisabled();
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    preview: {
      ...DEFAULT_PREVIEW,
      ipv6: '',
      ipv6Skipped: true,
      ttl: '120',
      records: [{ type: 'A', name: 'edge-eu-01.example.com', content: '198.51.100.10' }],
    },
  },
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(dialog).toHaveTextContent('120s');
    await expect(dialog).toHaveTextContent(/AAAA will be skipped/i);
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    preview: {
      ...DEFAULT_PREVIEW,
      domain: 'primary-relay-node-eu-central-01.very-long-delegated-subdomain.example.com',
      ttl: '300',
      records: [
        {
          type: 'A',
          name: 'primary-relay-node-eu-central-01.very-long-delegated-subdomain.example.com',
          content: '198.51.100.10',
        },
        {
          type: 'AAAA',
          name: 'primary-relay-node-eu-central-01.very-long-delegated-subdomain.example.com',
          content: '2001:db8:abcd:ef01::10',
        },
      ],
    },
  },
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  args: {
    preview: { ...DEFAULT_PREVIEW, ttl: '120' },
  },
  play: async () => {
    const dialog = await within(document.body).findByRole('dialog');
    await expect(dialog).toHaveTextContent('Синхронизация DNS-записей');
    await expect(dialog).toHaveTextContent('120 с');
  },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{f as DefaultOpen,h as Ipv6SkippedNotice,m as LoadingState,g as LongDomainMobile,p as ProxiedAutoTtl,_ as RussianLocale,v as __namedExportsOrder};