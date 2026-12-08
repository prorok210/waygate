import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-d1mH9DQG.js";import{n as a,t as o}from"./ChangeNodeIPDrawer-Cq2ZiGBo.js";var s,c,l,u,d,f,p,m,h,g,_;function v(){return(v=e((()=>{n(),i(),a(),t(),{expect:s,fn:c}=__STORYBOOK_MODULE_TEST__,l={id:1,name:`core-de-02`,agent_addr:`10.250.0.10:9223`,public_ipv4:`192.0.2.10`,public_ipv6:`2001:db8::10`,public_domain:`core-de-02.example.com`,publish_ipv6:!0,wg_ip:`10.250.0.10`,enabled:!0,behind_sni_mux:!1,exit_sni_mux:!1,client_transport:`xhttp`,direct_port:8443,cover_tls_port:9443,transit_port:8444,transit_transport:`xhttp`,host_label_base:`DE`,reality_mode:`self_steal`,reality_dest:`example.com:443`,reality_public_key:`pk-example`,reality_short_id:`01234567`,reality_sni:`cdn.example.com`,core_type:`xray`,core_configured:!0,core_running:!0,ip_provider_id:5,dns_provider_id:8,ip_provider_meta:{server_id:`100201`,ip_type:`primary`},dns_provider_meta:{record_name:`core-de-02.example.com`},last_config_hash:`7b4e9c10`,last_error:``,last_seen_at:`2026-12-02T14:58:00Z`,last_xray_version:`25.5.1`,created_at:`2026-12-01T00:00:00Z`,updated_at:`2026-12-02T14:58:00Z`},u={id:5,name:`hetzner-eu`,kind:`hetzner`,category:`vm`,configured_keys:[`api_token`],capabilities:{can_allocate_ip:!0,can_manage_dns:!1,can_reboot_server:!0,can_rotate_ip:!0,can_discover_servers:!0,requires_manual_ip:!1,rotation_flow:[`Power off server`,`Unassign old Primary IP`,`Delete old Primary IP`,`Create new Primary IP`,`Assign new Primary IP`,`Power on server`]},meta:{server_id:`100201`,ip_type:`primary`}},d={id:6,name:`example-vm-alloc`,kind:`example-vm`,category:`vm`,configured_keys:[`api_token`],capabilities:{can_allocate_ip:!0,can_manage_dns:!1,can_reboot_server:!0,can_rotate_ip:!1,can_discover_servers:!0,requires_manual_ip:!1},meta:{}},f=r.meta({title:`IP/ChangeNodeIPDrawer`,component:o,args:{open:!0,onOpenChange:c(),node:l,ipProvider:u,dnsProvider:{id:8,name:`cf-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`],capabilities:{can_allocate_ip:!1,can_manage_dns:!0,can_reboot_server:!1,can_rotate_ip:!1,can_discover_servers:!1,requires_manual_ip:!1},meta:{record_name:`core-de-02.example.com`}},dnsProviders:[{id:8,name:`cf-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`],public_config:{},created_at:`2026-12-01T00:00:00Z`,updated_at:`2026-12-01T00:00:00Z`}],onQuickRotate:c(async e=>({ok:!0,node_id:1,family:e,old_ip:`192.0.2.10`,new_ip:`203.0.113.99`,dns_updated:!0,dns_domain:`core-de-02.example.com`,reconciled:!0,steps_completed:[`allocate`,`assign`,`dns`,`reconcile`],node:{...l,public_ipv4:`203.0.113.99`}})),onPlanned:c(),onQuickRotated:c()}}),p=f.story({play:async({canvasElement:e})=>{let t=e.ownerDocument.body;await s(t.textContent).toContain(`Power off server`),await s(t.textContent).toContain(`core-de-02.example.com`)}}),m=f.story({args:{ipProvider:d},play:async({canvasElement:e})=>{let t=e.ownerDocument.body;await s(t.textContent).toContain(`example-vm-alloc`),await s(t.textContent).toContain(`Allocate new IPv4 via provider`)}}),h=f.story({args:{ipProvider:null},play:async({canvasElement:e})=>{let t=e.ownerDocument.body;await s(t.textContent).toContain(`New IPv4`),await s(t.textContent).not.toContain(`Via Provider (Auto)`)}}),g=f.story({globals:{locale:`ru`}}),_=[`ProviderAutoRotate`,`ProviderStagedAllocate`,`ManualStagedOnly`,`RussianLocale`],p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const body = canvasElement.ownerDocument.body;
    await expect(body.textContent).toContain('Power off server');
    await expect(body.textContent).toContain('core-de-02.example.com');
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    ipProvider: PLUGIN_ALLOC_PROVIDER,
  },
  play: async ({ canvasElement }) => {
    const body = canvasElement.ownerDocument.body;
    await expect(body.textContent).toContain('example-vm-alloc');
    await expect(body.textContent).toContain('Allocate new IPv4 via provider');
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    ipProvider: null,
  },
  play: async ({ canvasElement }) => {
    const body = canvasElement.ownerDocument.body;
    await expect(body.textContent).toContain('New IPv4');
    await expect(body.textContent).not.toContain('Via Provider (Auto)');
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...g.input.parameters?.docs?.source}}}})))()}v();export{h as ManualStagedOnly,p as ProviderAutoRotate,m as ProviderStagedAllocate,g as RussianLocale,_ as __namedExportsOrder};