import { createContext, useCallback, useContext, useState, type ReactNode } from 'react';
import { useT } from '../lib/i18n';
import { IconClose, IconCollector, IconPlay } from '../lib/icons';
import { Button, Checkbox, InfoBubble, Modal } from './ui';

/** An answer to the question, as POST /api/tasks/start takes it. */
export interface OfflineAnswer {
  offline: 'include' | 'exclude';
  remember: boolean;
}

/** Puts the question and resolves to the answer, or to null when it was cancelled. */
type Ask = (offline: number, others: number) => Promise<OfflineAnswer | null>;

const Question = createContext<Ask | null>(null);

/**
 * useOfflineQuestion asks whoever pressed Start about the offline links among
 * what they start. It is null outside OfflineQuestionProvider, where no window
 * can be shown, and a start there follows the instance's setting the way a
 * script's start does.
 */
export function useOfflineQuestion(): Ask | null {
  return useContext(Question);
}

/**
 * OfflineQuestionProvider holds the window, so the Collector's buttons, a row's
 * Start, the list's menu and the command palette all ask the same question.
 */
export function OfflineQuestionProvider({ children }: { children: ReactNode }) {
  const [pending, setPending] = useState<{
    offline: number;
    others: number;
    settle: (answer: OfflineAnswer | null) => void;
  } | null>(null);
  const ask = useCallback<Ask>(
    (offline, others) => new Promise((settle) => setPending({ offline, others, settle })),
    [],
  );
  return (
    <Question.Provider value={ask}>
      {children}
      {pending && (
        <OfflineQuestion
          offline={pending.offline}
          others={pending.others}
          onAnswer={(answer) => {
            pending.settle(answer);
            setPending(null);
          }}
        />
      )}
    </Question.Provider>
  );
}

/**
 * The answers carry the words of the setting they can be kept as, so somebody
 * who ticks the box finds the same words there later. Leaving the links where
 * they are is the safe answer and has the focus.
 */
function OfflineQuestion({
  offline,
  others,
  onAnswer,
}: {
  offline: number;
  others: number;
  onAnswer: (answer: OfflineAnswer | null) => void;
}) {
  const { t } = useT();
  const [remember, setRemember] = useState(false);
  return (
    <Modal
      title={t('collector.offlineAsk.title')}
      hint={t('collector.offlineAsk.hint')}
      onClose={() => onAnswer(null)}
      footer={
        <>
          <span className="flex-1" />
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={() => onAnswer(null)} />
          <Button kind="secondary" icon={<IconPlay />} onClick={() => onAnswer({ offline: 'include', remember })}>
            {t('settings.downloads.offline.include')}
          </Button>
          <Button autoFocus icon={<IconCollector />} onClick={() => onAnswer({ offline: 'exclude', remember })}>
            {t('settings.downloads.offline.exclude')}
          </Button>
        </>
      }
    >
      <p className="text-sm text-stone-text">
        {t('collector.offlineAsk.body', { n: offline })}
        {others > 0 && ` ${t('collector.offlineAsk.others')}`}
      </p>
      <span className="mt-5 flex items-center">
        <Checkbox label={t('dialog.dontShowAgain')} checked={remember} onChange={setRemember} />
        <InfoBubble tip={t('collector.offlineAsk.rememberHint', { name: t('settings.downloads.offlineOnStart') })} />
      </span>
    </Modal>
  );
}
