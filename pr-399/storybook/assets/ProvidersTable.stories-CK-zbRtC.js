import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{i as a,r as o}from"./fixturesProviders-Br1cTcGi.js";import{a as s,d as c}from"./fixtures-tQGdcdEY.js";import{n as l,t as u}from"./ProvidersTable-CHxCjjJm.js";var d,f,p,m,h,g,_,v,y,b,x,S,C,w;function T(){return(T=e((()=>{n(),a(),c(),i(),l(),t(),{expect:d,fn:f,within:p}=__STORYBOOK_MODULE_TEST__,m=[{id:1,name:`cf-dns-primary`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],public_config:{zone_id:`zone-example-001`},last_test_ok:!0,last_test_at:`2026-12-01T12:00:00Z`,last_test_detail:`Cloudflare zone accessible`,created_at:`2026-11-10T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:2,name:`cf-dns-staging`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],public_config:{zone_id:`zone-example-002`},last_test_ok:!1,last_test_at:`2026-12-01T12:00:00Z`,last_test_detail:`Cloudflare API error HTTP 401: Invalid access token`,created_at:`2026-11-12T08:00:00Z`,updated_at:`2026-12-01T12:00:00Z`},{id:3,name:`cf-edge-dns`,kind:`cloudflare`,category:`dns`,configured_keys:[`api_token`,`zone_id`],public_config:{zone_id:`zone-example-003`},last_test_ok:null,last_test_at:null,last_test_detail:``,created_at:`2026-11-15T08:00:00Z`,updated_at:`2026-12-01T12:05:00Z`}],h=new Map(o.map(e=>[e.kind,e])),g=new Map([[1,s.slice(0,2)]]),_=r.meta({title:`Providers/ProvidersTable`,component:u,args:{providers:m,descriptorByKind:h,boundNodesByProvider:g,search:``,onSearchChange:f(),loading:!1,error:null,onRetry:f(),onAdd:f(),onInspect:f(),onTestConnection:f(),onEdit:f(),onDelete:f()}}),v=_.story({play:async({canvasElement:e})=>{let t=p(e);await d(t.getAllByText(`Connected`).length).toBeGreaterThan(0),await d(t.getAllByText(`Failed to connect`).length).toBeGreaterThan(0),await d(t.getAllByRole(`button`,{name:`Edit`}).length).toBeGreaterThan(0),await d(t.queryByText(/\d+\s*ms/i)).not.toBeInTheDocument();let n=t.queryByRole(`table`);if(n){let e=p(n).getByTestId(`provider-bound-nodes-trigger`),t=p(n).getAllByTestId(`provider-bound-nodes-zero`)[0],r=e.querySelector(`.waygate-pill`);await d(r).not.toBeNull();let i=t.getBoundingClientRect(),a=r.getBoundingClientRect(),o=t.querySelector(`.waygate-pill-label`),s=r.querySelector(`.waygate-pill-label`);await d(Math.abs(i.height-a.height)).toBeLessThanOrEqual(.5),await d(Math.abs(i.left-a.left)).toBeLessThanOrEqual(.5),await d(Math.abs(o.getBoundingClientRect().left-s.getBoundingClientRect().left)).toBeLessThanOrEqual(.5)}}}),y=_.story({globals:{viewport:{value:`mobile2`,isRotated:!1}},play:async({canvasElement:e})=>{let t=p(e).getAllByTestId(`provider-bound-nodes-zero`);await d(t.length).toBeGreaterThan(0),await d(t[0].className).toContain(`waygate-pill`)}}),b=_.story({args:{providers:[]}}),x=_.story({args:{providers:[],search:`nonexistent`}}),S=_.story({args:{providers:[],error:`503: encryption key not configured`}}),C=_.story({args:{providers:[m[0],{id:9,name:`unknown-dns-provider`,kind:`unknown-dns`,category:`dns`,configured_keys:[],public_config:{},last_test_ok:null,last_test_at:null,last_test_detail:``,created_at:`2026-10-01T08:00:00Z`,updated_at:`2026-10-01T08:00:00Z`}],boundNodesByProvider:new Map([[1,Array.from({length:64},(e,t)=>({...s[0],id:500+t,name:`edge-eu-${String(t+1).padStart(3,`0`)}`}))]])}}),w=[`PopulatedWithPublicConfig`,`MobileViewport`,`Empty`,`FilteredEmpty`,`ErrorState`,`ManyBoundNodesAndUnknownKind`],v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getAllByText('Connected').length).toBeGreaterThan(0);
    await expect(canvas.getAllByText('Failed to connect').length).toBeGreaterThan(0);
    await expect(canvas.getAllByRole('button', { name: 'Edit' }).length).toBeGreaterThan(0);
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
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const zeroBadges = canvas.getAllByTestId('provider-bound-nodes-zero');
    await expect(zeroBadges.length).toBeGreaterThan(0);
    await expect(zeroBadges[0]!.className).toContain('waygate-pill');
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    search: 'nonexistent',
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [],
    error: '503: encryption key not configured',
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    providers: [
      STORY_PROVIDERS[0]!,
      {
        id: 9,
        name: 'unknown-dns-provider',
        kind: 'unknown-dns',
        category: 'dns',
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
})`,...C.input.parameters?.docs?.source}}}})))()}T();export{b as Empty,S as ErrorState,x as FilteredEmpty,C as ManyBoundNodesAndUnknownKind,y as MobileViewport,v as PopulatedWithPublicConfig,w as __namedExportsOrder};