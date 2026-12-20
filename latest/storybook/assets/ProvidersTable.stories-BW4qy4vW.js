import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-D5clWW-q.js";import{a}from"./fixturesProviders-DLOmFyik.js";import{c as o,r as s}from"./fixtures-qdgVO85N.js";import{n as c,t as l}from"./ProvidersTable-4YUtjeKk.js";var u,d,f,p,m,h,g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),o(),i(),c(),t(),{expect:u,fn:d,within:f}=__STORYBOOK_MODULE_TEST__,p=[{id:1,name:`hetzner-eu-primary`,kind:`hetzner`,category:`vm`,configured_keys:[`api_token`],public_config:{},last_test_ok:!0,last_test_at:`2026-12-01T12:00:00Z`,last_test_detail:`Hetzner Cloud API reachable`,created_at:`2026-11-10T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:2,name:`sprintbox-spb`,kind:`sprintbox`,category:`vm`,configured_keys:[`auth_key`,`auth_login`,`base_url`],public_config:{auth_login:`a123456`,base_url:`https://api.from.sh/sprintbox`},last_test_ok:!1,last_test_at:`2026-12-01T12:00:00Z`,last_test_detail:`sprintbox API error HTTP 400 (40003): Access denies`,created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:3,name:`cf-edge-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],public_config:{zone_id:`zone-example-001`},last_test_ok:null,last_test_at:null,last_test_detail:``,created_at:`2026-11-15T08:00:00Z`,updated_at:`2026-12-01T12:05:00Z`}],m=new Map(a.map(e=>[e.kind,e])),h=new Map([[1,s.slice(0,2)]]),g=r.meta({title:`Providers/ProvidersTable`,component:l,args:{providers:p,descriptorByKind:m,boundNodesByProvider:h,search:``,onSearchChange:d(),loading:!1,error:null,onRetry:d(),onAdd:d(),onTestConnection:d(),onEdit:d(),onDelete:d()}}),_=g.story({play:async({canvasElement:e})=>{let t=f(e);await u(t.getAllByText(`Connected`).length).toBeGreaterThan(0),await u(t.getAllByText(`Failed to connect`).length).toBeGreaterThan(0),await u(t.queryByRole(`button`,{name:`Edit`})).not.toBeInTheDocument(),await u(t.queryByText(/\d+\s*ms/i)).not.toBeInTheDocument();let n=t.queryByRole(`table`);if(n){let e=f(n).getByTestId(`provider-bound-nodes-trigger`),t=f(n).getAllByTestId(`provider-bound-nodes-zero`)[0],r=e.querySelector(`.waygate-pill`);await u(r).not.toBeNull();let i=t.getBoundingClientRect(),a=r.getBoundingClientRect(),o=t.querySelector(`.waygate-pill-label`),s=r.querySelector(`.waygate-pill-label`);await u(Math.abs(i.height-a.height)).toBeLessThanOrEqual(.5),await u(Math.abs(i.left-a.left)).toBeLessThanOrEqual(.5),await u(Math.abs(o.getBoundingClientRect().left-s.getBoundingClientRect().left)).toBeLessThanOrEqual(.5)}}}),v=g.story({globals:{viewport:{value:`mobile2`,isRotated:!1}},play:async({canvasElement:e})=>{let t=f(e).getAllByTestId(`provider-bound-nodes-zero`);await u(t.length).toBeGreaterThan(0),await u(t[0].className).toContain(`waygate-pill`)}}),y=g.story({args:{providers:[]}}),b=g.story({args:{providers:[],search:`nonexistent`}}),x=g.story({args:{providers:[],error:`503: encryption key not configured`}}),S=g.story({args:{providers:[p[0],{id:9,name:`legacy-manual-provider`,kind:`manual`,category:`vm`,configured_keys:[],public_config:{},last_test_ok:null,last_test_at:null,last_test_detail:``,created_at:`2026-10-01T08:00:00Z`,updated_at:`2026-10-01T08:00:00Z`}],boundNodesByProvider:new Map([[1,Array.from({length:64},(e,t)=>({...s[0],id:500+t,name:`edge-eu-${String(t+1).padStart(3,`0`)}`}))]])}}),C=[`PopulatedWithPublicConfig`,`MobileViewport`,`Empty`,`FilteredEmpty`,`ErrorState`,`ManyBoundNodesAndLegacy`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getAllByText('Connected').length).toBeGreaterThan(0);
    await expect(canvas.getAllByText('Failed to connect').length).toBeGreaterThan(0);
    await expect(canvas.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    await expect(canvas.queryByText(/\\d+\\s*ms/i)).not.toBeInTheDocument();

    const table = canvas.queryByRole('table');
    if (table) {
      const nonZeroTrigger = within(table).getByTestId('provider-bound-nodes-trigger');
      const zeroPill = within(table).getAllByTestId('provider-bound-nodes-zero')[0]!;
      const nonZeroPill = nonZeroTrigger.querySelector('.waygate-pill');
      await expect(nonZeroPill).not.toBeNull();
      const zeroRect = zeroPill.getBoundingClientRect();
      const nonZeroRect = nonZeroPill!.getBoundingClientRect();
      const zeroLabel = zeroPill.querySelector('.waygate-pill-label')!;
      const nonZeroLabel = nonZeroPill!.querySelector('.waygate-pill-label')!;
      await expect(Math.abs(zeroRect.height - nonZeroRect.height)).toBeLessThanOrEqual(0.5);
      await expect(Math.abs(zeroRect.left - nonZeroRect.left)).toBeLessThanOrEqual(0.5);
      await expect(
        Math.abs(zeroLabel.getBoundingClientRect().left - nonZeroLabel.getBoundingClientRect().left),
      ).toBeLessThanOrEqual(0.5);
    }
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const zeroBadges = canvas.getAllByTestId('provider-bound-nodes-zero');
    await expect(zeroBadges.length).toBeGreaterThan(0);
    await expect(zeroBadges[0]!.className).toContain('waygate-pill');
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
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{y as Empty,x as ErrorState,b as FilteredEmpty,S as ManyBoundNodesAndLegacy,v as MobileViewport,_ as PopulatedWithPublicConfig,C as __namedExportsOrder};