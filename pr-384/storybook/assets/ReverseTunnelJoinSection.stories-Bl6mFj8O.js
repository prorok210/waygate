import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{t}from"./jsx-runtime-DclU3Yl9.js";import{gt as n,t as r}from"./ui-BwoGziWM.js";import{Ii as i,M as a,U as o,ds as s,j as c,m as l,t as u}from"./i18n-DjjxhRng.js";import{n as d,t as f}from"./JoinCommandBox-B7O98wxF.js";function p({tunnelEnabled:e,loadingStatus:t,nodeName:r,onNodeNameChange:u,ttlMinutes:d,onTtlMinutesChange:p,appliedPresetTags:h=[],hideActions:g=!1,generated:_,remainingSec:v,isExpired:y,copied:b,error:x,isGenerating:S,isRevoking:C,onGenerate:w,onRevoke:T,onCopy:E}){let{t:D}=l(),O=[{value:`15`,label:D(`nodes.addDrawer.reverseTtl15m`)},{value:`60`,label:D(`nodes.addDrawer.reverseTtl1h`)},{value:`360`,label:D(`nodes.addDrawer.reverseTtl6h`)},{value:`1440`,label:D(`nodes.addDrawer.reverseTtl24h`)}];return(0,m.jsxs)(`div`,{"data-testid":`reverse-tunnel-join-section`,className:`flex flex-col gap-4`,children:[(0,m.jsx)(`p`,{className:`text-[0.8125rem] leading-relaxed text-fg-secondary`,children:D(`nodes.addDrawer.reverseIntro`)}),!t&&!e?(0,m.jsx)(o,{severity:`warning`,title:D(`nodes.addDrawer.reverseDisabledTitle`),message:D(`nodes.addDrawer.reverseDisabledBody`)}):null,x?(0,m.jsx)(o,{severity:`error`,message:x}):null,(0,m.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,m.jsx)(c,{id:`reverse-join-node-name`,label:D(`nodes.addDrawer.reverseNodeNameLabel`),optional:!0,optionalLabel:D(`common.optional`),helperText:D(`nodes.addDrawer.reverseNodeNameHelper`),children:(0,m.jsx)(a,{id:`reverse-join-node-name`,placeholder:`edge-eu-01`,monospace:!0,value:r,disabled:!t&&!e||S,onChange:e=>u(e.target.value)})}),(0,m.jsx)(c,{id:`reverse-join-ttl`,label:D(`nodes.addDrawer.reverseTtlLabel`),children:(0,m.jsx)(n,{id:`reverse-join-ttl`,value:d,options:O,disabled:!t&&!e||S,onValueChange:p})})]}),_?(0,m.jsx)(f,{generated:_,appliedPresetTags:h,remainingSec:v,isExpired:y,copied:b,variant:`inline`,onCopy:E}):null,g?null:(0,m.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,m.jsx)(i,{type:`button`,variant:`primary`,size:`md`,"data-testid":`generate-join-command-btn`,leftIcon:(0,m.jsx)(s,{size:15}),loading:S,disabled:!e,onClick:w,children:D(S?`nodes.addDrawer.reverseGenerating`:_?`nodes.addDrawer.reverseRegenerateBtn`:`nodes.addDrawer.reverseGenerateBtn`)}),_?(0,m.jsx)(i,{type:`button`,variant:`danger-outline`,size:`md`,"data-testid":`revoke-join-token-btn`,loading:C,onClick:T,children:D(`nodes.addDrawer.reverseRevokeBtn`)}):null]})]})}var m;function h(){return(h=e((()=>{r(),u(),d(),m=t()})))()}var g,_,v,y,b,x,S,C,w,T,E;function D(){return(D=e((()=>{h(),g=`0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef`,_=`curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_example_token_placeholder' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '${g}' --name 'edge-eu-01'`,v=`WAYGATE_JOIN_TOKEN='wgj_example_token_placeholder' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '${g}' --name 'edge-eu-01'`,y={title:`Modules/Nodes/ReverseTunnelJoinSection`,component:p,args:{tunnelEnabled:!0,loadingStatus:!1,nodeName:`edge-eu-01`,onNodeNameChange:()=>{},ttlMinutes:`15`,onTtlMinutesChange:()=>{},generated:null,remainingSec:0,isExpired:!1,copied:!1,error:null,isGenerating:!1,isRevoking:!1,onGenerate:()=>{},onRevoke:()=>{},onCopy:()=>{}}},b={},x={args:{generated:{id:1,token:`wgj_example_token_placeholder`,node_name:`edge-eu-01`,server_url:`tls://tunnel.example.com:9443`,ca_sha256:g,join_command:_,manual_join_command:v,tunnel_enabled:!0,expires_at:`2026-12-05T13:00:00Z`,created_at:`2026-12-05T12:45:00Z`},remainingSec:874,isExpired:!1}},S={args:{...x.args,appliedPresetTags:[`Label: FI Edge`,`Domain: edge-fi-05.example.com`,`IPv4: 198.51.100.51`,`DNS: edge-fi-05.example.com`]}},C={args:{...x.args,copied:!0}},w={args:{tunnelEnabled:!1}},T={args:{error:`internal mTLS CA is not initialized`}},E=[`ReadyToGenerate`,`GeneratedCommandActive`,`GeneratedWithAppliedPresets`,`GeneratedCommandCopied`,`TunnelListenerDisabled`,`GenerationError`],b.parameters={...b.parameters,docs:{...b.parameters?.docs,source:{originalSource:`{}`,...b.parameters?.docs?.source}}},x.parameters={...x.parameters,docs:{...x.parameters?.docs,source:{originalSource:`{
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
}`,...x.parameters?.docs?.source}}},S.parameters={...S.parameters,docs:{...S.parameters?.docs,source:{originalSource:`{
  args: {
    ...GeneratedCommandActive.args,
    appliedPresetTags: [
      'Label: FI Edge',
      'Domain: edge-fi-05.example.com',
      'IPv4: 198.51.100.51',
      'DNS: edge-fi-05.example.com',
    ],
  },
}`,...S.parameters?.docs?.source}}},C.parameters={...C.parameters,docs:{...C.parameters?.docs,source:{originalSource:`{
  args: {
    ...GeneratedCommandActive.args,
    copied: true,
  },
}`,...C.parameters?.docs?.source}}},w.parameters={...w.parameters,docs:{...w.parameters?.docs,source:{originalSource:`{
  args: {
    tunnelEnabled: false,
  },
}`,...w.parameters?.docs?.source}}},T.parameters={...T.parameters,docs:{...T.parameters?.docs,source:{originalSource:`{
  args: {
    error: 'internal mTLS CA is not initialized',
  },
}`,...T.parameters?.docs?.source}}}})))()}D();export{x as GeneratedCommandActive,C as GeneratedCommandCopied,S as GeneratedWithAppliedPresets,T as GenerationError,b as ReadyToGenerate,w as TunnelListenerDisabled,E as __namedExportsOrder,y as default};