import { SubHeaderStrip } from '@/common/ui';
import { useI18n } from '@/i18n';
import { AdminsSettingsTab } from '@/modules/admins';

export function AdminsPage() {
  const { t } = useI18n();

  return (
    <div className="flex flex-col gap-5 pb-8">
      <SubHeaderStrip
        breadcrumbs={[{ label: t('settings.title'), to: '/settings' }, { label: t('admins.title') }]}
        title={t('admins.title')}
        freshness={t('admins.subtitle')}
      />
      <AdminsSettingsTab embedded />
    </div>
  );
}
