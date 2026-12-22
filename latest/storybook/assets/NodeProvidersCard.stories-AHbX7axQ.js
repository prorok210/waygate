import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DrgmhDg6.js";import{a,i as o,n as s,o as c,t as l}from"./fixturesProviders-Bfir8aXh.js";import{c as u,r as d}from"./fixtures-CIl3XDD7.js";import{n as f,t as p}from"./NodeProvidersCard-B74kkA1e.js";var m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j,M,N;function P(){return(P=e((()=>{n(),u(),c(),i(),f(),t(),{expect:m,fn:h,within:g}=__STORYBOOK_MODULE_TEST__,_=new Map(a.map(e=>[e.kind,e])),v={id:1,name:`hetzner-de`,kind:`hetzner`,category:`vm`,configured_keys:[`api_token`],capabilities:a[0].capabilities,meta:{server_id:`42001001`,ip_type:`primary`,datacenter:`fsn1-dc14`}},y={id:2,name:`cf-example-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],capabilities:a[1].capabilities,meta:{zone_id:`zone-example-001`,record_name:`edge-de-01.example.com`,proxied:`false`,ttl:`60`}},b={...a[0],kind:`combined_cloud_dns`,display_name:`Combined Cloud & DNS`,category:`vm`,capabilities:{...a[0].capabilities,can_manage_dns:!0,can_discover_servers:!1}},_.set(b.kind,b),x={id:12,name:`cloud-all-in-one`,kind:`combined_cloud_dns`,category:`vm`,configured_keys:[`api_token`,`zone_id`],capabilities:b.capabilities,meta:{server_id:`srv-combined-01`,zone_id:`zone-example-001`,record_name:`edge-combined.example.com`}},S={enabled:!0,serverId:`42001001`,providerName:`hetzner-de`,data:{node_id:1,supported:!0,provider_id:1,provider_name:`hetzner-de`,provider_kind:`hetzner`,server_id:`42001001`,server:s[1][0],ipv4_drift:!1,ipv6_drift:!1},isLoading:!1,isFetching:!1,error:null,isSyncingIp:!1,refresh:h(),syncIpFromProvider:h()},C={...d[0],ip_provider_id:1,dns_provider_id:2,ip_provider_meta:v.meta,dns_provider_meta:y.meta},w=r.meta({title:`Nodes/NodeProvidersCard`,component:p,parameters:{layout:`padded`},args:{node:C,boundIpProvider:v,boundDnsProvider:y,cloudInfo:S,editing:!1,saving:!1,allProviders:o,descriptorByKind:_,ipProviderId:`1`,dnsProviderId:`2`,ipMeta:v.meta,dnsMeta:y.meta,selectedIpProvider:o[0],selectedDnsProvider:o[1],selectedIpDescriptor:a[0],selectedDnsDescriptor:a[1],serverDiscovery:{supported:!0,servers:s[1],isLoading:!1,isFetching:!1,error:null,refresh:h(),onSelectServer:h()},dnsZones:{supported:!0,zones:l,isLoading:!1,isFetching:!1,error:null,refresh:h()},onStartEdit:h(),onCancelEdit:h(),onSave:h(),onIpProviderChange:h(),onDnsProviderChange:h(),onIpMetaChange:h(),onDnsMetaChange:h()}}),T=w.story({play:async({canvasElement:e})=>{let t=g(e);await m(t.getByTestId(`node-cloud-status-card`)).toBeVisible();let n=t.getByTestId(`bound-provider-meta-2`);await m(n).toBeVisible(),await m(n).toHaveTextContent(`Zone ID:`),await m(n).toHaveTextContent(`example.com`),await m(n).toHaveTextContent(`(zone-example-001)`),await m(n.textContent).not.toContain(`zone_id`)}}),E=w.story({args:{node:{...C,ip_provider_id:null,ip_provider_meta:{},dns_provider_meta:{}},boundIpProvider:null,boundDnsProvider:{...y,meta:{}},cloudInfo:void 0,dnsZones:{supported:!0,zones:[],isLoading:!1,isFetching:!1,error:null,refresh:h()}},play:async({canvasElement:e})=>{let t=g(e).getByTestId(`bound-provider-meta-2`);await m(t).toBeVisible(),await m(t).toHaveTextContent(`No metadata configured`)}}),D=w.story({args:{node:{...C,ip_provider_id:12,dns_provider_id:12,ip_provider_meta:{server_id:`srv-combined-01`},dns_provider_meta:{zone_id:`zone-example-001`,record_name:`edge-combined.example.com`}},boundIpProvider:x,boundDnsProvider:x,cloudInfo:void 0},play:async({canvasElement:e})=>{let t=g(e).getByTestId(`bound-provider-meta-12`);await m(t).toHaveTextContent(`Server ID:`),await m(t).toHaveTextContent(`srv-combined-01`),await m(t).toHaveTextContent(`Zone ID:`),await m(t).toHaveTextContent(`example.com`)}}),O=w.story({args:{node:{...C,dns_provider_meta:{zone_id:`zone-example-verylongidentifier-0123456789abcdef`,zone_name:`very-long-delegated-subdomain.region-eu-central.example.com`,record_name:`ingress-relay-node-primary-01.very-long-delegated-subdomain.region-eu-central.example.com`,proxied:`false`,ttl:`300`,failover_pool_id:`pool-eu-central-primary-redundant-set-01`}}},parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}}}),k=w.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{let t=g(e).getByTestId(`bound-provider-meta-2`);await m(t).toHaveTextContent(`ID зоны:`),await m(t).toHaveTextContent(`example.com`),await m(t).toHaveTextContent(`TTL (сек):`)}}),A={domain:`edge-de-01.example.com`,zoneId:`zone-example-001`,ipv4:`198.51.100.10`,ipv6:`2001:db8::10`,ipv6Skipped:!1,ttl:`60`,proxied:!1,records:[{type:`A`,name:`edge-de-01.example.com`,content:`198.51.100.10`},{type:`AAAA`,name:`edge-de-01.example.com`,content:`2001:db8::10`}],ready:!0,disabledReasonKey:null},j=w.story({args:{boundDnsProvider:{...y,capabilities:_.get(`cloudflare`).capabilities},dnsSync:{preview:A,dialogOpen:!1,isPending:!1,lastResult:{ok:!0,node_id:1,provider_id:2,provider_name:`cf-example-dns`,provider_kind:`cloudflare`,domain:`edge-de-01.example.com`,zone_id:`zone-example-001`,changes:[{type:`A`,name:`edge-de-01.example.com`,action:`updated`,zone_id:`zone-example-001`,record_id:`rec-a-1`,previous_content:`192.0.2.99`,content:`198.51.100.10`,ttl:60,proxied:!1},{type:`AAAA`,name:`edge-de-01.example.com`,action:`unchanged`,zone_id:`zone-example-001`,record_id:`rec-aaaa-1`,content:`2001:db8::10`,ttl:60,proxied:!1}]},lastError:null,syncOnSave:!1,onSyncOnSaveChange:h(),onOpenDialog:h(),onDialogOpenChange:h(),onConfirmSync:h(),onDismissResult:h()}},play:async({canvasElement:e})=>{let t=g(e);await m(t.getByTestId(`node-sync-dns-btn`)).toBeEnabled(),await m(t.getByTestId(`node-dns-sync-result`)).toHaveTextContent(`192.0.2.99 → 198.51.100.10`)}}),M=w.story({args:{boundDnsProvider:{...y,capabilities:_.get(`cloudflare`).capabilities},dnsSync:{preview:{...A,ready:!1,disabledReasonKey:`missingIp`},disabledReason:`Set a public IPv4 (or published IPv6) address to sync DNS.`,dialogOpen:!1,isPending:!1,lastResult:null,lastError:`cloudflare API error HTTP 502: upstream timeout`,syncOnSave:!1,onSyncOnSaveChange:h(),onOpenDialog:h(),onDialogOpenChange:h(),onConfirmSync:h(),onDismissResult:h()}},play:async({canvasElement:e})=>{let t=g(e);await m(t.getByTestId(`node-sync-dns-btn`)).toBeDisabled(),await m(t.getByTestId(`node-dns-sync-result`)).toHaveTextContent(`upstream timeout`)}}),N=[`MixedVmAndDnsWithZoneNames`,`DnsWithoutZonesAndEmptyMeta`,`CombinedSingleProvider`,`LongMetaMobileViewport`,`RussianLocale`,`DnsSyncResultBanner`,`DnsSyncErrorAndDisabled`],T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('node-cloud-status-card')).toBeVisible();
    const dnsStrip = canvas.getByTestId('bound-provider-meta-2');
    await expect(dnsStrip).toBeVisible();
    await expect(dnsStrip).toHaveTextContent('Zone ID:');
    await expect(dnsStrip).toHaveTextContent('example.com');
    await expect(dnsStrip).toHaveTextContent('(zone-example-001)');
    await expect(dnsStrip.textContent).not.toContain('zone_id');
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: {
      ...BASE_NODE,
      ip_provider_id: null,
      ip_provider_meta: {},
      dns_provider_meta: {},
    },
    boundIpProvider: null,
    boundDnsProvider: { ...BOUND_DNS_PROVIDER, meta: {} },
    cloudInfo: undefined,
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
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: {
      ...BASE_NODE,
      ip_provider_id: 12,
      dns_provider_id: 12,
      ip_provider_meta: { server_id: 'srv-combined-01' },
      dns_provider_meta: {
        zone_id: 'zone-example-001',
        record_name: 'edge-combined.example.com',
      },
    },
    boundIpProvider: COMBINED_PROVIDER,
    boundDnsProvider: COMBINED_PROVIDER,
    cloudInfo: undefined,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const strip = canvas.getByTestId('bound-provider-meta-12');
    await expect(strip).toHaveTextContent('Server ID:');
    await expect(strip).toHaveTextContent('srv-combined-01');
    await expect(strip).toHaveTextContent('Zone ID:');
    await expect(strip).toHaveTextContent('example.com');
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...k.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    boundDnsProvider: {
      ...BOUND_DNS_PROVIDER,
      capabilities: DESCRIPTOR_BY_KIND.get('cloudflare')!.capabilities,
    },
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
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    boundDnsProvider: {
      ...BOUND_DNS_PROVIDER,
      capabilities: DESCRIPTOR_BY_KIND.get('cloudflare')!.capabilities,
    },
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
})`,...M.input.parameters?.docs?.source}}}})))()}P();export{D as CombinedSingleProvider,M as DnsSyncErrorAndDisabled,j as DnsSyncResultBanner,E as DnsWithoutZonesAndEmptyMeta,O as LongMetaMobileViewport,T as MixedVmAndDnsWithZoneNames,k as RussianLocale,N as __namedExportsOrder};