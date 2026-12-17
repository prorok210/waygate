import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{t as r}from"./react-Dl6wxFMh.js";import{t as i}from"./jsx-runtime-DclU3Yl9.js";import{i as a,l as o,m as s,u as c}from"./fixtures-s7_lKReF.js";import{n as l,t as u}from"./XrayClientInboundsSection-Cy9Pzpcg.js";function d({initialConfig:e,savedConfig:t,node:n=a[0],chains:r=c}){let[i,o]=(0,f.useState)(e);return(0,p.jsx)(`div`,{className:`mx-auto max-w-4xl rounded-lg border border-line-hairline bg-surface`,children:(0,p.jsx)(u,{node:n,nodes:a,chains:r,coreConfig:i,savedCoreConfig:t,onChangeConfig:o})})}var f,p,m,h,g,_,v,y,b,x,S,C,w,T,E;function D(){return(D=e((()=>{n(),f=r(),s(),o(),l(),p=i(),t(),{expect:m,userEvent:h,within:g}=__STORYBOOK_MODULE_TEST__,_={title:`Nodes/XrayClientInboundsSection`,component:d,parameters:{layout:`padded`}},v={client_transport:`xhttp`,transit_transport:`xhttp`,direct_port:8443,transit_port:8444},y=a[0].core_config??v,b={args:{initialConfig:v,savedConfig:v,chains:[]}},x={args:{initialConfig:y,savedConfig:y},play:async({canvasElement:e})=>{let t=g(e);await h.click(t.getByTestId(`xray-inbound-edit-primary`));let n=await g(document.body).findByTestId(`xray-inbound-drawer-form`);await m(n).toBeVisible(),await m(g(n).getByLabelText(/Direct Port/i)).toBeVisible()}},S={args:{initialConfig:{...y,client_inbounds:[...y.client_inbounds??[],{tag:`grpc-alt`,label:`gRPC Fallback`,enabled:!0,port:2083,transport:`grpc`,grpc_service_name:`waygate-grpc`,security_mode:`reality`,reality_sni:`grpc.example.com`,behind_sni_mux:!1},{tag:`legacy-ws`,label:`Maintenance`,enabled:!1,port:2087,transport:`ws`,security_mode:`none`,none_listen_addr:`127.0.0.1`,cdn_host:`legacy.example.com`,cdn_port:443,behind_sni_mux:!1}]},savedConfig:y}},C={args:{initialConfig:y,savedConfig:y},play:async({canvasElement:e})=>{let t=g(e).getByTestId(`xray-add-inbound-btn`);await h.click(t);let n=await g(document.body).findByTestId(`xray-inbound-drawer-form`);await m(n).toBeVisible();let r=g(n).getByLabelText(/Listen Port/i);await m(r.value).toBe(`2083`)}},w={args:{initialConfig:y,savedConfig:y},play:async({canvasElement:e})=>{let t=g(e);await h.click(t.getByTestId(`xray-inbound-edit-vision-2443`));let n=await g(document.body).findByTestId(`xray-inbound-drawer-form`);await m(g(n).getByLabelText(/Inbound Tag/i)).toBeDisabled(),await h.click(g(n).getByRole(`switch`,{name:/Inbound Enabled/i})),await m(g(n).getByText(/de-direct-vision/)).toBeVisible()}},T={globals:{lang:`ru`},args:{initialConfig:S.args?.initialConfig??y,savedConfig:y}},E=[`PrimaryOnly`,`EditPrimaryDrawerInteractive`,`PopulatedWithDraftAndBound`,`CreateDrawerInteractive`,`EditBoundDrawerInteractive`,`RussianLocale`],b.parameters={...b.parameters,docs:{...b.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: EMPTY_CFG,
    savedConfig: EMPTY_CFG,
    chains: [],
  },
}`,...b.parameters?.docs?.source}}},x.parameters={...x.parameters,docs:{...x.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-inbound-edit-primary'));
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    await expect(within(drawer).getByLabelText(/Direct Port/i)).toBeVisible();
  },
}`,...x.parameters?.docs?.source}}},S.parameters={...S.parameters,docs:{...S.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: {
      ...POPULATED_SAVED,
      client_inbounds: [
        ...((POPULATED_SAVED.client_inbounds as unknown[]) ?? []),
        {
          tag: 'grpc-alt',
          label: 'gRPC Fallback',
          enabled: true,
          port: 2083,
          transport: 'grpc',
          grpc_service_name: 'waygate-grpc',
          security_mode: 'reality',
          reality_sni: 'grpc.example.com',
          behind_sni_mux: false,
        },
        {
          tag: 'legacy-ws',
          label: 'Maintenance',
          enabled: false,
          port: 2087,
          transport: 'ws',
          security_mode: 'none',
          none_listen_addr: '127.0.0.1',
          cdn_host: 'legacy.example.com',
          cdn_port: 443,
          behind_sni_mux: false,
        },
      ],
    },
    savedConfig: POPULATED_SAVED,
  },
}`,...S.parameters?.docs?.source}}},C.parameters={...C.parameters,docs:{...C.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const addBtn = canvas.getByTestId('xray-add-inbound-btn');
    await userEvent.click(addBtn);
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    const portInput = within(drawer).getByLabelText(/Listen Port/i) as HTMLInputElement;
    await expect(portInput.value).toBe('2083');
  },
}`,...C.parameters?.docs?.source}}},w.parameters={...w.parameters,docs:{...w.parameters?.docs,source:{originalSource:`{
  args: {
    initialConfig: POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-inbound-edit-vision-2443'));
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(within(drawer).getByLabelText(/Inbound Tag/i)).toBeDisabled();
    await userEvent.click(within(drawer).getByRole('switch', { name: /Inbound Enabled/i }));
    await expect(within(drawer).getByText(/de-direct-vision/)).toBeVisible();
  },
}`,...w.parameters?.docs?.source}}},T.parameters={...T.parameters,docs:{...T.parameters?.docs,source:{originalSource:`{
  globals: { lang: 'ru' },
  args: {
    initialConfig: PopulatedWithDraftAndBound.args?.initialConfig ?? POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
}`,...T.parameters?.docs?.source}}}})))()}D();export{C as CreateDrawerInteractive,w as EditBoundDrawerInteractive,x as EditPrimaryDrawerInteractive,S as PopulatedWithDraftAndBound,b as PrimaryOnly,T as RussianLocale,E as __namedExportsOrder,_ as default};