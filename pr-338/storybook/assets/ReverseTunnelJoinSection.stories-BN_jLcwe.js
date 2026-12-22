import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./ReverseTunnelJoinSection-CCaM8CnS.js";var r,i,a,o,s,c,l,u,d,f,p;function m(){return(m=e((()=>{t(),r=`0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef`,i=`curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_example_token_placeholder' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '${r}' --name 'edge-eu-01'`,a=`WAYGATE_JOIN_TOKEN='wgj_example_token_placeholder' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '${r}' --name 'edge-eu-01'`,o={title:`Modules/Nodes/ReverseTunnelJoinSection`,component:n,args:{tunnelEnabled:!0,loadingStatus:!1,nodeName:`edge-eu-01`,onNodeNameChange:()=>{},ttlMinutes:`15`,onTtlMinutesChange:()=>{},generated:null,remainingSec:0,isExpired:!1,copied:!1,error:null,isGenerating:!1,isRevoking:!1,onGenerate:()=>{},onRevoke:()=>{},onCopy:()=>{}}},s={},c={args:{generated:{id:1,token:`wgj_example_token_placeholder`,node_name:`edge-eu-01`,server_url:`tls://tunnel.example.com:9443`,ca_sha256:r,join_command:i,manual_join_command:a,tunnel_enabled:!0,expires_at:`2026-12-05T13:00:00Z`,created_at:`2026-12-05T12:45:00Z`},remainingSec:874,isExpired:!1}},l={args:{...c.args,appliedPresetTags:[`Label: FI Edge`,`Domain: edge-fi-05.example.com`,`VM: hetzner-de (edge-fi-05-vm)`,`DNS: edge-fi-05.example.com`]}},u={args:{...c.args,copied:!0}},d={args:{tunnelEnabled:!1}},f={args:{error:`internal mTLS CA is not initialized`}},p=[`ReadyToGenerate`,`GeneratedCommandActive`,`GeneratedWithAppliedPresets`,`GeneratedCommandCopied`,`TunnelListenerDisabled`,`GenerationError`],s.parameters={...s.parameters,docs:{...s.parameters?.docs,source:{originalSource:`{}`,...s.parameters?.docs?.source}}},c.parameters={...c.parameters,docs:{...c.parameters?.docs,source:{originalSource:`{
  args: {
    generated: {
      id: 1,
      token: 'wgj_example_token_placeholder',
      node_name: 'edge-eu-01',
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: SAMPLE_CA,
      join_command: SAMPLE_CMD,
      manual_join_command: SAMPLE_MANUAL_CMD,
      tunnel_enabled: true,
      expires_at: '2026-12-05T13:00:00Z',
      created_at: '2026-12-05T12:45:00Z',
    },
    remainingSec: 874,
    isExpired: false,
  },
}`,...c.parameters?.docs?.source}}},l.parameters={...l.parameters,docs:{...l.parameters?.docs,source:{originalSource:`{
  args: {
    ...GeneratedCommandActive.args,
    appliedPresetTags: [
      'Label: FI Edge',
      'Domain: edge-fi-05.example.com',
      'VM: hetzner-de (edge-fi-05-vm)',
      'DNS: edge-fi-05.example.com',
    ],
  },
}`,...l.parameters?.docs?.source}}},u.parameters={...u.parameters,docs:{...u.parameters?.docs,source:{originalSource:`{
  args: {
    ...GeneratedCommandActive.args,
    copied: true,
  },
}`,...u.parameters?.docs?.source}}},d.parameters={...d.parameters,docs:{...d.parameters?.docs,source:{originalSource:`{
  args: {
    tunnelEnabled: false,
  },
}`,...d.parameters?.docs?.source}}},f.parameters={...f.parameters,docs:{...f.parameters?.docs,source:{originalSource:`{
  args: {
    error: 'internal mTLS CA is not initialized',
  },
}`,...f.parameters?.docs?.source}}}})))()}m();export{c as GeneratedCommandActive,u as GeneratedCommandCopied,l as GeneratedWithAppliedPresets,f as GenerationError,s as ReadyToGenerate,d as TunnelListenerDisabled,p as __namedExportsOrder,o as default};