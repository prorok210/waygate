import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DQTeJVy2.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{c as o,r as s}from"./fixtures-qdgVO85N.js";import{a as c,n as l}from"./fixturesEntities-B2hYlZ-r.js";import{d as u,n as d,p as f,t as p}from"./ChainCanvas-rdt7Tm2f.js";import{f as m,p as h}from"./probeStates-DaJL7vJf.js";function g(e,t=x,n={}){let r={name:`sb-to-xray-cross-core`,label:`sing-box → Xray`,entryPort:0,clientInboundTag:``,egressMode:`direct`,gatewayId:null,enabled:!0,hops:[{clientKey:`h0`,kind:`node`,nodeId:b.id,gatewayId:null,transitFamily:`ipv4`,transitInboundTag:``,transitUuid:``},{clientKey:`h1`,kind:`node`,nodeId:t.id,gatewayId:null,transitFamily:`ipv4`,transitInboundTag:e,transitUuid:``}]},i=m(r,{nodes:C,gateways:l,editingChainId:null});return(0,_.jsx)(u,{children:(0,_.jsx)(p,{draft:r,analysis:i,nodes:C,gateways:l,defaultContainerWidth:1040,draggingHopIdx:null,isDragging:!1,dropSlot:null,dropCardIdx:null,creatingTransitNodeId:n.creatingTransitNodeId??null,onAddHop:y(),onHopChange:y(),onMoveLeft:y(),onMoveRight:y(),onRemoveHop:y(),onCreateCompatibleTransit:n.onCreateCompatibleTransit})})}var _,v,y,b,x,S,C,w,T,E,D,O,k,A,j,M;function N(){return(N=e((()=>{n(),f(),i(),c(),o(),h(),d(),_=a(),t(),{expect:v,fn:y}=__STORYBOOK_MODULE_TEST__,b={...s[0],id:401,name:`sb-entry-eu`,core_type:`singbox`,public_ipv4:`198.51.100.41`,public_ipv6:`2001:db8::41`,wg_ip:`10.250.0.41`,transit_port:8444,transit_transport:`vision`,core_config:{transit_port:8444,transit_transport:`vision`},transit_inbounds:void 0},x={...s[0],id:402,name:`xray-exit-us`,core_type:`xray`,public_ipv4:`198.51.100.42`,public_ipv6:`2001:db8::42`,wg_ip:`10.250.0.42`,transit_port:8444,transit_transport:`xhttp`,core_config:{transit_port:8444,transit_transport:`xhttp`},transit_inbounds:[{tag:``,is_default:!0,enabled:!0,protocol:`vless`,network:`tcp`,transport:`xhttp`,security_mode:`reality`,listen_port:8444,listen_scope:`public`,published_port:8444,sni:`exit.example.com`,wire_tag_prefix:`transit`},{tag:`sb-vision-8445`,label:`sing-box Vision`,is_default:!1,enabled:!0,protocol:`vless`,network:`tcp`,transport:`vision`,security_mode:`reality`,listen_port:8445,listen_scope:`public`,published_port:8445,sni:`vision.example.com`,wire_tag_prefix:`transit-sb-vision-8445`}]},S={...s[0],id:403,name:`xray-exit-xhttp-only`,core_type:`xray`,public_ipv4:`198.51.100.43`,public_ipv6:`2001:db8::43`,wg_ip:`10.250.0.43`,transit_port:8444,transit_transport:`xhttp`,core_config:{transit_port:8444,transit_transport:`xhttp`},transit_inbounds:void 0},C=[b,x,S],w=r.meta({title:`Chains/ChainCanvasTransitInbound`,component:p,render:()=>g(`sb-vision-8445`)}),T=w.story({render:()=>g(`sb-vision-8445`),play:async({canvas:e})=>{await v(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible(),await v(e.getByText(/Routing graph valid/i)).toBeVisible()}}),E=w.story({render:()=>g(``),play:async({canvas:e})=>{await v(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible(),await v(e.getByTestId(`hop-transit-inbound-auto-resolved-1`)).toHaveTextContent(/sb-vision-8445/),await v(e.getByText(/Routing graph valid/i)).toBeVisible()}}),D=w.story({render:()=>g(``,S,{onCreateCompatibleTransit:y()}),play:async({canvas:e})=>{await v(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible(),await v(e.getByTestId(`hop-create-compatible-transit-1`)).toBeVisible();let t=e.getAllByRole(`alert`);await v(t.some(e=>/xhttp/i.test(e.textContent??``))).toBe(!0)}}),O=w.story({render:()=>g(``,S,{onCreateCompatibleTransit:y(),creatingTransitNodeId:S.id}),play:async({canvas:e})=>{await v(e.getByTestId(`hop-create-compatible-transit-1`)).toBeDisabled()}}),k=w.story({render:()=>g(`removed-tag`),play:async({canvas:e})=>{await v(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible();let t=e.getAllByRole(`alert`);await v(t.some(e=>/removed-tag/i.test(e.textContent??``))).toBe(!0)}}),A=w.story({globals:{locale:`ru`},render:()=>g(``),play:async({canvas:e})=>{await v(e.getByTestId(`hop-transit-inbound-1`)).toBeVisible(),await v(e.getByTestId(`hop-transit-inbound-auto-resolved-1`)).toBeVisible()}}),j=w.story({globals:{locale:`ru`},render:()=>g(``,S,{onCreateCompatibleTransit:y()}),play:async({canvas:e})=>{await v(e.getByTestId(`hop-create-compatible-transit-1`)).toBeVisible()}}),M=[`CompatibleNamedTransit`,`AutoModeResolvedCompatible`,`NoCompatibleTransitCreateAction`,`CreatingCompatibleTransitLoading`,`MissingTagError`,`RussianLocale`,`RussianLocaleCreateAction`],T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCrossCore('sb-vision-8445'),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByText(/Routing graph valid/i)).toBeVisible();
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCrossCore(''),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-transit-inbound-auto-resolved-1')).toHaveTextContent(
      /sb-vision-8445/,
    );
    await expect(canvas.getByText(/Routing graph valid/i)).toBeVisible();
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () =>
    renderCrossCore('', XRAY_EXIT_XHTTP_ONLY, {
      onCreateCompatibleTransit: fn(),
      creatingTransitNodeId: XRAY_EXIT_XHTTP_ONLY.id,
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-create-compatible-transit-1')).toBeDisabled();
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => renderCrossCore('removed-tag'),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    const alerts = canvas.getAllByRole('alert');
    await expect(alerts.some((el) => /removed-tag/i.test(el.textContent ?? ''))).toBe(true);
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => renderCrossCore(''),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-transit-inbound-auto-resolved-1')).toBeVisible();
  },
})`,...A.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () =>
    renderCrossCore('', XRAY_EXIT_XHTTP_ONLY, {
      onCreateCompatibleTransit: fn(),
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-create-compatible-transit-1')).toBeVisible();
  },
})`,...j.input.parameters?.docs?.source}}}})))()}N();export{E as AutoModeResolvedCompatible,T as CompatibleNamedTransit,O as CreatingCompatibleTransitLoading,k as MissingTagError,D as NoCompatibleTransitCreateAction,A as RussianLocale,j as RussianLocaleCreateAction,M as __namedExportsOrder};