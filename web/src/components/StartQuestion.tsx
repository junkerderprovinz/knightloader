import { createContext, useCallback, useContext, useState, type ReactNode } from 'react';
import { useT } from '../lib/i18n';
import { IconClose, IconPlay } from '../lib/icons';
import { Tabs } from './Tabs';
import { Button, Checkbox, InfoBubble, Modal } from './ui';

type Answer = 'include' | 'exclude';

/** The answers to the questions that were asked, as POST /api/tasks/start takes them. */
export interface StartAnswers {
  offline?: Answer;
  dupes?: Answer;
  remember: boolean;
}

/** How many links each question is about, and how many start either way. */
export interface StartCounts {
  offline: number;
  dupes: number;
  others: number;
}

/** Puts the questions and resolves to the answers, or to null when they were cancelled. */
type Ask = (counts: StartCounts) => Promise<StartAnswers | null>;

const Question = createContext<Ask | null>(null);

/**
 * useStartQuestion asks whoever pressed Start about the offline links and the
 * links they already have among what they start. It is null outside
 * StartQuestionProvider, where no window can be shown, and a start there
 * follows the instance's settings the way a script's start does.
 */
export function useStartQuestion(): Ask | null {
  return useContext(Question);
}

/**
 * StartQuestionProvider holds the window, so the Collector's buttons, a row's
 * Start, the list's menu and the command palette all ask the same questions.
 */
export function StartQuestionProvider({ children }: { children: ReactNode }) {
  const [pending, setPending] = useState<{ counts: StartCounts; settle: (answers: StartAnswers | null) => void } | null>(
    null,
  );
  const ask = useCallback<Ask>((counts) => new Promise((settle) => setPending({ counts, settle })), []);
  return (
    <Question.Provider value={ask}>
      {children}
      {pending && (
        <StartQuestion
          counts={pending.counts}
          onAnswer={(answers) => {
            pending.settle(answers);
            setPending(null);
          }}
        />
      )}
    </Question.Provider>
  );
}

/**
 * One choice per question in the words of the setting it can be kept as, so
 * somebody who ticks the box finds the same words there later. Both start on
 * leaving the links where they are, so Start, which has the focus, is the safe
 * press.
 */
function StartQuestion({ counts, onAnswer }: { counts: StartCounts; onAnswer: (answers: StartAnswers | null) => void }) {
  const { t } = useT();
  const [offline, setOffline] = useState<Answer>('exclude');
  const [dupes, setDupes] = useState<Answer>('exclude');
  const [remember, setRemember] = useState(false);
  const choices = [
    { id: 'include', label: t('settings.downloads.onStart.include') },
    { id: 'exclude', label: t('settings.downloads.onStart.exclude') },
  ];
  const start = () =>
    onAnswer({
      ...(counts.offline > 0 ? { offline } : {}),
      ...(counts.dupes > 0 ? { dupes } : {}),
      remember,
    });
  return (
    <Modal
      title={t('collector.startAsk.title')}
      hint={t('collector.startAsk.hint')}
      onClose={() => onAnswer(null)}
      footer={
        <>
          <span className="flex-1" />
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={() => onAnswer(null)} />
          <Button autoFocus icon={<IconPlay />} onClick={start}>
            {t('task.start')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-5">
        {counts.offline > 0 && (
          <div className="flex flex-col gap-2">
            <p className="text-sm text-stone-text">{t('collector.startAsk.offline', { n: counts.offline })}</p>
            <Tabs
              variant="well"
              size="sm"
              label={t('settings.downloads.offlineOnStart')}
              active={offline}
              onSelect={(id) => setOffline(id as Answer)}
              items={choices}
            />
          </div>
        )}
        {counts.dupes > 0 && (
          <div className="flex flex-col gap-2">
            <p className="text-sm text-stone-text">{t('collector.startAsk.dupes', { n: counts.dupes })}</p>
            <Tabs
              variant="well"
              size="sm"
              label={t('settings.downloads.dupesOnStart')}
              active={dupes}
              onSelect={(id) => setDupes(id as Answer)}
              items={choices}
            />
          </div>
        )}
        {counts.others > 0 && <p className="text-sm text-stone-textSub">{t('collector.startAsk.others')}</p>}
        <span className="flex items-center">
          <Checkbox label={t('dialog.dontShowAgain')} checked={remember} onChange={setRemember} />
          <InfoBubble tip={t('collector.startAsk.rememberHint')} />
        </span>
      </div>
    </Modal>
  );
}
