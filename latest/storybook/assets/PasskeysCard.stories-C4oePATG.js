import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{n as s,t as c}from"./useQuery-Crmk3pl2.js";import{H as l,U as ee}from"./query-D544UFj1.js";import{n as te,t as u}from"./useMutation-DI-uwsxZ.js";import{Dt as d,Gt as ne,Jt as f,L as p,g as m,mt as h,t as g,wt as _}from"./ui-BSvTms5n.js";import{B as v,H as y,Ii as b,O as x,k as S,m as C,ms as re,ps as ie,qo as w,t as T}from"./i18n-DuareVkV.js";import{i as E,o as ae,t as D}from"./auth-B_m5gEMt.js";import{n as oe,t as O}from"./http-response-BkOidJ8Q.js";import{n as se,t as k}from"./http-T9733LiY.js";import{n as ce,t as le}from"./delay-By76GLbV.js";import{r as ue,t as A}from"./handlers-B17JGa8X.js";import{P as j,d as de,k as fe,n as M,o as N}from"./queryKeys-ViAGOQu0.js";import{a as pe,i as me,t as he}from"./webauthn-CaETX1gG.js";import{a as ge,i as P,n as _e,r as F,t as ve}from"./account.mutations-DzJtwvzp.js";function ye(){let{passkeysEnabled:e,setPasskeysCount:t}=ae(),{toast:n}=ne(),{t:r}=C(),i=ee(),a=pe(),[o,c]=(0,I.useState)(``),[l,u]=(0,I.useState)(void 0),[d,f]=(0,I.useState)(void 0),[p,m]=(0,I.useState)(!1),[h,g]=(0,I.useState)(null),_=s(P.passkeys()),v=te(ve.deletePasskey()),y=_.data?.items??[],b=(0,I.useCallback)(e=>{c(e),u(void 0),f(void 0)},[]),x=(0,I.useCallback)(async()=>{if(p||!a||!e)return;let s=o.trim();if(s.length===0)u(r(`account.passkeys.labelRequired`));else if(Array.from(s).length>64)u(r(`account.passkeys.labelTooLong`));else{m(!0),u(void 0),f(void 0);try{let e=await F.beginPasskeyRegister(),a=await he(e.options),o=await F.finishPasskeyRegister({challenge_token:e.challenge_token,label:s,credential:a});c(``);try{let e=await i.fetchQuery({...P.passkeys(),staleTime:0});t(e.items.length)}catch{i.invalidateQueries({queryKey:M.passkeys()})}i.invalidateQueries({queryKey:N.me()}),n({severity:`success`,title:r(`account.passkeys.addedToastTitle`),description:r(`account.passkeys.addedToastDescription`,{label:o.label})})}catch(e){me(e)?f(r(`account.passkeys.cancelledError`)):e instanceof j?f(e.code===`passkey_limit_reached`?r(`account.passkeys.limitReachedError`):e.code===`passkeys_disabled`?r(`account.passkeys.disabledError`):e.code===`invalid_label`?r(`account.passkeys.labelRequired`):e.code===`invalid_challenge`?r(`auth.passkeyInvalidChallenge`):r(`account.passkeys.registerFallbackError`)):f(r(`account.passkeys.registerFallbackError`))}finally{m(!1)}}},[a,o,e,i,p,t,r,n]),S=(0,I.useCallback)(async()=>{if(!h)return;let e=h;f(void 0);try{await v.mutateAsync(e.id),g(null);try{let e=await i.fetchQuery({...P.passkeys(),staleTime:0});t(e.items.length)}catch{i.invalidateQueries({queryKey:M.passkeys()})}i.invalidateQueries({queryKey:N.me()}),n({severity:`info`,title:r(`account.passkeys.removedToastTitle`),description:r(`account.passkeys.removedToastDescription`,{label:e.label})})}catch(e){g(null),f(e instanceof j&&e.code===`passkeys_disabled`?r(`account.passkeys.disabledError`):r(`account.passkeys.removeFallbackError`))}},[v,h,i,t,r,n]);return{items:y,isLoading:_.isLoading,isError:_.isError,refetch:()=>void _.refetch(),browserSupported:a,passkeysEnabled:e,label:o,labelError:l,actionError:d,registering:p,pendingDelete:h,isDeleting:v.isPending,handleLabelChange:b,handleAddPasskey:x,requestDelete:g,cancelDelete:()=>g(null),handleConfirmDelete:S}}var I;function L(){return(L=e((()=>{I=a(),u(),c(),l(),fe(),de(),g(),T(),D(),_e(),ge()})))()}function be(){let{t:e}=C(),t=ye(),n=e=>{e.preventDefault(),t.handleAddPasskey()},r=t.browserSupported&&t.passkeysEnabled;return(0,R.jsxs)(`section`,{"aria-labelledby":`passkeys-heading`,className:`waygate-card flex flex-col gap-4 rounded-xl border border-line-hairline bg-surface p-5`,children:[(0,R.jsx)(`header`,{className:`flex flex-wrap items-start justify-between gap-3`,children:(0,R.jsxs)(`div`,{className:`flex items-start gap-3`,children:[(0,R.jsx)(`span`,{"aria-hidden":`true`,className:`mt-0.5 grid size-8 shrink-0 place-items-center rounded-md bg-capsule text-accent-signal`,children:(0,R.jsx)(w,{size:16})}),(0,R.jsxs)(`div`,{className:`flex flex-col gap-0.5`,children:[(0,R.jsx)(`h2`,{id:`passkeys-heading`,className:`type-heading-card text-fg`,children:e(`account.passkeys.heading`)}),(0,R.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`account.passkeys.description`)})]})]})}),t.browserSupported?t.passkeysEnabled?null:(0,R.jsx)(v,{severity:`info`,message:e(`account.passkeys.disabledNotice`)}):(0,R.jsx)(v,{severity:`info`,message:e(`account.passkeys.unsupportedNotice`)}),t.actionError?(0,R.jsx)(v,{severity:`error`,message:t.actionError}):null,r?(0,R.jsxs)(`form`,{onSubmit:n,className:`flex flex-col gap-3 sm:flex-row sm:items-end`,noValidate:!0,children:[(0,R.jsx)(`div`,{className:`min-w-0 flex-1`,children:(0,R.jsx)(x,{id:`passkey-label-input`,label:e(`account.passkeys.addLabel`),error:t.labelError,children:(0,R.jsx)(S,{id:`passkey-label-input`,name:`passkey_label`,value:t.label,maxLength:64,placeholder:e(`account.passkeys.addPlaceholder`),disabled:t.registering,hasError:!!t.labelError,onChange:e=>t.handleLabelChange(e.target.value)})})}),(0,R.jsx)(b,{type:`submit`,variant:`primary`,size:`md`,loading:t.registering,disabled:t.registering,className:`min-h-10 shrink-0`,leftIcon:(0,R.jsx)(w,{size:15}),children:t.registering?e(`account.passkeys.addingButton`):e(`account.passkeys.addButton`)})]}):null,t.isLoading?(0,R.jsxs)(`div`,{className:`flex flex-col gap-2`,children:[(0,R.jsx)(d,{variant:`text`,className:`h-12 w-full`}),(0,R.jsx)(d,{variant:`text`,className:`h-12 w-full`})]}):t.isError?(0,R.jsx)(v,{severity:`error`,message:e(`account.passkeys.loadError`),action:{label:e(`account.retry`),onClick:t.refetch}}):t.items.length===0?(0,R.jsx)(p,{title:e(`account.passkeys.emptyTitle`),description:e(`account.passkeys.emptyDescription`)}):(0,R.jsx)(`ul`,{className:`flex flex-col divide-y divide-line-hairline rounded-lg border border-line-hairline bg-canvas/40`,children:t.items.map(n=>(0,R.jsxs)(`li`,{"data-testid":`passkey-row-${n.id}`,className:`flex flex-col justify-between gap-3 p-3.5 sm:flex-row sm:items-center`,children:[(0,R.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1.5`,children:[(0,R.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,R.jsx)(`span`,{className:`truncate font-medium text-fg`,children:n.label}),(0,R.jsx)(m,{variant:n.backup_state?`active`:`muted`,label:n.backup_state?e(`account.passkeys.syncedBadge`):n.backup_eligible?e(`account.passkeys.syncEligibleBadge`):e(`account.passkeys.deviceBoundBadge`)}),(n.transports??[]).map(e=>(0,R.jsx)(y,{size:`sm`,className:`bg-capsule text-fg-muted`,children:e},e))]}),(0,R.jsxs)(`div`,{className:`flex flex-wrap items-center gap-x-4 gap-y-1 text-fg-muted type-meta`,children:[(0,R.jsxs)(`span`,{children:[e(`account.passkeys.createdPrefix`),`: `,h(n.created_at)]}),(0,R.jsxs)(`span`,{children:[e(`account.passkeys.lastUsedPrefix`),`:`,` `,n.last_used_at?h(n.last_used_at):e(`account.passkeys.neverUsed`)]})]})]}),(0,R.jsx)(b,{type:`button`,variant:`danger-ghost`,size:`sm`,className:`min-h-9 shrink-0 self-start sm:self-center`,"aria-label":e(`account.passkeys.removeAria`,{label:n.label}),leftIcon:(0,R.jsx)(ie,{size:14}),onClick:()=>t.requestDelete(n),children:e(`account.passkeys.removeButton`)})]},n.id))}),(0,R.jsx)(f,{open:!!t.pendingDelete,onOpenChange:e=>{e||t.cancelDelete()},variant:`destructive`,title:e(`account.passkeys.removeDialog.title`),description:e(`account.passkeys.removeDialog.description`,{label:t.pendingDelete?.label??``}),confirmLabel:e(`account.passkeys.removeDialog.confirmLabel`),cancelLabel:e(`account.cancel`),loading:t.isDeleting,onConfirm:()=>void t.handleConfirmDelete()})]})}var R;function z(){return(z=e((()=>{_(),g(),re(),T(),L(),R=o()})))()}var B,V,H,U,W,G,K,q,J,Y,X,Z,Q;function $(){return($=e((()=>{n(),oe(),ce(),se(),i(),ue(),D(),z(),B=o(),t(),{expect:V}=__STORYBOOK_MODULE_TEST__,H=r.meta({title:`Account/PasskeysCard`,component:be,parameters:{useMsw:!0},beforeEach({msw:e}){e.use(...A)},decorators:[e=>(0,B.jsx)(E,{skipInitialBoot:!0,initialAdmin:{id:1,username:`admin-ops`,role:`owner`,totp_enabled:!0},initialPasskeysEnabled:!0,initialPasskeysCount:2,children:(0,B.jsx)(e,{})})]}),U=H.story({play:async({canvas:e})=>{await V(await e.findByText(`Work Laptop (Touch ID)`)).toBeVisible(),await V(e.getByText(`YubiKey 5 NFC`)).toBeVisible(),await V(e.getByText(`Synced`)).toBeVisible(),await V(e.getByText(`Device-bound`)).toBeVisible()}}),W=H.story({beforeEach({msw:e}){e.use(k.get(`/api/v1/auth/passkeys`,()=>O.json({items:[]})),...A)},play:async({canvas:e})=>{await V(await e.findByText(`No passkeys registered`)).toBeVisible()}}),G=H.story({decorators:[e=>(0,B.jsx)(E,{skipInitialBoot:!0,initialAdmin:{id:1,username:`admin-ops`,role:`owner`,totp_enabled:!0},initialPasskeysEnabled:!1,children:(0,B.jsx)(e,{})})],beforeEach({msw:e}){e.use(k.get(`/api/v1/auth/passkeys`,()=>O.json({items:[]})),...A)},play:async({canvas:e})=>{await V(await e.findByText(/Passkeys are not configured/i)).toBeVisible()}}),K=H.story({beforeEach({msw:e}){e.use(k.get(`/api/v1/auth/passkeys`,()=>O.json({items:[{id:3,label:`Cloud Keychain (Pending Sync)`,transports:[`internal`,`hybrid`],backup_eligible:!0,backup_state:!1,aaguid:`00000000-0000-0000-0000-000000000000`,created_at:`2026-12-20T10:00:00Z`,last_used_at:null}]})),...A)},play:async({canvas:e})=>{await V(await e.findByText(`Cloud Keychain (Pending Sync)`)).toBeVisible(),await V(e.getByText(`Sync-eligible`)).toBeVisible()}}),q=H.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(k.get(`/api/v1/auth/passkeys`,async()=>(await le(`infinite`),O.json({items:[]}))),...A)},play:async({canvas:e})=>{await V(e.getByText(`Passkeys (FIDO2 / WebAuthn)`)).toBeVisible()}}),J=H.story({beforeEach({msw:e}){e.use(k.get(`/api/v1/auth/passkeys`,()=>O.json({code:`internal_error`,error:`Database unavailable`},{status:500})),...A)},play:async({canvas:e})=>{await V(await e.findByRole(`button`,{name:`Retry`})).toBeVisible()}}),Y=H.story({beforeEach({msw:e}){e.use(k.get(`/api/v1/auth/passkeys`,()=>O.json({items:[{id:4,label:`Primary Hardware Security Key For Production Control Plane Cluster`,transports:[`usb`,`nfc`,`ble`],backup_eligible:!1,backup_state:!1,aaguid:`00000000-0000-0000-0000-000000000000`,created_at:`2026-12-20T10:00:00Z`,last_used_at:`2026-12-22T18:30:00Z`}]})),...A)},play:async({canvas:e})=>{await V(await e.findByText(`Primary Hardware Security Key For Production Control Plane Cluster`)).toBeVisible()}}),X=H.story({globals:{viewport:{value:`mobile`,isRotated:!1}},play:async({canvas:e})=>{await V(await e.findByText(`Work Laptop (Touch ID)`)).toBeVisible()}}),Z=H.story({globals:{locale:`ru`},play:async({canvas:e})=>{await V(await e.findByText(`Ключи доступа (FIDO2 / WebAuthn)`)).toBeVisible(),await V(await e.findByText(`Синхронизируемый`)).toBeVisible()}}),Q=[`Default`,`Empty`,`DisabledOnServer`,`SyncEligible`,`Loading`,`ApiError`,`LongLabel`,`Mobile`,`RussianLocale`],U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Work Laptop (Touch ID)')).toBeVisible();
    await expect(canvas.getByText('YubiKey 5 NFC')).toBeVisible();
    await expect(canvas.getByText('Synced')).toBeVisible();
    await expect(canvas.getByText('Device-bound')).toBeVisible();
  },
})`,...U.input.parameters?.docs?.source}}},W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', () => HttpResponse.json({ items: [] })),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('No passkeys registered')).toBeVisible();
  },
})`,...W.input.parameters?.docs?.source}}},G.input.parameters={...G.input.parameters,docs:{...G.input.parameters?.docs,source:{originalSource:`meta.story({
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true }}
        initialPasskeysEnabled={false}
      >
        <Story />
      </AuthProvider>
    ),
  ],
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', () => HttpResponse.json({ items: [] })),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(/Passkeys are not configured/i)).toBeVisible();
  },
})`,...G.input.parameters?.docs?.source}}},K.input.parameters={...K.input.parameters,docs:{...K.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', () =>
        HttpResponse.json({
          items: [
            {
              id: 3,
              label: 'Cloud Keychain (Pending Sync)',
              transports: ['internal', 'hybrid'],
              backup_eligible: true,
              backup_state: false,
              aaguid: '00000000-0000-0000-0000-000000000000',
              created_at: '2026-12-20T10:00:00Z',
              last_used_at: null,
            },
          ],
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Cloud Keychain (Pending Sync)')).toBeVisible();
    await expect(canvas.getByText('Sync-eligible')).toBeVisible();
  },
})`,...K.input.parameters?.docs?.source}}},q.input.parameters={...q.input.parameters,docs:{...q.input.parameters?.docs,source:{originalSource:`meta.story({
  parameters: { skipQuerySettle: true },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', async () => {
        await delay('infinite');
        return HttpResponse.json({ items: [] });
      }),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('Passkeys (FIDO2 / WebAuthn)')).toBeVisible();
  },
})`,...q.input.parameters?.docs?.source}}},J.input.parameters={...J.input.parameters,docs:{...J.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', () =>
        HttpResponse.json({ code: 'internal_error', error: 'Database unavailable' }, { status: 500 }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('button', { name: 'Retry' })).toBeVisible();
  },
})`,...J.input.parameters?.docs?.source}}},Y.input.parameters={...Y.input.parameters,docs:{...Y.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', () =>
        HttpResponse.json({
          items: [
            {
              id: 4,
              label: 'Primary Hardware Security Key For Production Control Plane Cluster',
              transports: ['usb', 'nfc', 'ble'],
              backup_eligible: false,
              backup_state: false,
              aaguid: '00000000-0000-0000-0000-000000000000',
              created_at: '2026-12-20T10:00:00Z',
              last_used_at: '2026-12-22T18:30:00Z',
            },
          ],
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(
      await canvas.findByText('Primary Hardware Security Key For Production Control Plane Cluster'),
    ).toBeVisible();
  },
})`,...Y.input.parameters?.docs?.source}}},X.input.parameters={...X.input.parameters,docs:{...X.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile', isRotated: false },
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Work Laptop (Touch ID)')).toBeVisible();
  },
})`,...X.input.parameters?.docs?.source}}},Z.input.parameters={...Z.input.parameters,docs:{...Z.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Ключи доступа (FIDO2 / WebAuthn)')).toBeVisible();
    await expect(await canvas.findByText('Синхронизируемый')).toBeVisible();
  },
})`,...Z.input.parameters?.docs?.source}}}})))()}$();export{J as ApiError,U as Default,G as DisabledOnServer,W as Empty,q as Loading,Y as LongLabel,X as Mobile,Z as RussianLocale,K as SyncEligible,Q as __namedExportsOrder};