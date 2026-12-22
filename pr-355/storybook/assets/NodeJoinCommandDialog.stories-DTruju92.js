import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{t as r}from"./jsx-runtime-DclU3Yl9.js";import{t as i}from"./ui-gCGk7mXf.js";import{I as a,Li as o,p as s,t as c}from"./i18n-CuDfjxp9.js";import{n as l,t as u}from"./JoinCommandBox-BeP99Kgh.js";function d({open:e,onOpenChange:t,generated:n,appliedPresetTags:r=[],remainingSec:i,isExpired:c,copied:l,error:d,isRevoking:p,onCopy:m,onRevoke:h}){let{t:g}=s(),_=n?.node_name?.trim()??``;return(0,f.jsx)(a,{open:e&&!!n,onOpenChange:t,size:`lg`,title:g(`nodes.addDrawer.joinCommandDialogTitle`),description:_?g(`nodes.addDrawer.joinCommandDialogSubtitleNamed`,{name:_}):g(`nodes.addDrawer.joinCommandDialogSubtitle`),closeLabel:g(`common.dialog.closeAria`),footer:({requestClose:e})=>(0,f.jsxs)(f.Fragment,{children:[(0,f.jsx)(o,{type:`button`,variant:`danger-outline`,size:`md`,"data-testid":`revoke-join-token-btn`,loading:p,onClick:h,children:g(`nodes.addDrawer.reverseRevokeBtn`)}),(0,f.jsx)(o,{type:`button`,variant:`primary`,size:`md`,onClick:e,children:g(`nodes.addDrawer.done`)})]}),children:n?(0,f.jsx)(u,{generated:n,appliedPresetTags:r,remainingSec:i,isExpired:c,copied:l,error:d,variant:`dialog`,onCopy:m}):null})}var f;function p(){return(p=e((()=>{i(),c(),l(),f=r()})))()}var m,h,g,_,v,y,b,x,S,C,w,T,E;function D(){return(D=e((()=>{n(),p(),t(),{expect:m,screen:h,userEvent:g,within:_}=__STORYBOOK_MODULE_TEST__,v=`0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef`,y={title:`Modules/Nodes/NodeJoinCommandDialog`,component:d,args:{open:!0,onOpenChange:()=>{},generated:{id:42,token:`wgj_example_token_placeholder`,node_name:`edge-eu-01`,server_url:`tls://tunnel.example.com:9443`,ca_sha256:v,join_command:`curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_example_token_placeholder' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '${v}' --name 'edge-eu-01'`,manual_join_command:`WAYGATE_JOIN_TOKEN='wgj_example_token_placeholder' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '${v}' --name 'edge-eu-01'`,tunnel_enabled:!0,expires_at:`2026-12-05T13:00:00Z`,created_at:`2026-12-05T12:45:00Z`},appliedPresetTags:[`Label: FI Edge`,`IPv4: 198.51.100.51`,`DNS: edge-fi-05.example.com`],remainingSec:874,isExpired:!1,copied:!1,error:null,isRevoking:!1,onCopy:()=>{},onRevoke:()=>{}}},b={play:async()=>{let e=await h.findByRole(`dialog`);await m(_(e).getByTestId(`reverse-join-command-text`)).toHaveTextContent(`install-agent.sh`),await m(_(e).getByTestId(`reverse-join-preset-summary`)).toHaveTextContent(`DNS: edge-fi-05.example.com`);let t=_(e).getByTestId(`toggle-manual-join-command-btn`);await m(t).toHaveAttribute(`aria-expanded`,`false`),await g.click(t),await m(t).toHaveAttribute(`aria-expanded`,`true`),await m(_(e).getByTestId(`manual-join-command-text`)).toHaveTextContent(`waygate-agent join`)}},x={args:{copied:!0,appliedPresetTags:[]}},S={args:{remainingSec:0,isExpired:!0}},C={args:{error:`Failed to revoke join token: conflict`},play:async()=>{let e=await h.findByRole(`dialog`);await m(_(e).getByRole(`alert`)).toHaveTextContent(`Failed to revoke join token`)}},w={globals:{viewport:{value:`mobile`}}},T={globals:{locale:`ru`}},E=[`WithPresets`,`CopiedState`,`ExpiredToken`,`RevokeError`,`MobileViewport`,`RussianLocale`],b.parameters={...b.parameters,docs:{...b.parameters?.docs,source:{originalSource:`{
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('reverse-join-command-text')).toHaveTextContent(
      'install-agent.sh',
    );
    await expect(within(dialog).getByTestId('reverse-join-preset-summary')).toHaveTextContent(
      'DNS: edge-fi-05.example.com',
    );
    const manualToggle = within(dialog).getByTestId('toggle-manual-join-command-btn');
    await expect(manualToggle).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(manualToggle);
    await expect(manualToggle).toHaveAttribute('aria-expanded', 'true');
    await expect(within(dialog).getByTestId('manual-join-command-text')).toHaveTextContent(
      'waygate-agent join',
    );
  },
}`,...b.parameters?.docs?.source}}},x.parameters={...x.parameters,docs:{...x.parameters?.docs,source:{originalSource:`{
  args: {
    copied: true,
    appliedPresetTags: [],
  },
}`,...x.parameters?.docs?.source}}},S.parameters={...S.parameters,docs:{...S.parameters?.docs,source:{originalSource:`{
  args: {
    remainingSec: 0,
    isExpired: true,
  },
}`,...S.parameters?.docs?.source}}},C.parameters={...C.parameters,docs:{...C.parameters?.docs,source:{originalSource:`{
  args: {
    error: 'Failed to revoke join token: conflict',
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByRole('alert')).toHaveTextContent('Failed to revoke join token');
  },
}`,...C.parameters?.docs?.source}}},w.parameters={...w.parameters,docs:{...w.parameters?.docs,source:{originalSource:`{
  globals: { viewport: { value: 'mobile' } },
}`,...w.parameters?.docs?.source}}},T.parameters={...T.parameters,docs:{...T.parameters?.docs,source:{originalSource:`{
  globals: { locale: 'ru' },
}`,...T.parameters?.docs?.source}}}})))()}D();export{x as CopiedState,S as ExpiredToken,w as MobileViewport,C as RevokeError,T as RussianLocale,b as WithPresets,E as __namedExportsOrder,y as default};