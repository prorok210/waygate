import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{It as r,Lt as i,Ot as a,Tt as o,_ as s,g as c,n as l,t as u}from"./preview-DfApt3td.js";var d,f,p,m,h,g,_,v,y,b,x,S;function C(){return(C=e((()=>{n(),i(),a(),u(),s(),t(),{fn:d}=__STORYBOOK_MODULE_TEST__,f=[{id:1,name:`hetzner-eu-primary`,kind:`hetzner`,category:`vm`,configured_keys:[`api_token`],public_config:{},created_at:`2026-11-10T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:2,name:`sprintbox-msk`,kind:`sprintbox`,category:`vm`,configured_keys:[`api_token`,`auth_scheme`,`base_url`],public_config:{auth_scheme:`Token`,base_url:`https://cp.sprintbox.ru/api/v1`},created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:3,name:`cf-edge-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],public_config:{zone_id:`zone-example-001`},created_at:`2026-11-15T08:00:00Z`,updated_at:`2026-12-01T12:05:00Z`}],p={1:{ok:!0,latencyMs:42,detail:`Hetzner Cloud API reachable`,accountHint:`3 servers`},2:{ok:!1,latencyMs:61,detail:`HTTP 401 unauthorized: token revoked`}},m=new Map(r.map(e=>[e.kind,e])),h=new Map([[1,o.slice(0,2)]]),g=l.meta({title:`Providers/ProvidersTable`,component:c,args:{providers:f,allProviders:f,descriptorByKind:m,boundNodesByProvider:h,testStatesById:p,categoryFilter:`all`,onCategoryFilterChange:d(),search:``,onSearchChange:d(),loading:!1,error:null,onRetry:d(),onAdd:d(),onTestConnection:d(),onEdit:d(),onDelete:d()}}),_=g.story({}),v=g.story({args:{providers:[],allProviders:[]}}),y=g.story({args:{providers:[],categoryFilter:`dns`,search:`nonexistent`}}),b=g.story({args:{providers:[],allProviders:[],error:`503: encryption key not configured`}}),x=g.story({args:{providers:[f[0],{id:9,name:`legacy-manual-provider`,kind:`manual`,category:`vm`,configured_keys:[],public_config:{},created_at:`2026-10-01T08:00:00Z`,updated_at:`2026-10-01T08:00:00Z`}],boundNodesByProvider:new Map([[1,Array.from({length:64},(e,t)=>({...o[0],id:500+t,name:`edge-eu-${String(t+1).padStart(3,`0`)}`}))]])}}),S=[`PopulatedWithPublicConfig`,`Empty`,`FilteredEmpty`,`ErrorState`,`ManyBoundNodesAndLegacy`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    allProviders: [],
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    categoryFilter: 'dns',
    search: 'nonexistent',
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    allProviders: [],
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