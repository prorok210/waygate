import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{t as r}from"./react-Dl6wxFMh.js";import{t as i}from"./jsx-runtime-DclU3Yl9.js";import{i as a,n as o,t as s}from"./fixturesProviders-Br1cTcGi.js";import{a as c,d as l}from"./fixtures-DTO4psrU.js";import{n as u,s as d}from"./fixturesEntities-CB7tmBz9.js";import{n as f,t as p}from"./XrayClientInboundsSection-Tt5hIOYr.js";function m({initialConfig:e,savedConfig:t,node:n=c[0],dnsZones:r=s,chains:i=u}){let[a,l]=(0,h.useState)(e);return(0,g.jsx)(`div`,{className:`mx-auto max-w-4xl rounded-lg border border-line-hairline bg-surface`,children:(0,g.jsx)(p,{node:n,dnsProvider:o[1],dnsZones:r,nodes:c,chains:i,coreConfig:a,savedCoreConfig:t,onChangeConfig:l})})}var h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j,M;function N(){return(N=e((()=>{n(),h=r(),a(),d(),l(),f(),g=i(),t(),{expect:_,userEvent:v,within:y}=__STORYBOOK_MODULE_TEST__,b={title:`Nodes/XrayClientInboundsSection`,component:m,parameters:{layout:`padded`}},x={client_transport:`xhttp`,transit_transport:`xhttp`,direct_port:8443,transit_port:8444},S=c[0].core_config??x,C={args:{initialConfig:x,savedConfig:x,chains:[]}},w={args:{initialConfig:S,savedConfig:S},play:async({canvasElement:e})=>{let t=y(e);await v.click(t.getByTestId(`xray-inbound-edit-primary`));let n=await y(document.body).findByTestId(`xray-inbound-drawer-form`);await _(n).toBeVisible(),await _(y(n).getByLabelText(/Direct Port/i)).toBeVisible()}},T={args:{initialConfig:{...S,client_inbounds:[...S.client_inbounds??[],{tag:`grpc-alt`,label:`gRPC Fallback`,enabled:!0,port:2083,transport:`grpc`,grpc_service_name:`waygate-grpc`,security_mode:`reality`,reality_sni:`grpc.example.com`,behind_sni_mux:!1},{tag:`legacy-ws`,label:`Maintenance`,enabled:!1,port:2087,transport:`ws`,security_mode:`none`,none_listen_addr:`127.0.0.1`,cdn_host:`legacy.example.com`,cdn_port:443,behind_sni_mux:!1}]},savedConfig:S}},E={args:{initialConfig:S,savedConfig:S},play:async({canvasElement:e})=>{let t=y(e).getByTestId(`xray-add-inbound-btn`);await v.click(t);let n=await y(document.body).findByTestId(`xray-inbound-drawer-form`);await _(n).toBeVisible();let r=y(n).getByLabelText(/Listen Port/i);await _(r.value).toBe(`2083`)}},D={args:{initialConfig:S,savedConfig:S},play:async({canvasElement:e})=>{let t=y(e);await v.click(t.getByTestId(`xray-inbound-edit-vision-2443`));let n=await y(document.body).findByTestId(`xray-inbound-drawer-form`);await _(y(n).getByLabelText(/Inbound Tag/i)).toBeDisabled(),await v.click(y(n).getByRole(`switch`,{name:/Inbound Enabled/i})),await _(y(n).getByText(/de-direct-vision/)).toBeVisible()}},O={globals:{locale:`ru`},args:{initialConfig:T.args?.initialConfig??S,savedConfig:S}},k={args:{node:{...c[0],public_domain:`edge.example.com`,dns_provider_id:2},initialConfig:{client_transport:`xhttp`,transit_transport:`xhttp`,direct_port:8443,transit_port:8444,security_mode:`tls`,tls_cert_source:`managed_acme`,tls_acme_challenge:`dns01`,tls_sni:`edge.example.com`},savedConfig:x},play:async({canvasElement:e})=>{let t=y(e);await v.click(t.getByTestId(`xray-inbound-edit-primary`));let n=await y(document.body).findByTestId(`xray-inbound-drawer-form`);await _(y(n).getByRole(`combobox`,{name:/ACME Challenge/i})).toBeVisible(),await _(y(n).getByTestId(`xray-inbound-tls-acme-zone-picker`)).toBeVisible(),await _(y(n).getByText(`Issued certificate domain: edge.example.com`)).toBeVisible()}},A={globals:{locale:`ru`},args:k.args,play:async({canvasElement:e})=>{let t=y(e);await v.click(t.getByTestId(`xray-inbound-edit-primary`));let n=await y(document.body).findByTestId(`xray-inbound-drawer-form`);await _(y(n).getByTestId(`xray-inbound-tls-acme-zone-picker`)).toBeVisible(),await _(y(n).getByText(`Выпускаемый домен сертификата: edge.example.com`)).toBeVisible()}},j={args:{initialConfig:{...x,primary_inbound_enabled:!1},savedConfig:{...x,primary_inbound_enabled:!1},chains:[]}},M=[`PrimaryOnly`,`EditPrimaryDrawerInteractive`,`PopulatedWithDraftAndBound`,`CreateDrawerInteractive`,`EditBoundDrawerInteractive`,`RussianLocale`,`ManagedAcmeTlsInteractive`,`ManagedAcmeTlsRussianLocale`,`ZeroInboundsExitOnly`],C.parameters={...C.parameters,docs:{...C.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: EMPTY_CFG,
    savedConfig: EMPTY_CFG,
    chains: [],
  },
}`,...C.parameters?.docs?.source}}},w.parameters={...w.parameters,docs:{...w.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-inbound-edit-primary'));
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    await expect(within(drawer).getByLabelText(/Direct Port/i)).toBeVisible();
  },
}`,...w.parameters?.docs?.source}}},T.parameters={...T.parameters,docs:{...T.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: {
      ...POPULATED_SAVED,
      client_inbounds: [
        ...((POPULATED_SAVED.client_inbounds as unknown[]) ?? []),
        {
          tag: 'grpc-alt',
          label: 'gRPC Fallback',
          enabled: true,
          port: 2083,
          transport: 'grpc',
          grpc_service_name: 'waygate-grpc',
          security_mode: 'reality',
          reality_sni: 'grpc.example.com',
          behind_sni_mux: false,
        },
        {
          tag: 'legacy-ws',
          label: 'Maintenance',
          enabled: false,
          port: 2087,
          transport: 'ws',
          security_mode: 'none',
          none_listen_addr: '127.0.0.1',
          cdn_host: 'legacy.example.com',
          cdn_port: 443,
          behind_sni_mux: false,
        },
      ],
    },
    savedConfig: POPULATED_SAVED,
  },
}`,...T.parameters?.docs?.source}}},E.parameters={...E.parameters,docs:{...E.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const addBtn = canvas.getByTestId('xray-add-inbound-btn');
    await userEvent.click(addBtn);
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    const portInput = within(drawer).getByLabelText(/Listen Port/i) as HTMLInputElement;
    await expect(portInput.value).toBe('2083');
  },
}`,...E.parameters?.docs?.source}}},D.parameters={...D.parameters,docs:{...D.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-inbound-edit-vision-2443'));
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(within(drawer).getByLabelText(/Inbound Tag/i)).toBeDisabled();
    await userEvent.click(within(drawer).getByRole('switch', { name: /Inbound Enabled/i }));
    await expect(within(drawer).getByText(/de-direct-vision/)).toBeVisible();
  },
}`,...D.parameters?.docs?.source}}},O.parameters={...O.parameters,docs:{...O.parameters?.docs,source:{originalSource:`{
  globals: { locale: 'ru' },
  args: {
    initialConfig: PopulatedWithDraftAndBound.args?.initialConfig ?? POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
}`,...O.parameters?.docs?.source}}},k.parameters={...k.parameters,docs:{...k.parameters?.docs,source:{originalSource:`{
  args: {
    node: { ...MOCK_NODES[0]!, public_domain: 'edge.example.com', dns_provider_id: 2 },
    initialConfig: {
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
      direct_port: 8443,
      transit_port: 8444,
      security_mode: 'tls',
      tls_cert_source: 'managed_acme',
      tls_acme_challenge: 'dns01',
      tls_sni: 'edge.example.com',
    },
    savedConfig: EMPTY_CFG,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-inbound-edit-primary'));
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(within(drawer).getByRole('combobox', { name: /ACME Challenge/i })).toBeVisible();
    await expect(within(drawer).getByTestId('xray-inbound-tls-acme-zone-picker')).toBeVisible();
    await expect(within(drawer).getByText('Issued certificate domain: edge.example.com')).toBeVisible();
  },
}`,...k.parameters?.docs?.source}}},A.parameters={...A.parameters,docs:{...A.parameters?.docs,source:{originalSource:`{
  globals: { locale: 'ru' },
  args: ManagedAcmeTlsInteractive.args,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-inbound-edit-primary'));
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(within(drawer).getByTestId('xray-inbound-tls-acme-zone-picker')).toBeVisible();
    await expect(within(drawer).getByText('Выпускаемый домен сертификата: edge.example.com')).toBeVisible();
  },
}`,...A.parameters?.docs?.source}}},j.parameters={...j.parameters,docs:{...j.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: {
      ...EMPTY_CFG,
      primary_inbound_enabled: false,
    },
    savedConfig: {
      ...EMPTY_CFG,
      primary_inbound_enabled: false,
    },
    chains: [],
  },
}`,...j.parameters?.docs?.source}}}})))()}N();export{E as CreateDrawerInteractive,D as EditBoundDrawerInteractive,w as EditPrimaryDrawerInteractive,k as ManagedAcmeTlsInteractive,A as ManagedAcmeTlsRussianLocale,T as PopulatedWithDraftAndBound,C as PrimaryOnly,O as RussianLocale,j as ZeroInboundsExitOnly,M as __namedExportsOrder,b as default};