import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{ft as r,gt as i,n as a,pt as o,t as s}from"./preview-BEnGyhGl.js";import{o as c}from"./ipUtils-D5JW_BO9.js";import{t as l}from"./ip-DZsGMo-K.js";import{n as u,t as d}from"./IPHealthCard-DS6TgstF.js";var f,p,m,h,g,_,v,y,b,x;function S(){return(S=e((()=>{n(),s(),l(),i(),u(),t(),{expect:f}=__STORYBOOK_MODULE_TEST__,p=c(r,o),m=c(r.filter(e=>e.ok),[]),h=c([],[]),g=a.meta({title:`Overview/IPHealthCard`,component:d,args:{summary:p}}),_=g.story({play:async({canvas:e})=>{await f(e.getByText(`exit-us-03`)).toBeVisible(),await f(e.getByText(/#801/)).toBeVisible(),await f(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument()}}),v=g.story({args:{summary:m}}),y=g.story({args:{summary:h}}),b=g.story({globals:{locale:`ru`}}),x=[`MixedFailingAndActiveRotation`,`AllHealthy`,`NoChecksRecorded`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByText('exit-us-03')).toBeVisible();
    await expect(canvas.getByText(/#801/)).toBeVisible();
    await expect(canvas.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    summary: healthySummary,
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    summary: emptySummary,
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...b.input.parameters?.docs?.source}}}})))()}S();export{v as AllHealthy,_ as MixedFailingAndActiveRotation,y as NoChecksRecorded,b as RussianLocale,x as __namedExportsOrder};