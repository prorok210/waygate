import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{t as r}from"./react-Dl6wxFMh.js";import{t as i}from"./jsx-runtime-DclU3Yl9.js";import{i as a,t as o}from"./fixturesProviders-Br1cTcGi.js";import{a as s,d as c}from"./fixtures-Ub8nGYq_.js";import{a as l,t as u}from"./fixturesEntities-BWABlNUK.js";import{n as d,t as f}from"./TransitInboundsSection-0MuKAxWi.js";function p({coreKind:e=`xray`,initialConfig:t,savedConfig:n,node:r=y,chains:i=[b]}){let[a,s]=(0,m.useState)(t);return(0,h.jsx)(`div`,{className:`mx-auto max-w-4xl rounded-lg border border-line-hairline bg-surface`,children:(0,h.jsx)(f,{coreKind:e,node:r,dnsZones:o,chains:i,coreConfig:a,savedCoreConfig:n,onChangeConfig:s})})}var m,h,g,_,v,y,b,x,S,C,w,T,E,D,O,k;function A(){return(A=e((()=>{n(),m=r(),l(),c(),a(),d(),h=i(),t(),{expect:g,userEvent:_,within:v}=__STORYBOOK_MODULE_TEST__,y={...s[0],id:301,name:`xray-exit-multi`,core_type:`xray`,public_domain:`exit.example.com`,reality_sni:`exit.example.com`,transit_port:8444,transit_transport:`xhttp`},b={...u[0],id:901,name:`sb-to-xray-vision`,label:`sing-box → Xray Vision`,hops:[{id:1,hop_order:0,kind:`node`,node_id:1,node_name:`sb-entry`,gateway_id:null,gateway_name:``,transit_family:`ipv4`,transit_inbound_tag:``,fallback_transit_inbound_tag:``,transit_uuid:``},{id:2,hop_order:1,kind:`node`,node_id:y.id,node_name:y.name,gateway_id:null,gateway_name:``,transit_family:`ipv4`,transit_inbound_tag:`sb-vision-8445`,fallback_transit_inbound_tag:``,transit_uuid:``}]},x={title:`Nodes/TransitInboundsSection`,component:p,parameters:{layout:`padded`}},S={transit_transport:`xhttp`,transit_port:8444,transit_inbounds:[{tag:`sb-vision-8445`,label:`sing-box Vision`,enabled:!0,port:8445,transport:`vision`,security_mode:`reality`,reality_sni:`vision.example.com`}]},C={args:{initialConfig:{transit_transport:`xhttp`,transit_port:8444},savedConfig:{transit_transport:`xhttp`,transit_port:8444},chains:[]}},w={args:{initialConfig:{...S,transit_inbounds:[...S.transit_inbounds,{tag:`sb-grpc-8446`,label:`sing-box gRPC ACME`,enabled:!0,port:8446,transport:`grpc`,security_mode:`tls`,tls_cert_source:`managed_acme`,tls_sni:`grpc-tr.example.com`,tls_alpn:[`h2`]}]},savedConfig:S},play:async({canvasElement:e})=>{let t=v(e);await g(t.getByTestId(`xray-transit-inbound-delete-sb-vision-8445`)).toHaveAttribute(`aria-disabled`,`true`),await g(t.getByTestId(`xray-transit-inbound-row-sb-grpc-8446`)).toBeVisible()}},T={args:{coreKind:`singbox`,node:{...y,core_type:`singbox`},initialConfig:{transit_port:8444,transit_inbounds:[{tag:`alt-grpc`,label:`Backup gRPC`,enabled:!0,port:8445,protocol:`vless`,transport:`grpc`,security_mode:`reality`,reality_sni:`alt.example.com`},{tag:`anytls-8446`,label:`AnyTLS Transit`,enabled:!0,port:8446,protocol:`anytls`,security_mode:`tls`,tls_cert_source:`managed_acme`,tls_sni:`anytls-tr.example.com`,padding_scheme:[`stop=8`,`0=30-30`],idle_session_check_interval:`30s`,idle_session_timeout:`45s`,min_idle_session:2}]},savedConfig:{transit_port:8444},chains:[]},play:async({canvasElement:e})=>{let t=v(e);await g(t.getByTestId(`singbox-transit-inbound-row-anytls-8446`)).toHaveTextContent(/anytls/i),await _.click(t.getByTestId(`singbox-add-transit-inbound-btn`));let n=v(document.body);await g(await n.findByTestId(`transit-inbound-drawer-form`)).toBeVisible()}},E={args:{initialConfig:S,savedConfig:S},play:async({canvasElement:e})=>{let t=v(e);await _.click(t.getByTestId(`xray-add-transit-inbound-btn`));let n=v(document.body),r=await n.findByTestId(`transit-inbound-drawer-form`);await _.type(v(r).getByTestId(`transit-inbound-tag-input`),`alt-v4`),await _.click(n.getByTestId(`transit-inbound-drawer-apply-btn`)),await g(v(r).getByText(/reserved/i)).toBeVisible()}},D={...w,globals:{locale:`ru`}},O={...w,globals:{viewport:{value:`mobile390`,isRotated:!1}}},k=[`Empty`,`XrayBoundAndStagedTlsAcme`,`SingboxWithCreateDrawer`,`DrawerValidationErrors`,`RussianLocale`,`MobileViewport`],C.parameters={...C.parameters,docs:{...C.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: { transit_transport: 'xhttp', transit_port: 8444 },
    savedConfig: { transit_transport: 'xhttp', transit_port: 8444 },
    chains: [],
  },
}`,...C.parameters?.docs?.source}}},w.parameters={...w.parameters,docs:{...w.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: {
      ...XRAY_SAVED,
      transit_inbounds: [
        ...(XRAY_SAVED.transit_inbounds as unknown[]),
        {
          tag: 'sb-grpc-8446',
          label: 'sing-box gRPC ACME',
          enabled: true,
          port: 8446,
          transport: 'grpc',
          security_mode: 'tls',
          tls_cert_source: 'managed_acme',
          tls_sni: 'grpc-tr.example.com',
          tls_alpn: ['h2'],
        },
      ],
    },
    savedConfig: XRAY_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('xray-transit-inbound-delete-sb-vision-8445')).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    await expect(canvas.getByTestId('xray-transit-inbound-row-sb-grpc-8446')).toBeVisible();
  },
}`,...w.parameters?.docs?.source}}},T.parameters={...T.parameters,docs:{...T.parameters?.docs,source:{originalSource:`{
  args: {
    coreKind: 'singbox',
    node: { ...XRAY_EXIT_NODE, core_type: 'singbox' },
    initialConfig: {
      transit_port: 8444,
      transit_inbounds: [
        {
          tag: 'alt-grpc',
          label: 'Backup gRPC',
          enabled: true,
          port: 8445,
          protocol: 'vless',
          transport: 'grpc',
          security_mode: 'reality',
          reality_sni: 'alt.example.com',
        },
        {
          tag: 'anytls-8446',
          label: 'AnyTLS Transit',
          enabled: true,
          port: 8446,
          protocol: 'anytls',
          security_mode: 'tls',
          tls_cert_source: 'managed_acme',
          tls_sni: 'anytls-tr.example.com',
          padding_scheme: ['stop=8', '0=30-30'],
          idle_session_check_interval: '30s',
          idle_session_timeout: '45s',
          min_idle_session: 2,
        },
      ],
    },
    savedConfig: { transit_port: 8444 },
    chains: [],
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('singbox-transit-inbound-row-anytls-8446')).toHaveTextContent(/anytls/i);
    await userEvent.click(canvas.getByTestId('singbox-add-transit-inbound-btn'));
    const doc = within(document.body);
    await expect(await doc.findByTestId('transit-inbound-drawer-form')).toBeVisible();
  },
}`,...T.parameters?.docs?.source}}},E.parameters={...E.parameters,docs:{...E.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: XRAY_SAVED,
    savedConfig: XRAY_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-add-transit-inbound-btn'));
    const doc = within(document.body);
    const form = await doc.findByTestId('transit-inbound-drawer-form');
    await userEvent.type(within(form).getByTestId('transit-inbound-tag-input'), 'alt-v4');
    await userEvent.click(doc.getByTestId('transit-inbound-drawer-apply-btn'));
    await expect(within(form).getByText(/reserved/i)).toBeVisible();
  },
}`,...E.parameters?.docs?.source}}},D.parameters={...D.parameters,docs:{...D.parameters?.docs,source:{originalSource:`{
  ...XrayBoundAndStagedTlsAcme,
  globals: { locale: 'ru' },
}`,...D.parameters?.docs?.source}}},O.parameters={...O.parameters,docs:{...O.parameters?.docs,source:{originalSource:`{
  ...XrayBoundAndStagedTlsAcme,
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
}`,...O.parameters?.docs?.source}}}})))()}A();export{E as DrawerValidationErrors,C as Empty,O as MobileViewport,D as RussianLocale,T as SingboxWithCreateDrawer,w as XrayBoundAndStagedTlsAcme,k as __namedExportsOrder,x as default};