import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DnNN5Jpp.js";import{i as a,r as o,t as s}from"./handlers-C3NKRFeP.js";import{a as c,d as l}from"./fixtures-DTO4psrU.js";import{i as u,n as d,s as f}from"./fixturesEntities-CB7tmBz9.js";import{n as p,t as m}from"./SubscriptionDeliveryDrawer-DAQJVLMp.js";var h,g,_,v,y,b,x,S,C,w;function T(){return(T=e((()=>{n(),f(),l(),o(),i(),p(),t(),{expect:h,fn:g,screen:_,waitFor:v,within:y}=__STORYBOOK_MODULE_TEST__,b=u[0],x=r.meta({title:`Subscriptions/SubscriptionDeliveryDrawer`,component:m,parameters:{useMsw:!0},args:{open:!0,onOpenChange:g(),subscriptionId:b.id,initialSubscription:b,chains:d,nodes:c,onEditSubscription:g()},beforeEach({msw:e}){a(),e.use(...s)}}),S=x.story({play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(y(t).getByRole(`button`,{name:/Rotate Token/i}));let n=await _.findByRole(`alertdialog`);await h(y(n).getByRole(`radio`,{name:/Revoke & reissue credentials \+ subscription link/i})).toBeChecked(),await h(y(n).getByRole(`radio`,{name:/Rotate subscription link only/i})).not.toBeChecked(),await v(async()=>{await h(y(n).getByRole(`button`,{name:`Revoke & Reissue`})).toBeVisible()})}}),C=x.story({globals:{locale:`ru`},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(y(t).getByRole(`button`,{name:/Обновить токен/i}));let n=await _.findByRole(`alertdialog`);await h(y(n).getByRole(`radio`,{name:/Отозвать и перевыпустить учётные данные \+ ссылку/i})).toBeChecked(),await h(y(n).getByRole(`radio`,{name:/Обновить только ссылку подписки/i})).not.toBeChecked(),await v(async()=>{await h(y(n).getByRole(`button`,{name:`Отозвать и перевыпустить`})).toBeVisible()})}}),w=[`RotateTokenTwoModeDialog`,`RotateTokenTwoModeDialogRussian`],S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...C.input.parameters?.docs?.source}}}})))()}T();export{S as RotateTokenTwoModeDialog,C as RotateTokenTwoModeDialogRussian,w as __namedExportsOrder};