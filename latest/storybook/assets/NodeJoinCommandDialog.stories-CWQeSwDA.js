import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./NodeJoinCommandDialog-BRLYuIYl.js";var a,o,s,c,l,u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),r(),t(),{expect:a,screen:o,within:s}=__STORYBOOK_MODULE_TEST__,c=`0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef`,l={title:`Modules/Nodes/NodeJoinCommandDialog`,component:i,args:{open:!0,onOpenChange:()=>{},generated:{id:42,token:`wgj_example_token_placeholder`,node_name:`edge-eu-01`,server_url:`tls://tunnel.example.com:9443`,ca_sha256:c,join_command:`waygate-agent join --server tls://tunnel.example.com:9443 --token wgj_example_token_placeholder --ca-sha256 ${c} --name edge-eu-01`,tunnel_enabled:!0,expires_at:`2026-12-05T13:00:00Z`,created_at:`2026-12-05T12:45:00Z`},appliedPresetTags:[`Label: FI Edge`,`VM: hetzner-de (edge-fi-05-vm)`,`DNS: edge-fi-05.example.com`],remainingSec:874,isExpired:!1,copied:!1,error:null,isRevoking:!1,onCopy:()=>{},onRevoke:()=>{}}},u={play:async()=>{let e=await o.findByRole(`dialog`);await a(s(e).getByTestId(`reverse-join-command-text`)).toHaveTextContent(`waygate-agent join`),await a(s(e).getByTestId(`reverse-join-preset-summary`)).toHaveTextContent(`VM: hetzner-de (edge-fi-05-vm)`)}},d={args:{copied:!0,appliedPresetTags:[]}},f={args:{remainingSec:0,isExpired:!0}},p={args:{error:`Failed to revoke join token: conflict`},play:async()=>{let e=await o.findByRole(`dialog`);await a(s(e).getByRole(`alert`)).toHaveTextContent(`Failed to revoke join token`)}},m={globals:{viewport:{value:`mobile`}}},h={globals:{locale:`ru`}},g=[`WithPresets`,`CopiedState`,`ExpiredToken`,`RevokeError`,`MobileViewport`,`RussianLocale`],u.parameters={...u.parameters,docs:{...u.parameters?.docs,source:{originalSource:`{
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('reverse-join-command-text')).toHaveTextContent(
      'waygate-agent join',
    );
    await expect(within(dialog).getByTestId('reverse-join-preset-summary')).toHaveTextContent(
      'VM: hetzner-de (edge-fi-05-vm)',
    );
  },
}`,...u.parameters?.docs?.source}}},d.parameters={...d.parameters,docs:{...d.parameters?.docs,source:{originalSource:`{
  args: {
    copied: true,
    appliedPresetTags: [],
  },
}`,...d.parameters?.docs?.source}}},f.parameters={...f.parameters,docs:{...f.parameters?.docs,source:{originalSource:`{
  args: {
    remainingSec: 0,
    isExpired: true,
  },
}`,...f.parameters?.docs?.source}}},p.parameters={...p.parameters,docs:{...p.parameters?.docs,source:{originalSource:`{
  args: {
    error: 'Failed to revoke join token: conflict',
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByRole('alert')).toHaveTextContent('Failed to revoke join token');
  },
}`,...p.parameters?.docs?.source}}},m.parameters={...m.parameters,docs:{...m.parameters?.docs,source:{originalSource:`{
  globals: { viewport: { value: 'mobile' } },
}`,...m.parameters?.docs?.source}}},h.parameters={...h.parameters,docs:{...h.parameters?.docs,source:{originalSource:`{
  globals: { locale: 'ru' },
}`,...h.parameters?.docs?.source}}}})))()}_();export{d as CopiedState,f as ExpiredToken,m as MobileViewport,p as RevokeError,h as RussianLocale,u as WithPresets,g as __namedExportsOrder,l as default};