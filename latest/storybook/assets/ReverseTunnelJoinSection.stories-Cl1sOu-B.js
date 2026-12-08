import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./ReverseTunnelJoinSection-CX9zAfOF.js";var r,i,a,o,s,c,l,u,d;function f(){return(f=e((()=>{t(),r=`0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef`,i=`waygate-agent join --server tls://tunnel.example.com:9443 --token wgj_example_token_placeholder --ca-sha256 ${r} --name edge-eu-01`,a={title:`Modules/Nodes/ReverseTunnelJoinSection`,component:n,args:{tunnelEnabled:!0,loadingStatus:!1,nodeName:`edge-eu-01`,onNodeNameChange:()=>{},ttlMinutes:`15`,onTtlMinutesChange:()=>{},generated:null,remainingSec:0,isExpired:!1,copied:!1,error:null,isGenerating:!1,isRevoking:!1,onGenerate:()=>{},onRevoke:()=>{},onCopy:()=>{}}},o={},s={args:{generated:{id:1,token:`wgj_example_token_placeholder`,node_name:`edge-eu-01`,server_url:`tls://tunnel.example.com:9443`,ca_sha256:r,join_command:i,tunnel_enabled:!0,expires_at:`2026-12-05T13:00:00Z`,created_at:`2026-12-05T12:45:00Z`},remainingSec:874,isExpired:!1}},c={args:{...s.args,copied:!0}},l={args:{tunnelEnabled:!1}},u={args:{error:`internal mTLS CA is not initialized`}},d=[`ReadyToGenerate`,`GeneratedCommandActive`,`GeneratedCommandCopied`,`TunnelListenerDisabled`,`GenerationError`],o.parameters={...o.parameters,docs:{...o.parameters?.docs,source:{originalSource:`{}`,...o.parameters?.docs?.source}}},s.parameters={...s.parameters,docs:{...s.parameters?.docs,source:{originalSource:`{
  args: {
    generated: {
      id: 1,
      token: 'wgj_example_token_placeholder',
      node_name: 'edge-eu-01',
      server_url: 'tls://tunnel.example.com:9443',
      ca_sha256: SAMPLE_CA,
      join_command: SAMPLE_CMD,
      tunnel_enabled: true,
      expires_at: '2026-12-05T13:00:00Z',
      created_at: '2026-12-05T12:45:00Z',
    },
    remainingSec: 874,
    isExpired: false,
  },
}`,...s.parameters?.docs?.source}}},c.parameters={...c.parameters,docs:{...c.parameters?.docs,source:{originalSource:`{
  args: {
    ...GeneratedCommandActive.args,
    copied: true,
  },
}`,...c.parameters?.docs?.source}}},l.parameters={...l.parameters,docs:{...l.parameters?.docs,source:{originalSource:`{
  args: {
    tunnelEnabled: false,
  },
}`,...l.parameters?.docs?.source}}},u.parameters={...u.parameters,docs:{...u.parameters?.docs,source:{originalSource:`{
  args: {
    error: 'internal mTLS CA is not initialized',
  },
}`,...u.parameters?.docs?.source}}}})))()}f();export{s as GeneratedCommandActive,c as GeneratedCommandCopied,u as GenerationError,o as ReadyToGenerate,l as TunnelListenerDisabled,d as __namedExportsOrder,a as default};