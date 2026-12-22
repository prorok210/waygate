import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./NodeJoinCommandDialog-aIQPJyjv.js";var a,o,s,c,l,u,d,f,p,m,h,g,_;function v(){return(v=e((()=>{n(),r(),t(),{expect:a,screen:o,userEvent:s,within:c}=__STORYBOOK_MODULE_TEST__,l=`0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef`,u={title:`Modules/Nodes/NodeJoinCommandDialog`,component:i,args:{open:!0,onOpenChange:()=>{},generated:{id:42,token:`wgj_example_token_placeholder`,node_name:`edge-eu-01`,server_url:`tls://tunnel.example.com:9443`,ca_sha256:l,join_command:`curl -fsSL https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh | sudo WAYGATE_JOIN_TOKEN='wgj_example_token_placeholder' sh -s -- --server 'tls://tunnel.example.com:9443' --ca-sha256 '${l}' --name 'edge-eu-01'`,manual_join_command:`WAYGATE_JOIN_TOKEN='wgj_example_token_placeholder' waygate-agent join --server 'tls://tunnel.example.com:9443' --ca-sha256 '${l}' --name 'edge-eu-01'`,tunnel_enabled:!0,expires_at:`2026-12-05T13:00:00Z`,created_at:`2026-12-05T12:45:00Z`},appliedPresetTags:[`Label: FI Edge`,`VM: hetzner-de (edge-fi-05-vm)`,`DNS: edge-fi-05.example.com`],remainingSec:874,isExpired:!1,copied:!1,error:null,isRevoking:!1,onCopy:()=>{},onRevoke:()=>{}}},d={play:async()=>{let e=await o.findByRole(`dialog`);await a(c(e).getByTestId(`reverse-join-command-text`)).toHaveTextContent(`install-agent.sh`),await a(c(e).getByTestId(`reverse-join-preset-summary`)).toHaveTextContent(`VM: hetzner-de (edge-fi-05-vm)`);let t=c(e).getByTestId(`toggle-manual-join-command-btn`);await a(t).toHaveAttribute(`aria-expanded`,`false`),await s.click(t),await a(t).toHaveAttribute(`aria-expanded`,`true`),await a(c(e).getByTestId(`manual-join-command-text`)).toHaveTextContent(`waygate-agent join`)}},f={args:{copied:!0,appliedPresetTags:[]}},p={args:{remainingSec:0,isExpired:!0}},m={args:{error:`Failed to revoke join token: conflict`},play:async()=>{let e=await o.findByRole(`dialog`);await a(c(e).getByRole(`alert`)).toHaveTextContent(`Failed to revoke join token`)}},h={globals:{viewport:{value:`mobile`}}},g={globals:{locale:`ru`}},_=[`WithPresets`,`CopiedState`,`ExpiredToken`,`RevokeError`,`MobileViewport`,`RussianLocale`],d.parameters={...d.parameters,docs:{...d.parameters?.docs,source:{originalSource:`{
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByTestId('reverse-join-command-text')).toHaveTextContent(
      'install-agent.sh',
    );
    await expect(within(dialog).getByTestId('reverse-join-preset-summary')).toHaveTextContent(
      'VM: hetzner-de (edge-fi-05-vm)',
    );
    const manualToggle = within(dialog).getByTestId('toggle-manual-join-command-btn');
    await expect(manualToggle).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(manualToggle);
    await expect(manualToggle).toHaveAttribute('aria-expanded', 'true');
    await expect(within(dialog).getByTestId('manual-join-command-text')).toHaveTextContent(
      'waygate-agent join',
    );
  },
}`,...d.parameters?.docs?.source}}},f.parameters={...f.parameters,docs:{...f.parameters?.docs,source:{originalSource:`{
  args: {
    copied: true,
    appliedPresetTags: [],
  },
}`,...f.parameters?.docs?.source}}},p.parameters={...p.parameters,docs:{...p.parameters?.docs,source:{originalSource:`{
  args: {
    remainingSec: 0,
    isExpired: true,
  },
}`,...p.parameters?.docs?.source}}},m.parameters={...m.parameters,docs:{...m.parameters?.docs,source:{originalSource:`{
  args: {
    error: 'Failed to revoke join token: conflict',
  },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(within(dialog).getByRole('alert')).toHaveTextContent('Failed to revoke join token');
  },
}`,...m.parameters?.docs?.source}}},h.parameters={...h.parameters,docs:{...h.parameters?.docs,source:{originalSource:`{
  globals: { viewport: { value: 'mobile' } },
}`,...h.parameters?.docs?.source}}},g.parameters={...g.parameters,docs:{...g.parameters?.docs,source:{originalSource:`{
  globals: { locale: 'ru' },
}`,...g.parameters?.docs?.source}}}})))()}v();export{f as CopiedState,p as ExpiredToken,h as MobileViewport,m as RevokeError,g as RussianLocale,d as WithPresets,_ as __namedExportsOrder,u as default};