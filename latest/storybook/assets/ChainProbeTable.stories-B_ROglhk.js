import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DQTeJVy2.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{c as o,r as s}from"./fixtures-qdgVO85N.js";import{a as c,n as l,t as u}from"./fixturesEntities-B2hYlZ-r.js";import{i as d,n as f,r as p,t as m}from"./ChainProbeSection-ClPLx2gA.js";var h,g,_,v,y,b,x,S,C,w,T,E,D,O,k;function A(){return(A=e((()=>{n(),i(),c(),o(),f(),d(),h=a(),t(),{fn:g}=__STORYBOOK_MODULE_TEST__,_=u[0],v=s[0],y=s[1]??s[0],b={chain_id:_.id,ok:!0,status:`ok`,payload_probe:!0,payload_bytes:65536,hops:[{hop_order:1,from_kind:`node`,to_kind:`node`,from_node_id:v.id,from_gateway_id:null,from_node_name:v.name,from_gateway_name:null,to_node_id:y.id,to_gateway_id:null,to_node_name:y.name,to_gateway_name:null,transit_family:`ipv4`,active_family:`ipv4`,target:`198.51.100.20:8444`,ok:!0,status:`ok`,rtt_ms:48,bytes_read:65536}]},x={chain_id:_.id,ok:!1,status:`failed`,payload_probe:!0,payload_bytes:65536,error:`payload transfer stalled after 16384/65536 bytes: context deadline exceeded`,hops:[{hop_order:1,from_kind:`node`,to_kind:`node`,from_node_id:v.id,from_gateway_id:null,from_node_name:v.name,from_gateway_name:null,to_node_id:y.id,to_gateway_id:null,to_node_name:y.name,to_gateway_name:null,transit_family:`ipv4`,target:`198.51.100.20:8444`,ok:!1,status:`failed`,rtt_ms:1004,failure_stage:`payload`,bytes_read:16384,payload_stall:!0,error:`payload transfer stalled after 16384/65536 bytes: context deadline exceeded`},{hop_order:2,from_kind:`node`,to_kind:`node`,from_node_id:y.id,from_gateway_id:null,from_node_name:y.name,from_gateway_name:null,to_node_id:v.id,to_gateway_id:null,to_node_name:v.name,to_gateway_name:null,transit_family:`ipv6`,target:`[2001:db8::10]:8444`,ok:!1,status:`failed`,rtt_ms:18,failure_stage:`handshake`,error:`tls: protocol version not supported`}]},S={chain_id:_.id,ok:!0,status:`degraded`,degraded:!0,payload_probe:!0,payload_bytes:65536,error:`primary ipv6 failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using fallback ipv4`,hops:[{hop_order:1,from_kind:`node`,to_kind:`node`,from_node_id:v.id,from_gateway_id:null,from_node_name:v.name,from_gateway_name:null,to_node_id:y.id,to_gateway_id:null,to_node_name:y.name,to_gateway_name:null,transit_family:`ipv6_prefer`,active_family:`ipv4`,target:`198.51.100.20:8444`,ok:!0,status:`degraded`,degraded:!0,rtt_ms:52,bytes_read:65536,primary_target:`[2001:db8::20]:8444`,primary_ok:!1,primary_failure_stage:`payload`,primary_bytes_read:16384,primary_payload_stall:!0,primary_error:`payload transfer stalled after 16384/65536 bytes: context deadline exceeded`,fallback_target:`198.51.100.20:8444`,fallback_ok:!0,fallback_rtt_ms:52,fallback_bytes_read:65536,error:`primary ipv6 failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using fallback ipv4`}]},C=r.meta({title:`Modules/Chains/ChainProbeTable`,component:p,parameters:{layout:`padded`},args:{chain:_,nodes:s,gateways:l,probeUrl:``,onProbeUrlChange:g(),payloadProbe:!0,onPayloadProbeChange:g()}}),w=C.story({args:{probeResult:b}}),T=C.story({args:{probeResult:x}}),E=C.story({args:{probeResult:S}}),D=C.story({args:{probeResult:x},globals:{locale:`ru`,viewport:{value:`mobile`,isRotated:!1}}}),O=C.story({args:{probeResult:null},render:e=>(0,h.jsx)(m,{chain:e.chain,nodes:e.nodes,gateways:e.gateways,probeResult:null,probeError:null,probeUrl:``,onProbeUrlChange:g(),payloadProbe:e.payloadProbe,onPayloadProbeChange:g()})}),k=[`PayloadProbePass`,`PayloadStallAndHandshakeFailure`,`PreferFailoverOnPayloadStall`,`PayloadProbeMobileRu`,`CollapsedWithPayloadToggle`],w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    probeResult: PAYLOAD_PASS,
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    probeResult: PAYLOAD_STALL_AND_HANDSHAKE,
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    probeResult: PREFER_DEGRADED_ON_STALL,
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    probeResult: PAYLOAD_STALL_AND_HANDSHAKE,
  },
  globals: {
    locale: 'ru',
    viewport: { value: 'mobile', isRotated: false },
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    probeResult: null,
  },
  render: (args) => (
    <ChainProbeSection
      chain={args.chain}
      nodes={args.nodes}
      gateways={args.gateways}
      probeResult={null}
      probeError={null}
      probeUrl=""
      onProbeUrlChange={fn()}
      payloadProbe={args.payloadProbe}
      onPayloadProbeChange={fn()}
    />
  ),
})`,...O.input.parameters?.docs?.source}}}})))()}A();export{O as CollapsedWithPayloadToggle,D as PayloadProbeMobileRu,w as PayloadProbePass,T as PayloadStallAndHandshakeFailure,E as PreferFailoverOnPayloadStall,k as __namedExportsOrder};