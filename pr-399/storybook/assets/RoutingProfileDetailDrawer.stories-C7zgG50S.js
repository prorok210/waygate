import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{_ as a,a as o,d as s,p as c}from"./fixtures-tQGdcdEY.js";import{n as l,t as u}from"./RoutingProfileDetailDrawer-C2gTTF00.js";var d,f,p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),a(),s(),i(),l(),t(),{expect:d,fn:f,screen:p,waitFor:m}=__STORYBOOK_MODULE_TEST__,h={id:1,name:`split-gateway-a`,description:`Route streaming domains via EU gateway and block telemetry`,core_type:`xray`,enabled:!0,bound_nodes:2,rules:[{name:`Block ads`,action:`block`,domains:[`geosite:category-ads`]},{name:`Streaming via gateway`,action:`gateway`,gateway_id:c[0].id,domains:[`domain:stream.example.com`],ports:`443`}],created_at:`2026-11-15T10:00:00Z`,updated_at:`2026-12-02T14:00:00Z`},g=r.meta({title:`RoutingProfiles/RoutingProfileDetailDrawer`,component:u,args:{profile:h,gateways:c,nodes:o,canMutate:!0,onClose:f(),onEdit:f()}}),_=g.story({play:async()=>{let e=await p.findByRole(`dialog`);await m(()=>d(e).toBeVisible()),await d(e.querySelector(`svg.lucide-arrow-up-right`)).toBeNull()}}),v=g.story({args:{profile:{...h,enabled:!1,rules:[]},canMutate:!1}}),y=g.story({globals:{locale:`ru`}}),b=[`XrayProfile`,`EmptyRulesViewer`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    profile: { ...SAMPLE_PROFILE, enabled: false, rules: [] },
    canMutate: false,
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...y.input.parameters?.docs?.source}}}})))()}x();export{v as EmptyRulesViewer,y as RussianLocale,_ as XrayProfile,b as __namedExportsOrder};