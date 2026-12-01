import { componentText, settingsNavReordered } from '@glimstone/core';
import { Button } from '../../components/ui';
import { useT } from '../../lib/i18n';
import { IconUndo } from '../../lib/icons';
import { useUIState } from '../../lib/uistate';
import { useFeatures } from './context';
import { SettingRow } from './controls';
import { groupPages } from './groups';

/**
 * TileOrderRow offers to put the settings tiles back in the app's order, and
 * only while somebody has moved one. Without cards the list keeps the app's
 * order and the moved one waits.
 */
export function TileOrderRow() {
  const { t, lang } = useT();
  const { features } = useFeatures();
  const [order, setOrder] = useUIState<string[]>('settingsTabOrder', []);
  const groups = groupPages(features.pages).map((g) => ({ items: g.pages }));
  if (!settingsNavReordered(groups, order)) return null;
  return (
    <SettingRow label={t('settings.tileOrder.title')} hint={t('settings.tileOrder.hint')}>
      <Button kind="secondary" icon={<IconUndo />} onClick={() => setOrder([])}>
        {componentText(lang).settingsNav.resetOrder}
      </Button>
    </SettingRow>
  );
}
