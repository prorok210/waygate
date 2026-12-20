import { useId } from 'react';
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

const WEBDOCK_GRADIENTS = [
  { key: 'p0', x1: '1', y1: '20.5128', x2: '57', y2: '20.5128' },
  { key: 'p1', x1: '0.428571', y1: '20.5128', x2: '58.4286', y2: '20.5128' },
  { key: 'p2', x1: '1', y1: '21.25', x2: '57', y2: '21.25' },
  { key: 'p3', x1: '0', y1: '21.1765', x2: '58.2178', y2: '21.1765' },
] as const;

/** Official Webdock slanted W emblem (extracted from app.webdock.io/app/favicon.svg). */
export function ProviderWebdockIcon({ variant = 'brand', ...rest }: ProviderIconProps) {
  const uid = useId().replace(/:/g, '');
  const g0 = `wd-p0-${uid}`;
  const g1 = `wd-p1-${uid}`;
  const g2 = `wd-p2-${uid}`;
  const g3 = `wd-p3-${uid}`;
  const isBrand = variant === 'brand';

  return renderProviderSvg(
    { variant, ...rest },
    <>
      {isBrand ? (
        <defs>
          {WEBDOCK_GRADIENTS.map((grad) => (
            <linearGradient
              key={grad.key}
              id={`wd-${grad.key}-${uid}`}
              x1={grad.x1}
              y1={grad.y1}
              x2={grad.x2}
              y2={grad.y2}
              gradientUnits="userSpaceOnUse"
            >
              <stop offset="0%" stopColor="var(--text-primary)" />
              <stop offset="25%" stopColor="var(--text-primary)" />
              <stop offset="62%" stopColor="var(--brand-provider-webdock)" />
              <stop offset="100%" stopColor="var(--brand-provider-webdock-end)" />
            </linearGradient>
          ))}
        </defs>
      ) : null}
      <path
        fill={isBrand ? `url(#${g0})` : 'currentColor'}
        d="M49.9631 0H48.8522C48.6895 0.000909483 48.5303 0.0526282 48.395 0.14867C48.2596 0.244681 48.1544 0.380801 48.0916 0.539991L33.064 38.783C33.0115 38.9162 32.9908 39.0608 33.0037 39.2044C33.0164 39.3482 33.0628 39.4861 33.1379 39.6065C33.213 39.7268 33.315 39.8257 33.435 39.8942C33.5547 39.963 33.6887 39.9991 33.8248 40H40.0716C41.4613 40.0003 42.8199 39.5652 43.976 38.7492C45.1325 37.933 46.0348 36.7725 46.5697 35.414L56.4609 10.3163C56.9056 9.18362 57.079 7.95225 56.9668 6.73139C56.8542 5.51053 56.4593 4.33793 55.8167 3.31756C55.1738 2.29718 54.3035 1.46051 53.2823 0.881804C52.2615 0.303101 51.1211 0.000212213 49.9631 0Z"
      />
      <path
        fill={isBrand ? `url(#${g1})` : 'currentColor'}
        d="M45.1241 0H33.9702C33.7958 0.000909483 33.6258 0.0526282 33.481 0.14867C33.3362 0.244681 33.2232 0.380801 33.156 0.539991L17.0686 38.783C17.0124 38.9162 16.9902 39.0608 17.004 39.2044C17.0178 39.3482 17.067 39.4861 17.1475 39.6065C17.228 39.7268 17.3372 39.8257 17.4654 39.8942C17.5937 39.963 17.7369 39.9991 17.8827 40H29.0282C29.2026 39.9991 29.3726 39.9472 29.5173 39.8515C29.6621 39.7553 29.7752 39.6191 29.8424 39.46L45.9378 1.20088C45.9908 1.06855 46.0103 0.92552 45.9949 0.784064C45.9794 0.64261 45.9296 0.507007 45.8494 0.388865C45.7694 0.270754 45.6615 0.173621 45.5349 0.105895C45.4087 0.0381687 45.2676 0.00181897 45.1241 0Z"
      />
      <path
        fill={isBrand ? `url(#${g2})` : 'currentColor'}
        d="M28.9342 2.98913L27.9371 0.513792C27.8754 0.360278 27.7702 0.22931 27.6356 0.137753C27.501 0.0461956 27.343 -0.00176451 27.1817 5.08283e-05H16.8171C16.6835 -0.00147172 16.5515 0.0312331 16.4331 0.0952092C16.3146 0.159186 16.2134 0.252411 16.1385 0.366573C16.0637 0.480764 16.0175 0.61226 16.0041 0.749347C15.9907 0.886463 16.0104 1.02484 16.0617 1.15209L22.2488 16.4633C22.3071 16.6211 22.4106 16.7571 22.5454 16.8527C22.6804 16.9488 22.8401 17 23.0043 17C23.168 17 23.328 16.9488 23.463 16.8527C23.598 16.7571 23.7013 16.6211 23.7596 16.4633L28.9419 3.62742C28.9813 3.52577 29.001 3.41705 29 3.30752C28.9985 3.19799 28.9762 3.0898 28.9342 2.98913Z"
      />
      <path
        fill={isBrand ? `url(#${g3})` : 'currentColor'}
        d="M12.3634 0.52852C12.2994 0.370606 12.1906 0.235884 12.0511 0.141702C11.9115 0.0475198 11.7477 -0.00181509 11.5805 5.22853e-05H0.846862C0.708285 -0.0015139 0.571516 0.0321285 0.448758 0.0979385C0.326031 0.163749 0.221165 0.259647 0.143582 0.377081C0.0659995 0.494546 0.0181287 0.629811 0.00423548 0.770828C-0.00968734 0.911875 0.0108413 1.05422 0.0639553 1.18511L14.0153 35.448C14.0758 35.6103 14.183 35.75 14.3228 35.8488C14.4626 35.9474 14.6284 36 14.7982 36C14.9681 36 15.1339 35.9474 15.2737 35.8488C15.4135 35.75 15.5207 35.6103 15.5811 35.448L20.9363 22.244C20.9784 22.1402 21 22.0284 21 21.9158C21 21.8031 20.9784 21.6917 20.9363 21.5875L12.3634 0.52852Z"
      />
    </>,
    '-1 -9.5 59 59',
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
