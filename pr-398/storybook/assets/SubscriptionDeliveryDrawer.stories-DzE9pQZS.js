import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BZExU-2b.js";import{i as a,r as o,t as s}from"./handlers-Darzjgl6.js";import{_ as c,a as l,d as u,m as d,v as f,y as p}from"./fixtures-tQGdcdEY.js";import{n as m,t as h}from"./SubscriptionDeliveryDrawer-DOMTQkJL.js";var g,_,v,y,b,x,S,C,w,T;function E(){return(E=e((()=>{n(),c(),p(),u(),o(),i(),m(),t(),{expect:g,fn:_,screen:v,waitFor:y,within:b}=__STORYBOOK_MODULE_TEST__,x=d[0],S=r.meta({title:`Subscriptions/SubscriptionDeliveryDrawer`,component:h,parameters:{useMsw:!0},args:{open:!0,onOpenChange:_(),subscriptionId:x.id,initialSubscription:x,chains:f,nodes:l,onEditSubscription:_()},beforeEach({msw:e}){a(),e.use(...s)}}),C=S.story({play:async({userEvent:e})=>{let t=await v.findByRole(`dialog`);await e.click(b(t).getByRole(`button`,{name:/Rotate Token/i}));let n=await v.findByRole(`alertdialog`);await g(b(n).getByRole(`radio`,{name:/Revoke & reissue credentials \+ subscription link/i})).toBeChecked(),await g(b(n).getByRole(`radio`,{name:/Rotate subscription link only/i})).not.toBeChecked(),await y(async()=>{await g(b(n).getByRole(`button`,{name:`Revoke & Reissue`})).toBeVisible()})}}),w=S.story({globals:{locale:`ru`},play:async({userEvent:e})=>{let t=await v.findByRole(`dialog`);await e.click(b(t).getByRole(`button`,{name:/Обновить токен/i}));let n=await v.findByRole(`alertdialog`);await g(b(n).getByRole(`radio`,{name:/Отозвать и перевыпустить учётные данные \+ ссылку/i})).toBeChecked(),await g(b(n).getByRole(`radio`,{name:/Обновить только ссылку подписки/i})).not.toBeChecked(),await y(async()=>{await g(b(n).getByRole(`button`,{name:`Отозвать и перевыпустить`})).toBeVisible()})}}),T=[`RotateTokenTwoModeDialog`,`RotateTokenTwoModeDialogRussian`],C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const drawer = await screen.findByRole('dialog');
    await userEvent.click(within(drawer).getByRole('button', { name: /Rotate Token/i }));
    const alertDialog = await screen.findByRole('alertdialog');
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Revoke & reissue credentials \\+ subscription link/i,
      }),
    ).toBeChecked();
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Rotate subscription link only/i,
      }),
    ).not.toBeChecked();
    await waitFor(async () => {
      await expect(within(alertDialog).getByRole('button', { name: 'Revoke & Reissue' })).toBeVisible();
    });
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ userEvent }) => {
    const drawer = await screen.findByRole('dialog');
    await userEvent.click(within(drawer).getByRole('button', { name: /Обновить токен/i }));
    const alertDialog = await screen.findByRole('alertdialog');
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Отозвать и перевыпустить учётные данные \\+ ссылку/i,
      }),
    ).toBeChecked();
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Обновить только ссылку подписки/i,
      }),
    ).not.toBeChecked();
    await waitFor(async () => {
      await expect(
        within(alertDialog).getByRole('button', { name: 'Отозвать и перевыпустить' }),
      ).toBeVisible();
    });
  },
})`,...w.input.parameters?.docs?.source}}}})))()}E();export{C as RotateTokenTwoModeDialog,w as RotateTokenTwoModeDialogRussian,T as __namedExportsOrder};