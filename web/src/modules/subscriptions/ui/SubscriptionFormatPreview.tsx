import type { Schemas } from '@/api/types';
import {
  Button,
  Copy,
  InlineAlertBanner,
  Skeleton,
  TabsContent,
  TabsList,
  TabsRoot,
  TabsTrigger,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import type { DeliveryFormatTab } from '../hooks/useSubscriptionDelivery';

const FORMAT_TABS: ReadonlyArray<{ id: DeliveryFormatTab; label: string }> = [
  { id: 'vless', label: 'VLESS' },
  { id: 'singbox', label: 'sing-box' },
  { id: 'clash', label: 'Clash' },
  { id: 'html', label: 'HTML' },
  { id: 'json', label: 'JSON' },
];

export interface SubscriptionFormatPreviewProps {
  activeTab: DeliveryFormatTab;
  onTabChange: (tab: DeliveryFormatTab) => void;
  formats?: Schemas['SubscriptionFormatsDTO'];
  xrayUrl?: string;
  xrayJsonUrl?: string;
  loading: boolean;
  errorMessage: string | null;
  onRetry: () => void;
  showSingboxXhttpWarning: boolean;
  copiedKey: string | null;
  onCopy: (key: string, text: string, label: string) => void;
}

export function SubscriptionFormatPreview({
  activeTab,
  onTabChange,
  formats,
  xrayUrl,
  xrayJsonUrl,
  loading,
  errorMessage,
  onRetry,
  showSingboxXhttpWarning,
  copiedKey,
  onCopy,
}: SubscriptionFormatPreviewProps) {
  const { t } = useI18n();

  return (
    <section aria-label={t('subscriptions.deliveryDrawer.formatsHeading')} className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="type-heading text-fg">{t('subscriptions.deliveryDrawer.formatsHeading')}</h3>
      </div>

      <TabsRoot
        value={activeTab}
        onValueChange={(next) => onTabChange(next as DeliveryFormatTab)}
        className="flex flex-col gap-3"
      >
        <TabsList
          variant="pill"
          aria-label={t('subscriptions.deliveryDrawer.formatTabsAria')}
          className="w-fit max-w-full"
        >
          {FORMAT_TABS.map((tab) => (
            <TabsTrigger
              key={tab.id}
              id={`sub-format-tab-${tab.id}`}
              aria-controls={`sub-format-panel-${tab.id}`}
              value={tab.id}
              variant="pill"
            >
              {tab.label}
            </TabsTrigger>
          ))}
        </TabsList>

        {activeTab === 'singbox' && showSingboxXhttpWarning ? (
          <InlineAlertBanner
            severity="warning"
            message={t('subscriptions.deliveryDrawer.singboxXhttpWarning')}
          />
        ) : null}

        {errorMessage ? (
          <InlineAlertBanner
            severity="error"
            message={errorMessage}
            action={{ label: t('common.retry'), onClick: onRetry }}
          />
        ) : (
          FORMAT_TABS.map((tab) => {
            const payloadValue = formats?.[tab.id] ?? '';
            const copyKey = `fmt-${tab.id}`;
            return (
              <TabsContent
                key={tab.id}
                id={`sub-format-panel-${tab.id}`}
                aria-labelledby={`sub-format-tab-${tab.id}`}
                value={tab.id}
                className="rounded-md border border-line-hairline bg-input p-3.5"
              >
                <div className="mb-2 flex items-center justify-between gap-2 border-b border-line-divider pb-2">
                  <span className="type-meta text-fg-secondary">
                    {t('subscriptions.deliveryDrawer.formatEndpoint', { label: tab.label })}
                  </span>
                  <Button
                    variant="secondary"
                    size="sm"
                    leftIcon={<Copy size={14} />}
                    disabled={!payloadValue}
                    onClick={() =>
                      onCopy(
                        copyKey,
                        payloadValue,
                        t('subscriptions.deliveryDrawer.formatLinkLabel', { label: tab.label }),
                      )
                    }
                  >
                    {copiedKey === copyKey ? t('subscriptions.deliveryDrawer.copied') : t('common.copy')}
                  </Button>
                </div>
                {loading ? (
                  <Skeleton variant="text" className="h-12 w-full" />
                ) : (
                  <pre
                    translate="no"
                    className="type-mono-sm m-0 max-h-48 overflow-auto whitespace-pre-wrap break-all text-syntax-string"
                  >
                    {payloadValue || t('subscriptions.deliveryDrawer.noFormatPayload')}
                  </pre>
                )}
              </TabsContent>
            );
          })
        )}
      </TabsRoot>

      {xrayUrl || xrayJsonUrl ? (
        <div className="flex flex-col gap-1.5 border-t border-line-hairline pt-3">
          <p className="type-meta text-series-teal">{t('subscriptions.deliveryDrawer.directCoreNote')}</p>
          <div className="flex flex-col gap-1.5">
            {xrayUrl ? (
              <div className="flex items-start justify-between gap-2 rounded-md border border-line-hairline bg-input px-2.5 py-2">
                <span
                  translate="no"
                  className="type-mono-sm min-w-0 flex-1 break-all whitespace-normal text-fg-secondary"
                >
                  {xrayUrl}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={t('subscriptions.deliveryDrawer.copyXrayAria')}
                  onClick={() => onCopy('xray', xrayUrl, t('subscriptions.deliveryDrawer.xrayLinkLabel'))}
                >
                  {copiedKey === 'xray' ? t('subscriptions.deliveryDrawer.copied') : t('common.copy')}
                </Button>
              </div>
            ) : null}
            {xrayJsonUrl ? (
              <div className="flex items-start justify-between gap-2 rounded-md border border-line-hairline bg-input px-2.5 py-2">
                <span
                  translate="no"
                  className="type-mono-sm min-w-0 flex-1 break-all whitespace-normal text-fg-secondary"
                >
                  {xrayJsonUrl}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={t('subscriptions.deliveryDrawer.copyXrayJsonAria')}
                  onClick={() =>
                    onCopy('xray-json', xrayJsonUrl, t('subscriptions.deliveryDrawer.xrayJsonLinkLabel'))
                  }
                >
                  {copiedKey === 'xray-json' ? t('subscriptions.deliveryDrawer.copied') : t('common.copy')}
                </Button>
              </div>
            ) : null}
          </div>
        </div>
      ) : null}
    </section>
  );
}
