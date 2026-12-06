import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{dt as r,et as i,n as a,rt as o,t as s,ut as c}from"./preview-BZ09-1jd.js";import{n as l,t as u}from"./ProvidersTable-BRG0OPFP.js";var d,f,p,m,h,g,_,v,y,b,x;function S(){return(S=e((()=>{n(),r(),o(),s(),l(),t(),{fn:d}=__STORYBOOK_MODULE_TEST__,f=[{id:1,name:`hetzner-eu-primary`,kind:`hetzner`,category:`vm`,configured_keys:[`api_token`],public_config:{},created_at:`2026-11-10T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:2,name:`sprintbox-msk`,kind:`sprintbox`,category:`vm`,configured_keys:[`api_token`,`auth_scheme`,`base_url`],public_config:{auth_scheme:`Token`,base_url:`https://cp.sprintbox.ru/api/v1`},created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:3,name:`cf-edge-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],public_config:{zone_id:`zone-example-001`},created_at:`2026-11-15T08:00:00Z`,updated_at:`2026-12-01T12:05:00Z`}],p=new Map(c.map(e=>[e.kind,e])),m=new Map([[1,i.slice(0,2)]]),h=a.meta({title:`Providers/ProvidersTable`,component:u,args:{providers:f,allProviders:f,descriptorByKind:p,boundNodesByProvider:m,categoryFilter:`all`,onCategoryFilterChange:d(),search:``,onSearchChange:d(),loading:!1,error:null,onRetry:d(),onAdd:d(),onRotate:d(),onDelete:d()}}),g=h.story({}),_=h.story({args:{providers:[],allProviders:[]}}),v=h.story({args:{providers:[],categoryFilter:`dns`,search:`nonexistent`}}),y=h.story({args:{providers:[],allProviders:[],error:`503: encryption key not configured`}}),b=h.story({args:{providers:[{...f[1],public_config:{auth_scheme:`Token`,base_url:`https://custom-very-long-api-endpoint.example.com/api/v1/tenant/example-very-long-namespace`}}]}}),x=[`PopulatedWithPublicConfig`,`Empty`,`FilteredEmpty`,`ErrorState`,`LongPublicConfigTruncation`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    allProviders: [],
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    categoryFilter: 'dns',
    search: 'nonexistent',
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    allProviders: [],
    error: '503: encryption key not configured',
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...b.input.parameters?.docs?.source}}}})))()}S();export{_ as Empty,y as ErrorState,v as FilteredEmpty,b as LongPublicConfigTruncation,g as PopulatedWithPublicConfig,x as __namedExportsOrder};