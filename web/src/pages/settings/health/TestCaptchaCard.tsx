import { useState } from 'react';
import {
  ApiError,
  createTestCaptcha,
  fetchAccountCatalogue,
  fetchAccounts,
  TEST_CAPTCHA_KINDS,
  type TestCaptchaKind,
} from '../../../lib/api';
import { type TranslationKey, useT } from '../../../lib/i18n';
import { IconSendTest } from '../../../lib/icons';
import { useToast } from '../../../lib/toast';
import { useResource } from '../../../lib/useResource';
import { Card, CardFoot, SectionTitle, type ButtonVerdict } from '../../../components/ui';
import { Tabs } from '../../../components/Tabs';
import { TestButton } from '../../../components/TestButton';
import { connectedSolvers } from '../accounts/CaptchaPriorityCard';
import { SettingRow } from '../controls';

const fetchSolvers = async () => {
  const [accounts, catalogue] = await Promise.all([fetchAccounts(), fetchAccountCatalogue()]);
  return connectedSolvers([], accounts, catalogue);
};

const TEST_REFUSALS: Partial<Record<string, TranslationKey>> = {
  noCaptchaAccount: 'settings.captcha.testNoAccount',
};

/** testRefusal is the text that says why a test captcha did not go up. */
export function testRefusal(e: unknown): TranslationKey {
  return (e instanceof ApiError && TEST_REFUSALS[e.code ?? '']) || 'captcha.networkError';
}

/** The widget vendors go by their own names in every language. */
const VENDOR_NAMES: Record<Exclude<TestCaptchaKind, 'image'>, string> = {
  turnstile: 'Turnstile',
  hcaptcha: 'hCaptcha',
  recaptcha: 'reCAPTCHA',
};

/**
 * TestCaptchaCard puts up a test captcha of the chosen kind, which arrives in
 * the captcha window and the phone app like a real one; how the answer compared
 * comes back as a toast from CaptchaModal. The captcha accounts bill a test like
 * any captcha, so it goes to them only from the second button, which shows
 * while one of them could take it.
 */
export function TestCaptchaCard({ hue }: { hue: number }) {
  const { t } = useT();
  const { toast } = useToast();
  const { data } = useResource(fetchSolvers);
  const [kind, setKind] = useState<TestCaptchaKind>('image');
  const words = { ok: t('test.sent'), fail: t('test.failed') };

  // The button says whether the captcha went up; why it did not is a toast.
  const send = (toSolvers: boolean) => async (): Promise<ButtonVerdict> => {
    try {
      await createTestCaptcha(toSolvers, kind);
      return 'ok';
    } catch (e) {
      toast(t(testRefusal(e)), 'fail');
      return 'fail';
    }
  };

  return (
    <Card hue={hue} data-new="test-captcha" className="flex flex-col gap-3">
      <SectionTitle>{t('settings.captcha.testTitle')}</SectionTitle>
      <SettingRow label={t('settings.captcha.testKind')} hint={t('settings.captcha.testKindHint')}>
        <Tabs
          variant="well"
          size="sm"
          inline
          hug
          labelled
          label={t('settings.captcha.testKind')}
          active={kind}
          onSelect={(id) => setKind(id as TestCaptchaKind)}
          items={TEST_CAPTCHA_KINDS.map((id) => ({
            id,
            label: id === 'image' ? t('settings.captcha.testKindImage') : VENDOR_NAMES[id],
          }))}
        />
      </SettingRow>
      <CardFoot>
        <TestButton
          icon={<IconSendTest />}
          label={t('settings.captcha.test')}
          hint={t('settings.captcha.testHint')}
          words={words}
          run={send(false)}
        />
        {(data ?? []).length > 0 && (
          <TestButton
            icon={<IconSendTest />}
            label={t('settings.captcha.testSolvers')}
            hint={t('settings.captcha.testSolversHint')}
            words={words}
            run={send(true)}
          />
        )}
      </CardFoot>
    </Card>
  );
}
