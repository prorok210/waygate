import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-D38EIYNc.js";import{N as a,O as o}from"./queryKeys-CCzwR8H3.js";import{r as s,t as c}from"./StepUpDialog-D9gH13bH.js";var l,u,d,f,p,m,h,g,_,v,y;function b(){return(b=e((()=>{n(),i(),o(),s(),t(),{expect:l,fn:u,screen:d,waitFor:f}=__STORYBOOK_MODULE_TEST__,p=r.meta({title:`Auth/StepUpDialog`,component:c,args:{open:!0,requiresTotp:!1,username:`ops-admin`,onVerify:u(async()=>({ok:!0,step_up_expires_at:`2026-12-22T03:30:00Z`,elevated_until:`2026-12-22T03:30:00Z`,elevated_seconds_remaining:600})),onSuccess:u(),onCancel:u()}}),m=p.story({play:async({userEvent:e,args:t})=>{let n=await d.findByRole(`dialog`);await f(()=>l(n).toBeVisible());let r=d.getByLabelText(/Current Password/i);await e.type(r,`ExampleStrongPass!123`),await e.click(d.getByRole(`button`,{name:/Verify & Continue/i})),await f(()=>l(t.onSuccess).toHaveBeenCalledTimes(1))}}),h=p.story({args:{requiresTotp:!0},play:async({userEvent:e,args:t})=>{let n=await d.findByRole(`dialog`);await f(()=>l(n).toBeVisible()),await e.type(d.getByLabelText(/Current Password/i),`ExampleStrongPass!123`),await e.type(d.getByLabelText(/2FA Code or Recovery Code/i),`123456`),await e.click(d.getByRole(`button`,{name:/Verify & Continue/i})),await f(()=>l(t.onSuccess).toHaveBeenCalledTimes(1))}}),g=p.story({args:{onVerify:u(async()=>{throw new a({status:400,code:`invalid_credentials`,error:`invalid current password`})})},play:async({userEvent:e})=>{let t=await d.findByRole(`dialog`);await f(()=>l(t).toBeVisible()),await e.type(d.getByLabelText(/Current Password/i),`wrong-password`),await e.click(d.getByRole(`button`,{name:/Verify & Continue/i})),await l(await d.findByText(/Invalid current password/i)).toBeVisible()}}),_=p.story({args:{passkeysAvailable:!0,onPasskeyVerify:u(async()=>({ok:!0,step_up_expires_at:`2026-12-22T03:30:00Z`,elevated_until:`2026-12-22T03:30:00Z`,elevated_seconds_remaining:600}))},play:async({userEvent:e,args:t})=>{let n=await d.findByRole(`dialog`);await f(()=>l(n).toBeVisible()),await e.click(d.getByRole(`button`,{name:/Verify with Passkey/i})),await f(()=>l(t.onSuccess).toHaveBeenCalledTimes(1))}}),v=p.story({globals:{locale:`ru`},args:{requiresTotp:!0},play:async()=>{await l(await d.findByText(`Подтверждение личности оператора`)).toBeVisible(),await l(d.getByText(/Подтверждение действует 10 минут/i)).toBeVisible()}}),y=[`PasswordOnly`,`WithTwoFactor`,`InvalidPasswordError`,`WithPasskey`,`RussianLocale`],m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent, args }) => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    const passwordInput = screen.getByLabelText(/Current Password/i);
    await userEvent.type(passwordInput, 'ExampleStrongPass!123');
    await userEvent.click(screen.getByRole('button', { name: /Verify & Continue/i }));
    await waitFor(() => expect(args.onSuccess).toHaveBeenCalledTimes(1));
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    requiresTotp: true,
  },
  play: async ({ userEvent, args }) => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await userEvent.type(screen.getByLabelText(/Current Password/i), 'ExampleStrongPass!123');
    await userEvent.type(screen.getByLabelText(/2FA Code or Recovery Code/i), '123456');
    await userEvent.click(screen.getByRole('button', { name: /Verify & Continue/i }));
    await waitFor(() => expect(args.onSuccess).toHaveBeenCalledTimes(1));
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    onVerify: fn(async () => {
      throw new ApiError({
        status: 400,
        code: 'invalid_credentials',
        error: 'invalid current password',
      });
    }),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await userEvent.type(screen.getByLabelText(/Current Password/i), 'wrong-password');
    await userEvent.click(screen.getByRole('button', { name: /Verify & Continue/i }));
    await expect(await screen.findByText(/Invalid current password/i)).toBeVisible();
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    passkeysAvailable: true,
    onPasskeyVerify: fn(async () => ({
      ok: true,
      step_up_expires_at: '2026-12-22T03:30:00Z',
      elevated_until: '2026-12-22T03:30:00Z',
      elevated_seconds_remaining: 600,
    })),
  },
  play: async ({ userEvent, args }) => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await userEvent.click(screen.getByRole('button', { name: /Verify with Passkey/i }));
    await waitFor(() => expect(args.onSuccess).toHaveBeenCalledTimes(1));
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    requiresTotp: true,
  },
  play: async () => {
    await expect(await screen.findByText('Подтверждение личности оператора')).toBeVisible();
    await expect(screen.getByText(/Подтверждение действует 10 минут/i)).toBeVisible();
  },
})`,...v.input.parameters?.docs?.source}}}})))()}b();export{g as InvalidPasswordError,m as PasswordOnly,v as RussianLocale,_ as WithPasskey,h as WithTwoFactor,y as __namedExportsOrder};