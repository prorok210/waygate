import type { Schemas } from '@/api/types';
import { FormField, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface SubscriptionAccessFieldsProps {
  accessGroups: readonly Schemas['AccessGroupDTO'][];
  accessGroupIdStr: string;
  maxDevicesStr: string;
  hwidMode: Schemas['HWIDMode'];
  onAccessGroupChange: (val: string) => void;
  onMaxDevicesChange: (val: string) => void;
  onHWIDModeChange: (val: Schemas['HWIDMode']) => void;
}

export function SubscriptionAccessFields({
  accessGroups,
  accessGroupIdStr,
  maxDevicesStr,
  hwidMode,
  onAccessGroupChange,
  onMaxDevicesChange,
  onHWIDModeChange,
}: SubscriptionAccessFieldsProps) {
  const { t } = useI18n();

  return (
    <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-input p-3">
      <FormField
        id="sub-access-group"
        label={t('subscriptions.accessGroups.groupLabel')}
        optional
        optionalLabel={t('common.optional')}
        helperText={t('subscriptions.accessGroups.inheritedChainsHint')}
      >
        <Select
          id="sub-access-group"
          name="access_group_id"
          value={accessGroupIdStr}
          onChange={(e) => onAccessGroupChange(e.target.value)}
        >
          <option value="">{t('subscriptions.accessGroups.noneOption')}</option>
          {accessGroups.map((g) => (
            <option key={g.id} value={String(g.id)}>
              {g.name}
            </option>
          ))}
        </Select>
      </FormField>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField
          id="sub-max-devices"
          label={t('subscriptions.accessGroups.maxDevicesLabel')}
          helperText={t('subscriptions.accessGroups.maxDevicesHint')}
        >
          <TextInput
            id="sub-max-devices"
            name="max_devices"
            type="number"
            min="0"
            step="1"
            inputMode="numeric"
            value={maxDevicesStr}
            onChange={(e) => onMaxDevicesChange(e.target.value)}
          />
        </FormField>

        <FormField id="sub-hwid-mode" label={t('subscriptions.accessGroups.hwidModeLabel')}>
          <Select
            id="sub-hwid-mode"
            name="hwid_mode"
            value={hwidMode}
            onChange={(e) => onHWIDModeChange(e.target.value as Schemas['HWIDMode'])}
          >
            <option value="off">{t('subscriptions.accessGroups.hwidModeOff')}</option>
            <option value="warn">{t('subscriptions.accessGroups.hwidModeWarn')}</option>
            <option value="enforce">{t('subscriptions.accessGroups.hwidModeEnforce')}</option>
          </Select>
        </FormField>
      </div>
    </div>
  );
}
