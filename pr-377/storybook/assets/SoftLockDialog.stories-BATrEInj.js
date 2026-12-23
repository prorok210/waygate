import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DG-aBxzU.js";import{n as a,t as o}from"./http-response-BkOidJ8Q.js";import{n as s,t as c}from"./http-T9733LiY.js";import{n as l,t as u}from"./SoftLockDialog-6jhuhPAt.js";var d,f,p,m,h,g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),a(),s(),i(),l(),t(),{expect:d,fn:f,screen:p,userEvent:m,waitFor:h}=__STORYBOOK_MODULE_TEST__,g=r.meta({title:`Auth/SoftLockDialog`,component:u,parameters:{useMsw:!0},args:{open:!0,username:`admin-ops`,passkeysEnabled:!0,onUnlock:f(),onSignOut:f()}}),_=g.story({play:async()=>{let e=await p.findByRole(`dialog`);await h(()=>d(e).toBeVisible()),await d(p.getByText(`Session Locked`)).toBeVisible(),await d(p.getByRole(`button`,{name:/Sign Out/i})).toBeVisible()}}),v=g.story({args:{passkeysEnabled:!1},play:async()=>{await d(await p.findByText(`Session Locked`)).toBeVisible(),await d(p.queryByRole(`button`,{name:/Verify with Passkey/i})).toBeNull()}}),y=g.story({args:{passkeysEnabled:!1},beforeEach({msw:e}){e.use(c.post(`/api/v1/auth/login`,()=>o.json({code:`rate_limited`,error:`Too many authentication attempts`},{status:429,headers:{"Retry-After":`45`}})))},play:async()=>{await m.type(await p.findByLabelText(/Password/i),`wrong-pass-123`),await m.click(p.getByRole(`button`,{name:`Unlock Session`})),await d(await p.findByText(/Too many authentication attempts/i)).toBeVisible()}}),b=g.story({args:{passkeysEnabled:!1},beforeEach({msw:e}){e.use(c.post(`/api/v1/auth/login`,()=>o.json({authenticated:!1,totp_required:!0,challenge_token:`story-chal-1`})))},play:async()=>{await m.type(await p.findByLabelText(/Password/i),`synthetic-pass-123`),await m.click(p.getByRole(`button`,{name:`Unlock Session`})),await d(await p.findByLabelText(/2FA Code or Recovery Code/i)).toBeVisible()}}),x=g.story({globals:{viewport:{value:`mobile`,isRotated:!1}},play:async()=>{await d(await p.findByText(`Session Locked`)).toBeVisible()}}),S=g.story({globals:{locale:`ru`},play:async()=>{await d(await p.findByText(`Сессия заблокирована`)).toBeVisible(),await d(p.getByRole(`button`,{name:`Выйти`})).toBeVisible()}}),C=[`Default`,`WithoutPasskeys`,`RateLimited`,`TotpStep`,`Mobile`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(screen.getByText('Session Locked')).toBeVisible();
    await expect(screen.getByRole('button', { name: /Sign Out/i })).toBeVisible();
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    passkeysEnabled: false,
  },
  play: async () => {
    await expect(await screen.findByText('Session Locked')).toBeVisible();
    await expect(screen.queryByRole('button', { name: /Verify with Passkey/i })).toBeNull();
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    passkeysEnabled: false,
  },
  beforeEach({ msw }) {
    msw.use(
      http.post('/api/v1/auth/login', () =>
        HttpResponse.json(
          { code: 'rate_limited', error: 'Too many authentication attempts' },
          { status: 429, headers: { 'Retry-After': '45' } },
        ),
      ),
    );
  },
  play: async () => {
    await userEvent.type(await screen.findByLabelText(/Password/i), 'wrong-pass-123');
    await userEvent.click(screen.getByRole('button', { name: 'Unlock Session' }));
    await expect(await screen.findByText(/Too many authentication attempts/i)).toBeVisible();
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    passkeysEnabled: false,
  },
  beforeEach({ msw }) {
    msw.use(
      http.post('/api/v1/auth/login', () =>
        HttpResponse.json({
          authenticated: false,
          totp_required: true,
          challenge_token: 'story-chal-1',
        }),
      ),
    );
  },
  play: async () => {
    await userEvent.type(await screen.findByLabelText(/Password/i), 'synthetic-pass-123');
    await userEvent.click(screen.getByRole('button', { name: 'Unlock Session' }));
    await expect(await screen.findByLabelText(/2FA Code or Recovery Code/i)).toBeVisible();
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile', isRotated: false },
  },
  play: async () => {
    await expect(await screen.findByText('Session Locked')).toBeVisible();
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  play: async () => {
    await expect(await screen.findByText('Сессия заблокирована')).toBeVisible();
    await expect(screen.getByRole('button', { name: 'Выйти' })).toBeVisible();
  },
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{_ as Default,x as Mobile,y as RateLimited,S as RussianLocale,b as TotpStep,v as WithoutPasskeys,C as __namedExportsOrder};