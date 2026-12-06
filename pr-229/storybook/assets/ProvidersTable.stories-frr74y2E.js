import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{ft as r,it as i,n as a,pt as o,t as s,tt as c}from"./preview-FX-8PjqN.js";import{n as l,t as u}from"./ProvidersTable-bkX8kwqH.js";var d,f,p,m,h,g,_,v,y,b,x,S;function C(){return(C=e((()=>{n(),o(),i(),s(),l(),t(),{fn:d}=__STORYBOOK_MODULE_TEST__,f=[{id:1,name:`hetzner-eu-primary`,kind:`hetzner`,category:`vm`,configured_keys:[`api_token`],public_config:{},created_at:`2026-11-10T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:2,name:`sprintbox-msk`,kind:`sprintbox`,category:`vm`,configured_keys:[`api_token`,`auth_scheme`,`base_url`],public_config:{auth_scheme:`Token`,base_url:`https://cp.sprintbox.ru/api/v1`},created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:3,name:`cf-edge-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],public_config:{zone_id:`zone-example-001`},created_at:`2026-11-15T08:00:00Z`,updated_at:`2026-12-01T12:05:00Z`}],p={1:{ok:!0,latencyMs:42,detail:`Hetzner Cloud API reachable`,accountHint:`3 servers`},2:{ok:!1,latencyMs:61,detail:`HTTP 401 unauthorized: token revoked`}},m=new Map(r.map(e=>[e.kind,e])),h=new Map([[1,c.slice(0,2)]]),g=a.meta({title:`Providers/ProvidersTable`,component:u,args:{providers:f,allProviders:f,descriptorByKind:m,boundNodesByProvider:h,testStatesById:p,categoryFilter:`all`,onCategoryFilterChange:d(),search:``,onSearchChange:d(),loading:!1,error:null,onRetry:d(),onAdd:d(),onTestConnection:d(),onEdit:d(),onDelete:d()}}),_=g.story({}),v=g.story({args:{providers:[],allProviders:[]}}),y=g.story({args:{providers:[],categoryFilter:`dns`,search:`nonexistent`}}),b=g.story({args:{providers:[],allProviders:[],error:`503: encryption key not configured`}}),x=g.story({args:{providers:[{...f[1],public_config:{auth_scheme:`Token`,base_url:`https://custom-very-long-api-endpoint.example.com/api/v1/tenant/example-very-long-namespace`}}]}}),S=[`PopulatedWithPublicConfig`,`Empty`,`FilteredEmpty`,`ErrorState`,`LongPublicConfigTruncation`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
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
      {
        ...STORY_PROVIDERS[1]!,
        public_config: {
          auth_scheme: 'Token',
          base_url:
            'https://custom-very-long-api-endpoint.example.com/api/v1/tenant/example-very-long-namespace',
        },
      },
    ],
  },
})`,...x.input.parameters?.docs?.source}}}})))()}C();export{v as Empty,b as ErrorState,y as FilteredEmpty,x as LongPublicConfigTruncation,_ as PopulatedWithPublicConfig,S as __namedExportsOrder};