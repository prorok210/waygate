import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{a as r,d as i}from"./fixtures-DTO4psrU.js";import{n as a,s as o}from"./fixturesEntities-CB7tmBz9.js";import{n as s,t as c}from"./NodeTransitInboundsSpecCard-HzqxN6H_.js";var l,u,d,f,p,m,h,g,_;function v(){return(v=e((()=>{n(),o(),i(),s(),t(),{expect:l,within:u}=__STORYBOOK_MODULE_TEST__,d={...r[0],id:350,name:`xray-exit-spec`,core_type:`xray`,public_domain:`exit.example.com`,reality_sni:`exit.example.com`},f={...a[0],id:950,name:`sb-to-xray-vision`,hops:[{id:1,hop_order:0,kind:`node`,node_id:1,node_name:`sb-entry`,gateway_id:null,gateway_name:``,transit_family:`ipv4`,transit_inbound_tag:``,fallback_transit_inbound_tag:``,transit_uuid:``},{id:2,hop_order:1,kind:`node`,node_id:d.id,node_name:d.name,gateway_id:null,gateway_name:``,transit_family:`ipv4`,transit_inbound_tag:`sb-vision-8445`,fallback_transit_inbound_tag:``,transit_uuid:``}]},p={title:`Nodes/NodeTransitInboundsSpecCard`,component:c,parameters:{layout:`padded`}},m={args:{coreKind:`xray`,node:d,chains:[f],coreConfig:{transit_inbounds:[{tag:`sb-vision-8445`,label:`sing-box Vision`,enabled:!0,port:8445,transport:`vision`,security_mode:`reality`,reality_sni:`vision.example.com`},{tag:`sb-grpc-8446`,enabled:!1,port:8446,transport:`grpc`,security_mode:`tls`,tls_cert_source:`managed_acme`,tls_sni:`grpc-tr.example.com`}]}},play:async({canvasElement:e})=>{let t=u(e);await l(t.getByTestId(`xray-transit-inbounds-spec-list`)).toBeVisible(),await l(t.getByText(`sb-vision-8445`)).toBeVisible(),await l(t.getByText(`:8445`)).toBeVisible()}},h={...m,globals:{locale:`ru`}},g={args:{coreKind:`singbox`,node:{...d,name:`sb-exit-spec`,core_type:`singbox`},chains:[],coreConfig:{transit_inbounds:[{tag:`anytls-8445`,label:`AnyTLS Transit`,enabled:!0,port:8445,protocol:`anytls`,security_mode:`tls`,tls_cert_source:`managed_acme`,tls_sni:`anytls-tr.example.com`}]}},play:async({canvasElement:e})=>{let t=u(e);await l(t.getByTestId(`singbox-transit-inbounds-spec-list`)).toBeVisible(),await l(t.getByText(`anytls-8445`)).toBeVisible(),await l(t.getByText(`anytls`)).toBeVisible()}},_=[`PopulatedXray`,`RussianLocale`,`SingboxWithAnytls`],m.parameters={...m.parameters,docs:{...m.parameters?.docs,source:{originalSource:`{
  args: {
    coreKind: 'xray',
    node: EXIT_NODE,
    chains: [BOUND_CHAIN],
    coreConfig: {
      transit_inbounds: [
        {
          tag: 'sb-vision-8445',
          label: 'sing-box Vision',
          enabled: true,
          port: 8445,
          transport: 'vision',
          security_mode: 'reality',
          reality_sni: 'vision.example.com',
        },
        {
          tag: 'sb-grpc-8446',
          enabled: false,
          port: 8446,
          transport: 'grpc',
          security_mode: 'tls',
          tls_cert_source: 'managed_acme',
          tls_sni: 'grpc-tr.example.com',
        },
      ],
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('xray-transit-inbounds-spec-list')).toBeVisible();
    await expect(canvas.getByText('sb-vision-8445')).toBeVisible();
    await expect(canvas.getByText(':8445')).toBeVisible();
  },
}`,...m.parameters?.docs?.source}}},h.parameters={...h.parameters,docs:{...h.parameters?.docs,source:{originalSource:`{
  ...PopulatedXray,
  globals: { locale: 'ru' },
}`,...h.parameters?.docs?.source}}},g.parameters={...g.parameters,docs:{...g.parameters?.docs,source:{originalSource:`{
  args: {
    coreKind: 'singbox',
    node: { ...EXIT_NODE, name: 'sb-exit-spec', core_type: 'singbox' },
    chains: [],
    coreConfig: {
      transit_inbounds: [
        {
          tag: 'anytls-8445',
          label: 'AnyTLS Transit',
          enabled: true,
          port: 8445,
          protocol: 'anytls',
          security_mode: 'tls',
          tls_cert_source: 'managed_acme',
          tls_sni: 'anytls-tr.example.com',
        },
      ],
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('singbox-transit-inbounds-spec-list')).toBeVisible();
    await expect(canvas.getByText('anytls-8445')).toBeVisible();
    await expect(canvas.getByText('anytls')).toBeVisible();
  },
}`,...g.parameters?.docs?.source}}}})))()}v();export{m as PopulatedXray,h as RussianLocale,g as SingboxWithAnytls,_ as __namedExportsOrder,p as default};