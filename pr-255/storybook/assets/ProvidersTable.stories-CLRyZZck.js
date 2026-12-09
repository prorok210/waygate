import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{At as r,C as i,Dt as a,Rt as o,S as s,n as c,t as l}from"./preview-DgyndrWm.js";var u,d,f,p,m,h,g,_,v,y,b,x,S;function C(){return(C=e((()=>{n(),r(),l(),i(),t(),{expect:u,fn:d,within:f}=__STORYBOOK_MODULE_TEST__,p=[{id:1,name:`hetzner-eu-primary`,kind:`hetzner`,category:`vm`,configured_keys:[`api_token`],public_config:{},last_test_ok:!0,last_test_at:`2026-12-01T12:00:00Z`,last_test_detail:`Hetzner Cloud API reachable`,created_at:`2026-11-10T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:2,name:`sprintbox-spb`,kind:`sprintbox`,category:`vm`,configured_keys:[`auth_key`,`auth_login`,`base_url`],public_config:{auth_login:`a123456`,base_url:`https://api.from.sh/sprintbox`},last_test_ok:!1,last_test_at:`2026-12-01T12:00:00Z`,last_test_detail:`sprintbox API error HTTP 400 (40003): Access denies`,created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:3,name:`cf-edge-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],public_config:{zone_id:`zone-example-001`},last_test_ok:null,last_test_at:null,last_test_detail:``,created_at:`2026-11-15T08:00:00Z`,updated_at:`2026-12-01T12:05:00Z`}],m=new Map(o.map(e=>[e.kind,e])),h=new Map([[1,a.slice(0,2)]]),g=c.meta({title:`Providers/ProvidersTable`,component:s,args:{providers:p,descriptorByKind:m,boundNodesByProvider:h,search:``,onSearchChange:d(),loading:!1,error:null,onRetry:d(),onAdd:d(),onTestConnection:d(),onEdit:d(),onDelete:d()}}),_=g.story({play:async({canvasElement:e})=>{let t=f(e);await u(t.getAllByText(`Connected`).length).toBeGreaterThan(0),await u(t.getAllByText(`Failed to connect`).length).toBeGreaterThan(0),await u(t.queryByRole(`button`,{name:`Edit`})).not.toBeInTheDocument(),await u(t.queryByText(/\d+\s*ms/i)).not.toBeInTheDocument()}}),v=g.story({args:{providers:[]}}),y=g.story({args:{providers:[],search:`nonexistent`}}),b=g.story({args:{providers:[],error:`503: encryption key not configured`}}),x=g.story({args:{providers:[p[0],{id:9,name:`legacy-manual-provider`,kind:`manual`,category:`vm`,configured_keys:[],public_config:{},last_test_ok:null,last_test_at:null,last_test_detail:``,created_at:`2026-10-01T08:00:00Z`,updated_at:`2026-10-01T08:00:00Z`}],boundNodesByProvider:new Map([[1,Array.from({length:64},(e,t)=>({...a[0],id:500+t,name:`edge-eu-${String(t+1).padStart(3,`0`)}`}))]])}}),S=[`PopulatedWithPublicConfig`,`Empty`,`FilteredEmpty`,`ErrorState`,`ManyBoundNodesAndLegacy`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getAllByText('Connected').length).toBeGreaterThan(0);
    await expect(canvas.getAllByText('Failed to connect').length).toBeGreaterThan(0);
    await expect(canvas.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    await expect(canvas.queryByText(/\\d+\\s*ms/i)).not.toBeInTheDocument();
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    search: 'nonexistent',
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    error: '503: encryption key not configured',
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...x.input.parameters?.docs?.source}}}})))()}C();export{v as Empty,b as ErrorState,y as FilteredEmpty,x as ManyBoundNodesAndLegacy,_ as PopulatedWithPublicConfig,S as __namedExportsOrder};