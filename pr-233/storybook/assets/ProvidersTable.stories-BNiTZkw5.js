import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{It as r,Lt as i,Ot as a,Tt as o,_ as s,g as c,n as l,t as u}from"./preview-D5jUAFjg.js";var d,f,p,m,h,g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),i(),a(),u(),s(),t(),{expect:d,fn:f,within:p}=__STORYBOOK_MODULE_TEST__,m=[{id:1,name:`hetzner-eu-primary`,kind:`hetzner`,category:`vm`,configured_keys:[`api_token`],public_config:{},last_test_ok:!0,last_test_at:`2026-12-01T12:00:00Z`,last_test_detail:`Hetzner Cloud API reachable`,created_at:`2026-11-10T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:2,name:`sprintbox-msk`,kind:`sprintbox`,category:`vm`,configured_keys:[`api_token`,`base_url`],public_config:{base_url:`https://cp.sprintbox.ru/api/v1`},last_test_ok:!1,last_test_at:`2026-12-01T12:00:00Z`,last_test_detail:`HTTP 401 unauthorized: token revoked`,created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:3,name:`cf-edge-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],public_config:{zone_id:`zone-example-001`},last_test_ok:null,last_test_at:null,last_test_detail:``,created_at:`2026-11-15T08:00:00Z`,updated_at:`2026-12-01T12:05:00Z`}],h=new Map(r.map(e=>[e.kind,e])),g=new Map([[1,o.slice(0,2)]]),_=l.meta({title:`Providers/ProvidersTable`,component:c,args:{providers:m,descriptorByKind:h,boundNodesByProvider:g,search:``,onSearchChange:f(),loading:!1,error:null,onRetry:f(),onAdd:f(),onTestConnection:f(),onEdit:f(),onDelete:f()}}),v=_.story({play:async({canvasElement:e})=>{let t=p(e);await d(t.getAllByText(`Connected`).length).toBeGreaterThan(0),await d(t.getAllByText(`Failed to connect`).length).toBeGreaterThan(0),await d(t.queryByRole(`button`,{name:`Edit`})).not.toBeInTheDocument(),await d(t.queryByText(/\d+\s*ms/i)).not.toBeInTheDocument()}}),y=_.story({args:{providers:[]}}),b=_.story({args:{providers:[],search:`nonexistent`}}),x=_.story({args:{providers:[],error:`503: encryption key not configured`}}),S=_.story({args:{providers:[m[0],{id:9,name:`legacy-manual-provider`,kind:`manual`,category:`vm`,configured_keys:[],public_config:{},last_test_ok:null,last_test_at:null,last_test_detail:``,created_at:`2026-10-01T08:00:00Z`,updated_at:`2026-10-01T08:00:00Z`}],boundNodesByProvider:new Map([[1,Array.from({length:64},(e,t)=>({...o[0],id:500+t,name:`edge-eu-${String(t+1).padStart(3,`0`)}`}))]])}}),C=[`PopulatedWithPublicConfig`,`Empty`,`FilteredEmpty`,`ErrorState`,`ManyBoundNodesAndLegacy`],v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getAllByText('Connected').length).toBeGreaterThan(0);
    await expect(canvas.getAllByText('Failed to connect').length).toBeGreaterThan(0);
    await expect(canvas.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    await expect(canvas.queryByText(/\\d+\\s*ms/i)).not.toBeInTheDocument();
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    search: 'nonexistent',
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    error: '503: encryption key not configured',
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [
      STORY_PROVIDERS[0]!,
      {
        id: 9,
        name: 'legacy-manual-provider',
        kind: 'manual',
        category: 'vm',
        configured_keys: [],
        public_config: {},
        last_test_ok: null,
        last_test_at: null,
        last_test_detail: '',
        created_at: '2026-10-01T08:00:00Z',
        updated_at: '2026-10-01T08:00:00Z',
      },
    ],
    boundNodesByProvider: new Map([
      [
        1,
        Array.from({ length: 64 }, (_, i) => ({
          ...MOCK_NODES[0]!,
          id: 500 + i,
          name: \`edge-eu-\${String(i + 1).padStart(3, '0')}\`,
        })),
      ],
    ]),
  },
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{y as Empty,x as ErrorState,b as FilteredEmpty,S as ManyBoundNodesAndLegacy,v as PopulatedWithPublicConfig,C as __namedExportsOrder};