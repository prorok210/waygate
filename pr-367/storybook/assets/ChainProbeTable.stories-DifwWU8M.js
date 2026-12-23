import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-zHAAtY3y.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{a as o,d as s}from"./fixtures-sw2h_U4N.js";import{n as c,r as l,s as u}from"./fixturesEntities-CB7tmBz9.js";import{i as d,n as f,r as p,t as m}from"./ChainProbeSection-Ykp6MOZm.js";var h,g,_,v,y,b,x,S,C,w,T,E,D,O,k,A,j;function M(){return(M=e((()=>{n(),i(),u(),s(),f(),d(),h=a(),t(),{fn:g}=__STORYBOOK_MODULE_TEST__,_=c[0],v=o[0],y=o[1]??o[0],b={chain_id:_.id,ok:!0,status:`ok`,payload_probe:!0,payload_bytes:65536,hops:[{hop_order:1,from_kind:`node`,to_kind:`node`,from_node_id:v.id,from_gateway_id:null,from_node_name:v.name,from_gateway_name:null,to_node_id:y.id,to_gateway_id:null,to_node_name:y.name,to_gateway_name:null,transit_family:`ipv4`,active_family:`ipv4`,target:`198.51.100.20:8444`,ok:!0,status:`ok`,rtt_ms:48,bytes_read:65536}]},x={chain_id:_.id,ok:!1,status:`failed`,payload_probe:!0,payload_bytes:65536,error:`payload transfer stalled after 16384/65536 bytes: context deadline exceeded`,hops:[{hop_order:1,from_kind:`node`,to_kind:`node`,from_node_id:v.id,from_gateway_id:null,from_node_name:v.name,from_gateway_name:null,to_node_id:y.id,to_gateway_id:null,to_node_name:y.name,to_gateway_name:null,transit_family:`ipv4`,target:`198.51.100.20:8444`,ok:!1,status:`failed`,rtt_ms:1004,failure_stage:`payload`,bytes_read:16384,payload_stall:!0,error:`payload transfer stalled after 16384/65536 bytes: context deadline exceeded`},{hop_order:2,from_kind:`node`,to_kind:`node`,from_node_id:y.id,from_gateway_id:null,from_node_name:y.name,from_gateway_name:null,to_node_id:v.id,to_gateway_id:null,to_node_name:v.name,to_gateway_name:null,transit_family:`ipv6`,target:`[2001:db8::10]:8444`,ok:!1,status:`failed`,rtt_ms:18,failure_stage:`handshake`,error:`tls: protocol version not supported`}]},S={chain_id:_.id,ok:!0,status:`degraded`,degraded:!0,payload_probe:!0,payload_bytes:65536,error:`primary ipv6 failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using fallback ipv4`,hops:[{hop_order:1,from_kind:`node`,to_kind:`node`,from_node_id:v.id,from_gateway_id:null,from_node_name:v.name,from_gateway_name:null,to_node_id:y.id,to_gateway_id:null,to_node_name:y.name,to_gateway_name:null,transit_family:`ipv6_prefer`,active_family:`ipv4`,target:`198.51.100.20:8444`,ok:!0,status:`degraded`,degraded:!0,rtt_ms:52,bytes_read:65536,primary_target:`[2001:db8::20]:8444`,primary_ok:!1,primary_failure_stage:`payload`,primary_bytes_read:16384,primary_payload_stall:!0,primary_error:`payload transfer stalled after 16384/65536 bytes: context deadline exceeded`,fallback_target:`198.51.100.20:8444`,fallback_ok:!0,fallback_rtt_ms:52,fallback_bytes_read:65536,error:`primary ipv6 failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using fallback ipv4`}]},C={chain_id:_.id,ok:!0,status:`degraded`,degraded:!0,payload_probe:!0,payload_bytes:65536,error:`primary transit failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using backup transit ws-cdn`,hops:[{hop_order:1,from_kind:`node`,to_kind:`node`,from_node_id:v.id,from_gateway_id:null,from_node_name:v.name,from_gateway_name:null,to_node_id:y.id,to_gateway_id:null,to_node_name:y.name,to_gateway_name:null,transit_family:`ipv4`,active_family:`ipv4`,transit_inbound_tag:``,fallback_transit_inbound_tag:`ws-cdn`,active_transit_inbound_tag:`ws-cdn`,target:`cdn.example.com:443`,ok:!0,status:`degraded`,degraded:!0,rtt_ms:41,bytes_read:65536,primary_target:`198.51.100.20:8444`,primary_ok:!1,primary_failure_stage:`payload`,primary_bytes_read:16384,primary_payload_stall:!0,primary_error:`payload transfer stalled after 16384/65536 bytes: context deadline exceeded`,fallback_target:`cdn.example.com:443`,fallback_ok:!0,fallback_rtt_ms:41,fallback_bytes_read:65536,error:`primary transit failed (payload transfer stalled after 16384/65536 bytes: context deadline exceeded); using backup transit ws-cdn`}]},w=r.meta({title:`Modules/Chains/ChainProbeTable`,component:p,parameters:{layout:`padded`},args:{chain:_,nodes:o,gateways:l,probeUrl:``,onProbeUrlChange:g(),payloadProbe:!0,onPayloadProbeChange:g()}}),T=w.story({args:{probeResult:b}}),E=w.story({args:{probeResult:x}}),D=w.story({args:{probeResult:S}}),O=w.story({args:{probeResult:C}}),k=w.story({args:{probeResult:x},globals:{locale:`ru`,viewport:{value:`mobile`,isRotated:!1}}}),A=w.story({args:{probeResult:null},render:e=>(0,h.jsx)(m,{chain:e.chain,nodes:e.nodes,gateways:e.gateways,probeResult:null,probeError:null,probeUrl:``,onProbeUrlChange:g(),payloadProbe:e.payloadProbe,onPayloadProbeChange:g()})}),j=[`PayloadProbePass`,`PayloadStallAndHandshakeFailure`,`PreferFailoverOnPayloadStall`,`BackupTransitFailoverOnPayloadStall`,`PayloadProbeMobileRu`,`CollapsedWithPayloadToggle`],T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    probeResult: PAYLOAD_PASS,
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    probeResult: PAYLOAD_STALL_AND_HANDSHAKE,
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    probeResult: PREFER_DEGRADED_ON_STALL,
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    probeResult: BACKUP_TRANSIT_DEGRADED_ON_STALL,
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    probeResult: PAYLOAD_STALL_AND_HANDSHAKE,
  },
  globals: {
    locale: 'ru',
    viewport: { value: 'mobile', isRotated: false },
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...A.input.parameters?.docs?.source}}}})))()}M();export{O as BackupTransitFailoverOnPayloadStall,A as CollapsedWithPayloadToggle,k as PayloadProbeMobileRu,T as PayloadProbePass,E as PayloadStallAndHandshakeFailure,D as PreferFailoverOnPayloadStall,j as __namedExportsOrder};