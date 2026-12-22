import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CzKw292N.js";import{n as a,t as o}from"./NodeSyncDnsOnSaveField-DiWFt0K_.js";var s,c,l,u,d,f,p,m,h;function g(){return(g=e((()=>{n(),i(),a(),t(),{expect:s,fn:c,within:l}=__STORYBOOK_MODULE_TEST__,u=r.meta({title:`Nodes/NodeSyncDnsOnSaveField`,component:o,parameters:{layout:`padded`},args:{idPrefix:`story-node`,checked:!0,disabled:!1,onChange:c()}}),d=u.story({play:async({canvasElement:e})=>{let t=l(e).getByTestId(`story-node-sync-dns-on-save`);await s(t).toBeChecked(),await s(t).toBeEnabled()}}),f=u.story({args:{checked:!1},play:async({canvasElement:e})=>{let t=l(e).getByTestId(`story-node-sync-dns-on-save`);await s(t).not.toBeChecked(),await s(t).toBeEnabled()}}),p=u.story({args:{checked:!0,disabledReason:`IPv6 is configured, but Publish IPv6 is disabled. Enable it or set a public IPv4.`},play:async({canvasElement:e})=>{let t=l(e).getByTestId(`story-node-sync-dns-on-save`);await s(t).toBeDisabled(),await s(t).not.toBeChecked(),await s(e).toHaveTextContent(/Publish IPv6 is disabled/i)}}),m=u.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{let t=l(e);await s(e).toHaveTextContent(`Синхронизировать DNS при сохранении`),await s(t.getByTestId(`story-node-sync-dns-on-save`)).toBeChecked()}}),h=[`Checked`,`Unchecked`,`DisabledWithHint`,`RussianLocale`],d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const checkbox = canvas.getByTestId('story-node-sync-dns-on-save');
    await expect(checkbox).toBeChecked();
    await expect(checkbox).toBeEnabled();
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    checked: false,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const checkbox = canvas.getByTestId('story-node-sync-dns-on-save');
    await expect(checkbox).not.toBeChecked();
    await expect(checkbox).toBeEnabled();
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    checked: true,
    disabledReason: 'IPv6 is configured, but Publish IPv6 is disabled. Enable it or set a public IPv4.',
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const checkbox = canvas.getByTestId('story-node-sync-dns-on-save');
    await expect(checkbox).toBeDisabled();
    await expect(checkbox).not.toBeChecked();
    await expect(canvasElement).toHaveTextContent(/Publish IPv6 is disabled/i);
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvasElement).toHaveTextContent('Синхронизировать DNS при сохранении');
    await expect(canvas.getByTestId('story-node-sync-dns-on-save')).toBeChecked();
  },
})`,...m.input.parameters?.docs?.source}}}})))()}g();export{d as Checked,p as DisabledWithHint,m as RussianLocale,f as Unchecked,h as __namedExportsOrder};