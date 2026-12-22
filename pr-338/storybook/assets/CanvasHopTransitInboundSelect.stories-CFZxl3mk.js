import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BxyNnilM.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{c as o,r as s}from"./fixtures-CIl3XDD7.js";import{a as c,n as l}from"./fixturesEntities-BWABlNUK.js";import{f as u,n as d,t as f,u as p}from"./ChainCanvas-BfRAGnEo.js";import{f as m,p as h}from"./probeStates-D7G6WGRl.js";function g(e,t=S,n={}){let r={name:`sb-to-xray-cross-core`,label:`sing-box → Xray`,entryPort:0,clientInboundTag:``,egressMode:`direct`,gatewayId:null,enabled:!0,hops:[{clientKey:`h0`,kind:`node`,nodeId:x.id,gatewayId:null,transitFamily:`ipv4`,transitInboundTag:``,fallbackTransitInboundTag:``,transitUuid:``},{clientKey:`h1`,kind:`node`,nodeId:t.id,gatewayId:null,transitFamily:`ipv4`,transitInboundTag:e,fallbackTransitInboundTag:n.fallbackTransitInboundTag??``,transitUuid:``}]},i=m(r,{nodes:T,gateways:l,editingChainId:null});return(0,v.jsx)(p,{children:(0,v.jsx)(f,{draft:r,analysis:i,nodes:T,gateways:l,defaultContainerWidth:1040,draggingHopIdx:null,isDragging:!1,dropSlot:null,dropCardIdx:null,creatingTransitNodeId:n.creatingTransitNodeId??null,onAddHop:b(),onHopChange:b(),onMoveLeft:b(),onMoveRight:b(),onRemoveHop:b(),onCreateCompatibleTransit:n.onCreateCompatibleTransit})})}function _(e,t,n){let r=[e,t],i={name:`anytls-edge-story`,label:`AnyTLS edge`,entryPort:0,clientInboundTag:``,egressMode:`direct`,gatewayId:null,enabled:!0,hops:[{clientKey:`h0`,kind:`node`,nodeId:e.id,gatewayId:null,transitFamily:`ipv4`,transitInboundTag:``,fallbackTransitInboundTag:``,transitUuid:``},{clientKey:`h1`,kind:`node`,nodeId:t.id,gatewayId:null,transitFamily:`ipv4`,transitInboundTag:n,fallbackTransitInboundTag:``,transitUuid:``}]},a=m(i,{nodes:r,gateways:l,editingChainId:null});return(0,v.jsx)(p,{children:(0,v.jsx)(f,{draft:i,analysis:a,nodes:r,gateways:l,defaultContainerWidth:1040,draggingHopIdx:null,isDragging:!1,dropSlot:null,dropCardIdx:null,creatingTransitNodeId:null,onAddHop:b(),onHopChange:b(),onMoveLeft:b(),onMoveRight:b(),onRemoveHop:b()})})}var v,y,b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L,R,z,B;function V(){return(V=e((()=>{n(),u(),i(),c(),o(),h(),d(),v=a(),t(),{expect:y,fn:b}=__STORYBOOK_MODULE_TEST__,x={...s[0],id:401,name:`sb-entry-eu`,core_type:`singbox`,public_ipv4:`198.51.100.41`,public_ipv6:`2001:db8::41`,wg_ip:`10.250.0.41`,transit_port:8444,transit_transport:`vision`,core_config:{transit_port:8444,transit_transport:`vision`},transit_inbounds:void 0},S={...s[0],id:402,name:`xray-exit-us`,core_type:`xray`,public_ipv4:`198.51.100.42`,public_ipv6:`2001:db8::42`,wg_ip:`10.250.0.42`,transit_port:8444,transit_transport:`xhttp`,core_config:{transit_port:8444,transit_transport:`xhttp`},transit_inbounds:[{tag:``,is_default:!0,enabled:!0,protocol:`vless`,network:`tcp`,transport:`xhttp`,security_mode:`reality`,listen_port:8444,listen_scope:`public`,published_port:8444,sni:`exit.example.com`,wire_tag_prefix:`transit`},{tag:`sb-vision-8445`,label:`sing-box Vision`,is_default:!1,enabled:!0,protocol:`vless`,network:`tcp`,transport:`vision`,security_mode:`reality`,listen_port:8445,listen_scope:`public`,published_port:8445,sni:`vision.example.com`,wire_tag_prefix:`transit-sb-vision-8445`}]},C={...S,id:404,name:`xray-exit-backup-us`,transit_inbounds:[...S.transit_inbounds,{tag:`sb-grpc-8446`,label:`sing-box gRPC`,is_default:!1,enabled:!0,protocol:`vless`,network:`tcp`,transport:`grpc`,security_mode:`reality`,listen_port:8446,listen_scope:`public`,published_port:8446,sni:`grpc.example.com`,wire_tag_prefix:`transit-sb-grpc-8446`}]},w={...s[0],id:403,name:`xray-exit-xhttp-only`,core_type:`xray`,public_ipv4:`198.51.100.43`,public_ipv6:`2001:db8::43`,wg_ip:`10.250.0.43`,transit_port:8444,transit_transport:`xhttp`,core_config:{transit_port:8444,transit_transport:`xhttp`},transit_inbounds:void 0},T=[x,S,C,w],E=r.meta({title:`Chains/ChainCanvasTransitInbound`,component:f,render:()=>g(`sb-vision-8445`)}),D=E.story({render:()=>g(`sb-vision-8445`),play:async({canvas:e})=>{await y(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible(),await y(e.getByText(/Routing graph valid/i)).toBeVisible()}}),O=E.story({render:()=>g(``),play:async({canvas:e})=>{await y(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible(),await y(e.getByTestId(`hop-transit-inbound-auto-resolved-1`)).toHaveTextContent(/sb-vision-8445/),await y(e.getByText(/Routing graph valid/i)).toBeVisible()}}),k=E.story({render:()=>g(``,w,{onCreateCompatibleTransit:b()}),play:async({canvas:e})=>{await y(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible(),await y(e.getByTestId(`hop-create-compatible-transit-1`)).toBeVisible();let t=e.getAllByRole(`alert`);await y(t.some(e=>/xhttp/i.test(e.textContent??``))).toBe(!0)}}),A=E.story({render:()=>g(``,w,{onCreateCompatibleTransit:b(),creatingTransitNodeId:w.id}),play:async({canvas:e})=>{await y(e.getByTestId(`hop-create-compatible-transit-1`)).toBeDisabled()}}),j=E.story({render:()=>g(`removed-tag`),play:async({canvas:e})=>{await y(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible();let t=e.getAllByRole(`alert`);await y(t.some(e=>/removed-tag/i.test(e.textContent??``))).toBe(!0)}}),M=E.story({globals:{locale:`ru`},render:()=>g(``),play:async({canvas:e})=>{await y(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible(),await y(e.getByTestId(`hop-transit-inbound-auto-resolved-1`)).toBeVisible()}}),N=E.story({globals:{locale:`ru`},render:()=>g(``,w,{onCreateCompatibleTransit:b()}),play:async({canvas:e})=>{await y(e.getByTestId(`hop-create-compatible-transit-1`)).toBeVisible()}}),P=E.story({render:()=>g(`sb-grpc-8446`,C,{fallbackTransitInboundTag:`sb-vision-8445`}),play:async({canvas:e})=>{await y(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible(),await y(e.getByTestId(`hop-fallback-transit-inbound-1`)).toBeVisible(),await y(e.getByTestId(`hop-fallback-transit-inbound-1`)).toHaveTextContent(/sb-vision-8445/),await y(e.getByText(/Routing graph valid/i)).toBeVisible()}}),F=E.story({render:()=>g(`sb-grpc-8446`,C,{fallbackTransitInboundTag:`removed-backup`}),play:async({canvas:e})=>{await y(e.getByTestId(`hop-fallback-transit-inbound-1`)).toBeVisible();let t=e.getAllByRole(`alert`);await y(t.some(e=>/removed-backup/i.test(e.textContent??``))).toBe(!0)}}),I=E.story({globals:{locale:`ru`},render:()=>g(``,C,{fallbackTransitInboundTag:`sb-vision-8445`}),play:async({canvas:e})=>{await y(e.getByTestId(`hop-fallback-transit-inbound-1`)).toBeVisible(),await y(e.getByTestId(`hop-fallback-transit-inbound-1`)).toHaveTextContent(/sb-vision-8445/)}}),L={...x,id:405,name:`sb-exit-anytls`,public_ipv4:`198.51.100.45`,transit_inbounds:[{tag:``,is_default:!0,enabled:!0,protocol:`vless`,network:`tcp`,transport:`vision`,security_mode:`reality`,listen_port:8444,listen_scope:`public`,published_port:8444,wire_tag_prefix:`transit`},{tag:`anytls-8445`,label:`AnyTLS TLS`,is_default:!1,enabled:!0,protocol:`anytls`,network:`tcp`,transport:`anytls`,security_mode:`tls`,listen_port:8445,listen_scope:`public`,published_port:8445,sni:`anytls.example.com`,wire_tag_prefix:`transit-anytls-8445`}]},R=E.story({render:()=>_(x,L,`anytls-8445`),play:async({canvas:e})=>{await y(e.getByTestId(`hop-transit-inbound-1`)).toHaveTextContent(/anytls-8445/),await y(e.getByText(/Routing graph valid/i)).toBeVisible()}}),z=E.story({render:()=>_(w,L,`anytls-8445`),play:async({canvas:e})=>{let t=e.getAllByRole(`alert`);await y(t.some(e=>/anytls/i.test(e.textContent??``))).toBe(!0)}}),B=[`CompatibleNamedTransit`,`AutoModeResolvedCompatible`,`NoCompatibleTransitCreateAction`,`CreatingCompatibleTransitLoading`,`MissingTagError`,`RussianLocale`,`RussianLocaleCreateAction`,`BackupTransitSelected`,`BackupTransitMissingError`,`BackupTransitRussianLocale`,`SingboxToSingboxAnytls`,`XrayToSingboxAnytlsRejected`],D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCrossCore('sb-vision-8445'),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByText(/Routing graph valid/i)).toBeVisible();
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCrossCore(''),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-transit-inbound-auto-resolved-1')).toHaveTextContent(
      /sb-vision-8445/,
    );
    await expect(canvas.getByText(/Routing graph valid/i)).toBeVisible();
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () =>
    renderCrossCore('', XRAY_EXIT_XHTTP_ONLY, {
      onCreateCompatibleTransit: fn(),
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-create-compatible-transit-1')).toBeVisible();
    const alerts = canvas.getAllByRole('alert');
    await expect(alerts.some((el) => /xhttp/i.test(el.textContent ?? ''))).toBe(true);
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () =>
    renderCrossCore('', XRAY_EXIT_XHTTP_ONLY, {
      onCreateCompatibleTransit: fn(),
      creatingTransitNodeId: XRAY_EXIT_XHTTP_ONLY.id,
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-create-compatible-transit-1')).toBeDisabled();
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCrossCore('removed-tag'),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    const alerts = canvas.getAllByRole('alert');
    await expect(alerts.some((el) => /removed-tag/i.test(el.textContent ?? ''))).toBe(true);
  },
})`,...j.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => renderCrossCore(''),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-transit-inbound-auto-resolved-1')).toBeVisible();
  },
})`,...M.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () =>
    renderCrossCore('', XRAY_EXIT_XHTTP_ONLY, {
      onCreateCompatibleTransit: fn(),
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-create-compatible-transit-1')).toBeVisible();
  },
})`,...N.input.parameters?.docs?.source}}},P.input.parameters={...P.input.parameters,docs:{...P.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () =>
    renderCrossCore('sb-grpc-8446', XRAY_EXIT_WITH_BACKUP, {
      fallbackTransitInboundTag: 'sb-vision-8445',
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-fallback-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-fallback-transit-inbound-1')).toHaveTextContent(/sb-vision-8445/);
    await expect(canvas.getByText(/Routing graph valid/i)).toBeVisible();
  },
})`,...P.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () =>
    renderCrossCore('sb-grpc-8446', XRAY_EXIT_WITH_BACKUP, {
      fallbackTransitInboundTag: 'removed-backup',
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-fallback-transit-inbound-1')).toBeVisible();
    const alerts = canvas.getAllByRole('alert');
    await expect(alerts.some((el) => /removed-backup/i.test(el.textContent ?? ''))).toBe(true);
  },
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () =>
    renderCrossCore('', XRAY_EXIT_WITH_BACKUP, {
      fallbackTransitInboundTag: 'sb-vision-8445',
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-fallback-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-fallback-transit-inbound-1')).toHaveTextContent(/sb-vision-8445/);
  },
})`,...I.input.parameters?.docs?.source}}},R.input.parameters={...R.input.parameters,docs:{...R.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderEdge(SB_ENTRY, SB_EXIT_ANYTLS, 'anytls-8445'),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toHaveTextContent(/anytls-8445/);
    await expect(canvas.getByText(/Routing graph valid/i)).toBeVisible();
  },
})`,...R.input.parameters?.docs?.source}}},z.input.parameters={...z.input.parameters,docs:{...z.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderEdge(XRAY_EXIT_XHTTP_ONLY, SB_EXIT_ANYTLS, 'anytls-8445'),
  play: async ({ canvas }) => {
    const alerts = canvas.getAllByRole('alert');
    await expect(alerts.some((el) => /anytls/i.test(el.textContent ?? ''))).toBe(true);
  },
})`,...z.input.parameters?.docs?.source}}}})))()}V();export{O as AutoModeResolvedCompatible,F as BackupTransitMissingError,I as BackupTransitRussianLocale,P as BackupTransitSelected,D as CompatibleNamedTransit,A as CreatingCompatibleTransitLoading,j as MissingTagError,k as NoCompatibleTransitCreateAction,M as RussianLocale,N as RussianLocaleCreateAction,R as SingboxToSingboxAnytls,z as XrayToSingboxAnytlsRejected,B as __namedExportsOrder};