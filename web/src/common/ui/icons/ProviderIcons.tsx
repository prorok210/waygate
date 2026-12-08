import type { ReactNode } from 'react';
import { getIconA11yProps } from './types';
import type { IconProps } from './types';

export interface ProviderIconProps extends IconProps {
  variant?: 'brand' | 'mono';
}

function renderProviderSvg(
  { size = 20, title, className, variant: _variant, ...rest }: ProviderIconProps,
  children: ReactNode,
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

/** Official Hetzner Cloud mark (Simple Icons hetzner.svg). */
export function ProviderHetznerIcon({ variant = 'brand', ...rest }: ProviderIconProps) {
  return renderProviderSvg(
    { variant, ...rest },
    <>
      {variant === 'brand' ? (
        <rect x="2" y="2" width="20" height="20" rx="1.5" fill="var(--text-primary)" />
      ) : null}
      <path
        fill={variant === 'brand' ? 'var(--brand-provider-hetzner)' : 'currentColor'}
        d="M0 0v24h24V0H0zm4.602 4.025h2.244c.509 0 .716.215.716.717v5.64h8.883v-5.64c0-.509.215-.717.717-.717h2.229c.5 0 .71.23.724.717v14.516c0 .509-.215.717-.717.717h-2.23c-.51 0-.717-.215-.717-.717v-5.735H7.562v5.735c0 .516-.215.717-.716.717H4.602c-.51 0-.717-.208-.717-.717V4.742c0-.509.207-.717.717-.717z"
      />
    </>,
  );
}

/** Official Cloudflare cloud mark (Simple Icons cloudflare.svg). */
export function ProviderCloudflareIcon({ variant = 'brand', ...rest }: ProviderIconProps) {
  return renderProviderSvg(
    { variant, ...rest },
    <path
      fill={variant === 'brand' ? 'var(--brand-provider-cloudflare)' : 'currentColor'}
      d="M16.5088 16.8447c.1475-.5068.0908-.9707-.1553-1.3154-.2246-.3164-.6045-.499-1.0615-.5205l-8.6592-.1123a.1559.1559 0 0 1-.1333-.0713c-.0283-.042-.0351-.0986-.021-.1553.0278-.084.1123-.1484.2036-.1562l8.7359-.1123c1.0351-.0489 2.1601-.8868 2.5537-1.9136l.499-1.3013c.0215-.0561.0293-.1128.0147-.168-.5625-2.5463-2.835-4.4453-5.5499-4.4453-2.5039 0-4.6284 1.6177-5.3876 3.8614-.4927-.3658-1.1187-.5625-1.794-.499-1.2026.119-2.1665 1.083-2.2861 2.2856-.0283.31-.0069.6128.0635.894C1.5683 13.171 0 14.7754 0 16.752c0 .1748.0142.3515.0352.5273.0141.083.0844.1475.1689.1475h15.9814c.0909 0 .1758-.0645.2032-.1553l.12-.4268zm2.7568-5.5634c-.0771 0-.1611 0-.2383.0112-.0566 0-.1054.0415-.127.0976l-.3378 1.1744c-.1475.5068-.0918.9707.1543 1.3164.2256.3164.6055.498 1.0625.5195l1.8437.1133c.0557 0 .1055.0263.1329.0703.0283.043.0351.1074.0214.1562-.0283.084-.1132.1485-.204.1553l-1.921.1123c-1.041.0488-2.1582.8867-2.5527 1.914l-.1406.3585c-.0283.0713.0215.1416.0986.1416h6.5977c.0771 0 .1474-.0489.169-.126.1122-.4082.1757-.837.1757-1.2803 0-2.6025-2.125-4.727-4.7344-4.727"
    />,
  );
}

/** Official Sprintbox isometric emblem (extracted from sprintbox.ru favicon.svg). */
export function ProviderSprintboxIcon({ variant = 'brand', ...rest }: ProviderIconProps) {
  return renderProviderSvg(
    { variant, ...rest },
    <path
      fill={variant === 'brand' ? 'var(--brand-provider-sprintbox)' : 'currentColor'}
      d="M137.902 38L48.8833 78.4782V131.462L48.5542 131.626L25.0242 142.157C22.7206 143.309 21.2397 145.448 21.2397 147.916C21.2397 149.891 22.0624 151.865 23.7079 152.853C25.3533 154.005 27.3279 154.334 29.467 153.675L48.3897 145.284L98.0824 122.412C98.576 121.918 99.3988 121.918 99.7279 121.918C101.538 121.589 103.677 122.083 105.158 123.399C106.803 124.715 107.791 126.69 107.791 128.829C107.791 131.462 105.981 134.095 103.512 135.411L81.2988 145.613L48.5542 160.093L4.94968 180.003C3.13968 181.319 2.31695 183.952 2.97514 186.42C3.46877 188.065 4.62059 189.382 6.43059 190.205C8.07605 191.027 10.0506 191.027 11.5315 190.534L68.1351 164.7C70.2742 163.877 72.5779 163.877 74.5524 164.865C76.1979 165.687 77.3497 167.004 77.8433 168.649C78.9951 172.269 77.0206 175.56 74.3879 177.205L59.4142 184.116L55.7942 185.597C53.6551 186.749 52.3388 188.724 52.3388 191.356C52.3388 193.495 53.4906 195.47 55.3006 196.622C57.1106 197.774 59.0851 197.938 60.8951 197.115L75.5397 190.534L138.396 219V148.245L115.524 158.283H115.195C113.221 158.941 110.752 158.612 108.942 157.295C107.132 155.979 105.981 154.005 105.981 151.536C105.981 148.904 107.791 146.271 110.259 144.955L138.232 132.285L215.897 97.4009V183.129L228.073 177.37V77.9846L137.902 38ZM137.902 119.121L91.5006 97.8946L138.232 76.3391L138.396 76.5037L185.292 97.8946L137.902 119.121Z"
    />,
    '-6 6 244 244',
  );
}

/** Safe local fallback icon for VM / IP plugin and legacy manual providers. */
export function ProviderVmFallbackIcon(props: IconProps) {
  return renderProviderSvg(
    props,
    <g stroke="currentColor" strokeWidth={1.75} strokeLinecap="round" strokeLinejoin="round">
      <rect x="3.5" y="4" width="17" height="6.5" rx="1.75" />
      <rect x="3.5" y="13.5" width="17" height="6.5" rx="1.75" />
      <circle cx="7.5" cy="7.25" r="0.9" fill="currentColor" stroke="none" />
      <circle cx="7.5" cy="16.75" r="0.9" fill="currentColor" stroke="none" />
      <path d="M11.5 7.25h5.5M11.5 16.75h5.5" />
    </g>,
  );
}

/** Safe local fallback icon for DNS plugin providers. */
export function ProviderDnsFallbackIcon(props: IconProps) {
  return renderProviderSvg(
    props,
    <g stroke="currentColor" strokeWidth={1.75} strokeLinecap="round" strokeLinejoin="round">
      <circle cx="12" cy="12" r="8.5" />
      <ellipse cx="12" cy="12" rx="3.8" ry="8.5" />
      <path d="M3.8 9.2h16.4M3.8 14.8h16.4" />
    </g>,
  );
}
