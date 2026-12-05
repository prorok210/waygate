import { getIconA11yProps } from './types';
import type { IconProps } from './types';

function renderProtocolSvg(
  { size = 16, title, className, ...rest }: IconProps,
  children: React.ReactNode,
  viewBox = '0 0 24 24',
) {
  const a11y = getIconA11yProps({ ...rest, title });
  return (
    <svg
      width={size}
      height={size}
      viewBox={viewBox}
      fill="none"
      className={className ? `shrink-0 ${className}` : 'shrink-0'}
      {...a11y}
      {...rest}
    >
      {title ? <title>{title}</title> : null}
      {children}
    </svg>
  );
}

/** Xray / VLESS prism emblem. */
export function ProtocolVlessIcon(props: IconProps) {
  return renderProtocolSvg(
    props,
    <>
      <path fill="currentColor" d="M4.2 3.5h4.1l11.5 17h-4.1L4.2 3.5Z" />
      <path
        fill="currentColor"
        fillOpacity={0.72}
        d="M15.7 3.5h4.1l-5.6 8.2-2.05-3.02L15.7 3.5ZM4.2 20.5h4.1l3.55-5.18-2.05-3.02L4.2 20.5Z"
      />
    </>,
  );
}

/** Shadowsocks paper airplane emblem. */
export function ProtocolShadowsocksIcon(props: IconProps) {
  return renderProtocolSvg(
    props,
    <>
      <path
        fill="currentColor"
        d="M21.8 3.2 2.2 10.9c-.4.16-.4.74.02.88l6.2 2.15 10.4-8.1-8.2 9.4 6.5 4.2c.36.23.84.03.93-.39L22.3 3.7c.08-.37-.15-.65-.5-.5Z"
      />
      <path fill="currentColor" fillOpacity={0.72} d="M9.1 15.1v5.2c0 .44.54.65.84.33l3.1-3.3-3.94-2.23Z" />
    </>,
  );
}

/** V2Ray / VMess double-wing V emblem. */
export function ProtocolVmessIcon(props: IconProps) {
  return renderProtocolSvg(
    props,
    <>
      <path
        fill="currentColor"
        d="M2.8 4.5h3.8L12 15.8 17.4 4.5h3.8L13.5 20.2c-.56 1.18-2.44 1.18-3 0L2.8 4.5Z"
      />
      <path fill="currentColor" fillOpacity={0.68} d="M9.6 4.5h2l.4 1.8.4-1.8h2L12 10.5 9.6 4.5Z" />
    </>,
  );
}

/** Stylized Trojan horse & pedestal silhouette. */
export function ProtocolTrojanIcon(props: IconProps) {
  return renderProtocolSvg(
    props,
    <>
      <path
        fill="currentColor"
        d="M7 17.2C6.2 13.5 6.8 9.2 9.5 5.6L10.6 3.2l1.6 1.9c2 .3 4.2 1.4 6.4 3.8l-1.1 2.5c-1.7-.3-3.1-.8-4.1-1.2-1.1 1.5-.8 3.2.9 4.6 1.1.9 1.9 1.7 2.2 2.4H7Z"
      />
      <path fill="currentColor" d="M5.5 18.5h13v2h-13v-2Z" />
    </>,
  );
}

/** Official WireGuard dragon emblem (monochrome currentColor). */
export function ProtocolWireguardIcon(props: IconProps) {
  return renderProtocolSvg(
    props,
    <path
      fill="currentColor"
      d="M23.98 11.645S24.533 0 11.735 0C.418 0 .064 11.17.064 11.17S-1.6 24 11.997 24C25.04 24 23.98 11.645 23.98 11.645M8.155 7.576c2.4-1.47 5.469-.571 6.618 1.638c.218.419.246 1.063.108 1.503c-.477 1.516-1.601 2.366-3.145 2.728c.455-.39.817-.832.933-1.442a2.1 2.1 0 0 0-.364-1.677a2.14 2.14 0 0 0-2.465-.75c-.95.36-1.47 1.228-1.377 2.294c.087.99.839 1.632 2.245 1.876c-.21.111-.372.193-.53.281a5.113 5.113 0 0 0-1.644 1.43c-.143.192-.24.208-.458.075c-2.827-1.729-3.009-6.067.078-7.956zM6.04 18.258c-.455.116-.895.286-1.359.438c.227-1.532 2.021-2.943 3.539-2.782a3.91 3.91 0 0 0-.74 2.072c-.504.093-.98.155-1.44.272zM15.703 3.3c.448.017.898.01 1.347.02a2.324 2.324 0 0 1 .334.047l-.34.434c-.16.15-.341.296-.573.069c-.055-.055-.187-.042-.283-.044c-.447-.005-.894-.02-1.34-.003a8.323 8.323 0 0 0-1.154.118c-.072.013-.178.25-.146.338c.078.207.191.435.359.567c.619.49 1.277.928 1.9 1.413c.604.472 1.167.99 1.51 1.7c.446.928.46 1.9.267 2.877c-.322 1.63-1.147 2.98-2.483 3.962c-.538.395-1.205.62-1.821.903c-.543.25-1.1.465-1.644.712c-.98.446-1.53 1.51-1.369 2.615c.149 1.015 1.04 1.862 2.059 2.037c1.223.21 2.486-.586 2.785-1.83c.336-1.397-.423-2.646-1.845-3.024l-.256-.066c.38-.17.708-.291 1.012-.458c.253-.138.507-.278.761-.424c.264-.153.528-.311.791-.475c.15-.096.231-.096.36.014c.977.846 1.56 1.898 1.724 3.187c.27 2.135-.74 4.096-2.646 5.101c-2.948 1.555-6.557-.215-7.208-3.484c-.558-2.8 1.418-5.34 3.797-5.83c1.023-.211 1.958-.637 2.685-1.425c.47-.508.697-.944.775-1.141a3.165 3.165 0 0 0 .217-1.158c-.035-.347-.116-.689-.237-.992c-.248-.566-1.2-1.466-1.435-1.656l-2.24-1.754c-.079-.065-.168-.06-.36-.047c-.23.016-.815.048-1.067-.018c.204-.155.76-.38 1-.56c-.726-.49-1.554-.314-2.315-.46c.176-.328 1.046-.831 1.353-1.022c.983-.615 2.012-1.161 3.061-1.656c1.157-.542 2.37-.938 3.593-1.306z"
    />,
  );
}

/** SOCKS5 proxy hop tunnel icon. */
export function ProtocolSocksIcon(props: IconProps) {
  return renderProtocolSvg(
    props,
    <g stroke="currentColor" strokeWidth={1.9} strokeLinecap="round" strokeLinejoin="round">
      <path d="M3 12h3.5" />
      <path d="M12 6.8 17.2 12 12 17.2 6.8 12Z" />
      <path d="M17.2 12H21" />
      <path d="M18.3 9.2 21 12l-2.7 2.8" />
    </g>,
  );
}

/** HTTP / HTTPS web globe icon. */
export function ProtocolHttpIcon(props: IconProps) {
  return renderProtocolSvg(
    props,
    <g stroke="currentColor" strokeWidth={1.85} strokeLinecap="round" strokeLinejoin="round">
      <circle cx="12" cy="12" r="8.5" />
      <ellipse cx="12" cy="12" rx="3.8" ry="8.5" />
      <path d="M3.5 12h17" />
    </g>,
  );
}
