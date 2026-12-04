import { useState } from 'react';
import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_SUBSCRIPTIONS } from '@/app/mocks/fixtures';
import { sanitizeSvgToDataUri } from '@/common/sanitizeSvg';
import { PRIMARY_DELIVERY_SOURCE_ID, type DeliverySourceOption } from '../hooks/useSubscriptionDelivery';
import { buildDerivedFormatUrl } from '../model/formatters';
import { SubscriptionDeliveryHero } from './SubscriptionDeliveryHero';

const PRIMARY_QR_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 21 21"><rect width="21" height="21" fill="white"/><path fill="black" d="M2 2h5v5H2zm1 1v3h3V3zm11-1h5v5h-5zm1 1v3h3V3zM2 14h5v5H2zm1 1v3h3v-3zm7-11h2v2h-2zm0 5h2v2h-2zm4 3h2v2h-2zm-4 3h2v4h-2zm6-1h3v3h-3z"/></svg>';

const MIRROR_RU_QR_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 21 21"><rect width="21" height="21" fill="white"/><path fill="black" d="M2 2h5v5H2zm1 1v3h3V3zm11-1h5v5h-5zm1 1v3h3V3zM2 14h5v5H2zm1 1v3h3v-3zm6-11h3v3H9zm3 5h3v3h-3zm-3 3h2v2H9zm6 3h4v4h-4z"/></svg>';

const MIRROR_BACKUP_QR_SVG =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 21 21"><rect width="21" height="21" fill="white"/><path fill="black" d="M2 2h5v5H2zm1 1v3h3V3zm11-1h5v5h-5zm1 1v3h3V3zM2 14h5v5H2zm1 1v3h3v-3zm7-9h4v2h-4zm-1 4h2v4H9zm5 0h5v2h-5zm-2 4h3v5h-3z"/></svg>';

const SAMPLE_SUB = MOCK_SUBSCRIPTIONS[0]!;
const PRIMARY_URL = `https://sub.example.com/sub/${SAMPLE_SUB.sub_token}`;
const MIRROR_RU_URL = `https://sub-ru.example.com/sub/${SAMPLE_SUB.sub_token}`;
const MIRROR_BACKUP_URL = `https://sub-backup.example.com/sub/${SAMPLE_SUB.sub_token}`;

const MULTI_MIRROR_SOURCES: readonly DeliverySourceOption[] = [
  {
    id: PRIMARY_DELIVERY_SOURCE_ID,
    isPrimary: true,
    index: 0,
    host: 'sub.example.com',
    subUrl: PRIMARY_URL,
    qrSvg: PRIMARY_QR_SVG,
  },
  {
    id: 'https://sub-ru.example.com',
    isPrimary: false,
    index: 1,
    host: 'sub-ru.example.com',
    subUrl: MIRROR_RU_URL,
    qrSvg: MIRROR_RU_QR_SVG,
  },
  {
    id: 'https://sub-backup.example.com',
    isPrimary: false,
    index: 2,
    host: 'sub-backup.example.com',
    subUrl: MIRROR_BACKUP_URL,
    qrSvg: MIRROR_BACKUP_QR_SVG,
  },
];

const UNSET_BASE_SOURCES: readonly DeliverySourceOption[] = [
  {
    id: PRIMARY_DELIVERY_SOURCE_ID,
    isPrimary: true,
    index: 0,
    host: '',
    subUrl: `/sub/${SAMPLE_SUB.sub_token}`,
    qrSvg: PRIMARY_QR_SVG,
  },
  MULTI_MIRROR_SOURCES[1]!,
];

interface InteractiveHeroProps {
  sources: readonly DeliverySourceOption[];
  initialDefaultId?: string;
  linksLoading?: boolean;
}

function InteractiveDeliveryHero({
  sources,
  initialDefaultId = PRIMARY_DELIVERY_SOURCE_ID,
  linksLoading = false,
}: InteractiveHeroProps) {
  const [activeId, setActiveId] = useState<string>(initialDefaultId);
  const [defaultId, setDefaultId] = useState<string>(initialDefaultId);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  const activeSource = sources.find((item) => item.id === activeId) ?? sources[0]!;
  const safeQrUri = sanitizeSvgToDataUri(activeSource.qrSvg);

  return (
    <div className="max-w-[440px]">
      <SubscriptionDeliveryHero
        sub={SAMPLE_SUB}
        subUrl={activeSource.subUrl}
        xrayUrl={buildDerivedFormatUrl(activeSource.subUrl, 'xray')}
        xrayJsonUrl={buildDerivedFormatUrl(activeSource.subUrl, 'xray-json')}
        safeQrUri={safeQrUri}
        linksLoading={linksLoading}
        copiedKey={copiedKey}
        rotating={false}
        deliverySources={sources}
        activeSourceId={activeSource.id}
        defaultSourceId={defaultId}
        onSelectSource={setActiveId}
        onSetDefaultSource={(id) => {
          setDefaultId(id);
          setActiveId(id);
        }}
        onCopy={(key) => setCopiedKey(key)}
        onRotateClick={fn()}
        onNavigateUser={fn()}
      />
    </div>
  );
}

const meta = preview.meta({
  title: 'Subscriptions/SubscriptionDeliveryHero',
  component: SubscriptionDeliveryHero,
  args: {
    sub: SAMPLE_SUB,
    subUrl: PRIMARY_URL,
    xrayUrl: buildDerivedFormatUrl(PRIMARY_URL, 'xray'),
    xrayJsonUrl: buildDerivedFormatUrl(PRIMARY_URL, 'xray-json'),
    safeQrUri: sanitizeSvgToDataUri(PRIMARY_QR_SVG),
    linksLoading: false,
    copiedKey: null,
    rotating: false,
    deliverySources: [MULTI_MIRROR_SOURCES[0]!],
    activeSourceId: PRIMARY_DELIVERY_SOURCE_ID,
    defaultSourceId: PRIMARY_DELIVERY_SOURCE_ID,
    onSelectSource: fn(),
    onSetDefaultSource: fn(),
    onCopy: fn(),
    onRotateClick: fn(),
    onNavigateUser: fn(),
  },
});

export const WithMirrors = meta.story({
  render: () => <InteractiveDeliveryHero sources={MULTI_MIRROR_SOURCES} />,
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByText(PRIMARY_URL)).toBeVisible();
    await userEvent.click(canvas.getByRole('button', { name: /Mirror 1/i }));
    await expect(canvas.getByText(MIRROR_RU_URL)).toBeVisible();
    await userEvent.click(canvas.getByRole('button', { name: 'Use as default for copy & QR' }));
    await expect(canvas.getByRole('button', { name: 'Default for copy & QR' })).toBeDisabled();
  },
});

export const SingleUrlNoMirrors = meta.story({
  render: () => <InteractiveDeliveryHero sources={[MULTI_MIRROR_SOURCES[0]!]} />,
});

export const UnsetBaseUrlWithMirrors = meta.story({
  render: () => <InteractiveDeliveryHero sources={UNSET_BASE_SOURCES} />,
  play: async ({ canvas }) => {
    const primaryBtn = canvas.getByRole('button', { name: /Primary/i });
    await expect(primaryBtn).toBeVisible();
    await expect(primaryBtn).not.toHaveTextContent(SAMPLE_SUB.sub_token);
  },
});

export const LoadingQr = meta.story({
  render: () => <InteractiveDeliveryHero sources={MULTI_MIRROR_SOURCES} linksLoading />,
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  render: () => (
    <InteractiveDeliveryHero sources={MULTI_MIRROR_SOURCES} initialDefaultId="https://sub-ru.example.com" />
  ),
});
