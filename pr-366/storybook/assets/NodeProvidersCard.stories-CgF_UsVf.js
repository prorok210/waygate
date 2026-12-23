import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BIyg-vxD.js";import{i as a,n as o,r as s,t as c}from"./fixturesProviders-Br1cTcGi.js";import{a as l,d as u}from"./fixtures-Ub8nGYq_.js";import{n as d,t as f}from"./NodeProvidersCard-tEPEiu_P.js";var p,m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k;function A(){return(A=e((()=>{n(),a(),u(),i(),d(),t(),{expect:p,fn:m,within:h}=__STORYBOOK_MODULE_TEST__,g=new Map(s.map(e=>[e.kind,e])),_=g.get(`cloudflare`),v={id:2,name:`cf-example-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],capabilities:_.capabilities,meta:{zone_id:`zone-example-001`,record_name:`edge-de-01.example.com`,proxied:`false`,ttl:`60`}},y={...l[0],dns_provider_id:2,dns_provider_meta:v.meta},b=r.meta({title:`Nodes/NodeProvidersCard`,component:f,parameters:{layout:`padded`},args:{node:y,boundDnsProvider:v,editing:!1,saving:!1,allProviders:o,descriptorByKind:g,dnsProviderId:`2`,dnsMeta:v.meta,selectedDnsProvider:o[0],selectedDnsDescriptor:_,dnsZones:{supported:!0,zones:c,isLoading:!1,isFetching:!1,error:null,refresh:m()},onStartEdit:m(),onCancelEdit:m(),onSave:m(),onDnsProviderChange:m(),onDnsMetaChange:m()}}),x=b.story({play:async({canvasElement:e})=>{let t=h(e).getByTestId(`bound-provider-meta-2`);await p(t).toBeVisible(),await p(t).toHaveTextContent(`Zone ID:`),await p(t).toHaveTextContent(`example.com`),await p(t).toHaveTextContent(`(zone-example-001)`),await p(t.textContent).not.toContain(`zone_id`)}}),S=b.story({args:{node:{...y,dns_provider_meta:{}},boundDnsProvider:{...v,meta:{}},dnsZones:{supported:!0,zones:[],isLoading:!1,isFetching:!1,error:null,refresh:m()}},play:async({canvasElement:e})=>{let t=h(e).getByTestId(`bound-provider-meta-2`);await p(t).toBeVisible(),await p(t).toHaveTextContent(`No metadata configured`)}}),C=b.story({args:{node:{...y,dns_provider_id:null,dns_provider_meta:{}},boundDnsProvider:null,dnsProviderId:``,dnsMeta:{},selectedDnsProvider:void 0,selectedDnsDescriptor:void 0},play:async({canvasElement:e})=>{let t=h(e);await p(t.getByText(`No DNS provider bound to this node yet.`)).toBeVisible(),await p(t.getByRole(`button`,{name:`Bind DNS provider`})).toBeVisible()}}),w=b.story({args:{node:{...y,dns_provider_meta:{zone_id:`zone-example-verylongidentifier-0123456789abcdef`,zone_name:`very-long-delegated-subdomain.region-eu-central.example.com`,record_name:`ingress-relay-node-primary-01.very-long-delegated-subdomain.region-eu-central.example.com`,proxied:`false`,ttl:`300`,failover_pool_id:`pool-eu-central-primary-redundant-set-01`}}},parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}}}),T=b.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{let t=h(e).getByTestId(`bound-provider-meta-2`);await p(t).toHaveTextContent(`ID зоны:`),await p(t).toHaveTextContent(`example.com`),await p(t).toHaveTextContent(`TTL (сек):`)}}),E={domain:`edge-de-01.example.com`,zoneId:`zone-example-001`,ipv4:`198.51.100.10`,ipv6:`2001:db8::10`,ipv6Skipped:!1,ttl:`60`,proxied:!1,records:[{type:`A`,name:`edge-de-01.example.com`,content:`198.51.100.10`},{type:`AAAA`,name:`edge-de-01.example.com`,content:`2001:db8::10`}],ready:!0,disabledReasonKey:null},D=b.story({args:{dnsSync:{preview:E,dialogOpen:!1,isPending:!1,lastResult:{ok:!0,node_id:1,provider_id:2,provider_name:`cf-example-dns`,provider_kind:`cloudflare`,domain:`edge-de-01.example.com`,zone_id:`zone-example-001`,changes:[{type:`A`,name:`edge-de-01.example.com`,action:`updated`,zone_id:`zone-example-001`,record_id:`rec-a-1`,previous_content:`192.0.2.99`,content:`198.51.100.10`,ttl:60,proxied:!1},{type:`AAAA`,name:`edge-de-01.example.com`,action:`unchanged`,zone_id:`zone-example-001`,record_id:`rec-aaaa-1`,content:`2001:db8::10`,ttl:60,proxied:!1}]},lastError:null,syncOnSave:!1,onSyncOnSaveChange:m(),onOpenDialog:m(),onDialogOpenChange:m(),onConfirmSync:m(),onDismissResult:m()}},play:async({canvasElement:e})=>{let t=h(e);await p(t.getByTestId(`node-sync-dns-btn`)).toBeEnabled(),await p(t.getByTestId(`node-dns-sync-result`)).toHaveTextContent(`192.0.2.99 → 198.51.100.10`)}}),O=b.story({args:{dnsSync:{preview:{...E,ready:!1,disabledReasonKey:`missingIp`},disabledReason:`Set a public IPv4 (or published IPv6) address to sync DNS.`,dialogOpen:!1,isPending:!1,lastResult:null,lastError:`cloudflare API error HTTP 502: upstream timeout`,syncOnSave:!1,onSyncOnSaveChange:m(),onOpenDialog:m(),onDialogOpenChange:m(),onConfirmSync:m(),onDismissResult:m()}},play:async({canvasElement:e})=>{let t=h(e);await p(t.getByTestId(`node-sync-dns-btn`)).toBeDisabled(),await p(t.getByTestId(`node-dns-sync-result`)).toHaveTextContent(`upstream timeout`)}}),k=[`BoundCloudflareDnsWithZoneNames`,`DnsWithoutZonesAndEmptyMeta`,`UnboundDnsProvider`,`LongMetaMobileViewport`,`RussianLocale`,`DnsSyncResultBanner`,`DnsSyncErrorAndDisabled`],x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const dnsStrip = canvas.getByTestId('bound-provider-meta-2');
    await expect(dnsStrip).toBeVisible();
    await expect(dnsStrip).toHaveTextContent('Zone ID:');
    await expect(dnsStrip).toHaveTextContent('example.com');
    await expect(dnsStrip).toHaveTextContent('(zone-example-001)');
    await expect(dnsStrip.textContent).not.toContain('zone_id');
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: {
      ...BASE_NODE,
      dns_provider_meta: {},
    },
    boundDnsProvider: { ...BOUND_DNS_PROVIDER, meta: {} },
    dnsZones: {
      supported: true,
      zones: [],
      isLoading: false,
      isFetching: false,
      error: null,
      refresh: fn(),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const strip = canvas.getByTestId('bound-provider-meta-2');
    await expect(strip).toBeVisible();
    await expect(strip).toHaveTextContent('No metadata configured');
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: {
      ...BASE_NODE,
      dns_provider_id: null,
      dns_provider_meta: {},
    },
    boundDnsProvider: null,
    dnsProviderId: '',
    dnsMeta: {},
    selectedDnsProvider: undefined,
    selectedDnsDescriptor: undefined,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText('No DNS provider bound to this node yet.')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Bind DNS provider' })).toBeVisible();
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: {
      ...BASE_NODE,
      dns_provider_meta: {
        zone_id: 'zone-example-verylongidentifier-0123456789abcdef',
        zone_name: 'very-long-delegated-subdomain.region-eu-central.example.com',
        record_name:
          'ingress-relay-node-primary-01.very-long-delegated-subdomain.region-eu-central.example.com',
        proxied: 'false',
        ttl: '300',
        failover_pool_id: 'pool-eu-central-primary-redundant-set-01',
      },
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
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const dnsStrip = canvas.getByTestId('bound-provider-meta-2');
    await expect(dnsStrip).toHaveTextContent('ID зоны:');
    await expect(dnsStrip).toHaveTextContent('example.com');
    await expect(dnsStrip).toHaveTextContent('TTL (сек):');
  },
})`,...T.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    dnsSync: {
      preview: SAMPLE_DNS_PREVIEW,
      dialogOpen: false,
      isPending: false,
      lastResult: {
        ok: true,
        node_id: 1,
        provider_id: 2,
        provider_name: 'cf-example-dns',
        provider_kind: 'cloudflare',
        domain: 'edge-de-01.example.com',
        zone_id: 'zone-example-001',
        changes: [
          {
            type: 'A',
            name: 'edge-de-01.example.com',
            action: 'updated',
            zone_id: 'zone-example-001',
            record_id: 'rec-a-1',
            previous_content: '192.0.2.99',
            content: '198.51.100.10',
            ttl: 60,
            proxied: false,
          },
          {
            type: 'AAAA',
            name: 'edge-de-01.example.com',
            action: 'unchanged',
            zone_id: 'zone-example-001',
            record_id: 'rec-aaaa-1',
            content: '2001:db8::10',
            ttl: 60,
            proxied: false,
          },
        ],
      },
      lastError: null,
      syncOnSave: false,
      onSyncOnSaveChange: fn(),
      onOpenDialog: fn(),
      onDialogOpenChange: fn(),
      onConfirmSync: fn(),
      onDismissResult: fn(),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('node-sync-dns-btn')).toBeEnabled();
    await expect(canvas.getByTestId('node-dns-sync-result')).toHaveTextContent('192.0.2.99 → 198.51.100.10');
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    dnsSync: {
      preview: { ...SAMPLE_DNS_PREVIEW, ready: false, disabledReasonKey: 'missingIp' },
      disabledReason: 'Set a public IPv4 (or published IPv6) address to sync DNS.',
      dialogOpen: false,
      isPending: false,
      lastResult: null,
      lastError: 'cloudflare API error HTTP 502: upstream timeout',
      syncOnSave: false,
      onSyncOnSaveChange: fn(),
      onOpenDialog: fn(),
      onDialogOpenChange: fn(),
      onConfirmSync: fn(),
      onDismissResult: fn(),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('node-sync-dns-btn')).toBeDisabled();
    await expect(canvas.getByTestId('node-dns-sync-result')).toHaveTextContent('upstream timeout');
  },
})`,...O.input.parameters?.docs?.source}}}})))()}A();export{x as BoundCloudflareDnsWithZoneNames,O as DnsSyncErrorAndDisabled,D as DnsSyncResultBanner,S as DnsWithoutZonesAndEmptyMeta,w as LongMetaMobileViewport,T as RussianLocale,C as UnboundDnsProvider,k as __namedExportsOrder};