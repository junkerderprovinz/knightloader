// The automatic settings backup: when the next copy is due, what each copy is
// called, which copies go once there are more than the phone keeps, and how
// the chosen folder reads.
//
// src/backup/autoBackup.ts imports nothing at run time, so node strips its
// types and these checks call the real functions. Times are local, as the
// phone's clock is.
//
// Run by hand and by CI, from mobile/: `node check-auto-backup.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { AUTO_DEFAULTS, copiesIn, copyName, countOf, folderLabel, nextRun, pruned, slots } = await import(
  pathToFileURL(join(here, 'src', 'backup', 'autoBackup.ts')).href
);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const at = (y, mo, d, h = 0, mi = 0) => new Date(y, mo - 1, d, h, mi).getTime();
const HOUR = 3_600_000;
const on = { ...AUTO_DEFAULTS, on: true, folder: 'content://folder', at: '03:00', days: 1 };

expect('switched off, nothing is due', nextRun({ ...on, on: false, since: at(2026, 5, 4, 10) }), null);
expect('without a folder, nothing is due', nextRun({ ...on, folder: null, since: at(2026, 5, 4, 10) }), null);
expect('switched on after the hour, the first copy comes the next night', nextRun({ ...on, since: at(2026, 5, 4, 10) }), at(2026, 5, 5, 3));
expect('switched on before the hour, it comes the same night', nextRun({ ...on, since: at(2026, 5, 4, 2) }), at(2026, 5, 4, 3));
expect('every third day counts from the last look', nextRun({ ...on, days: 3, checked: at(2026, 5, 4, 3) }), at(2026, 5, 7, 3));
expect('a look caught up late keeps the hour for the next', nextRun({ ...on, checked: at(2026, 5, 4, 14, 20) }), at(2026, 5, 5, 3));
expect('the minutes count as well', nextRun({ ...on, at: '22:35', checked: at(2026, 5, 4, 22, 35) }), at(2026, 5, 5, 22, 35));
expect(
  'a copy that failed is tried again an hour later, not sooner',
  nextRun({ ...on, checked: at(2026, 5, 3, 3), failedAt: at(2026, 5, 4, 3) }),
  at(2026, 5, 4, 3) + HOUR,
);
expect(
  'a failure older than the hour leaves the plan as it was',
  nextRun({ ...on, checked: at(2026, 5, 1, 3), failedAt: at(2026, 5, 1, 4) }),
  at(2026, 5, 2, 3),
);

expect('a copy is named by the minute and second it was made', copyName(new Date(2026, 0, 9, 3, 5, 7)), 'knightloader-settings-2026-01-09-030507.json');

const copies = [
  'knightloader-settings-2026-05-01-030000.json',
  'knightloader-settings-2026-05-03-030000.json',
  'knightloader-settings-2026-05-02-030000.json',
  'knightloader-settings-2026-05-04-030000.json',
];
expect('the oldest go once there are more than kept', pruned(copies, 2), [
  'knightloader-settings-2026-05-02-030000.json',
  'knightloader-settings-2026-05-01-030000.json',
]);
expect('nothing goes while there are no more than kept', pruned(copies, 4), []);
expect(
  'a hand-made export and other files stay',
  pruned(['knightloader-settings.json', 'notes.txt', 'knightloader-settings-old.json', ...copies], 1).length,
  3,
);

expect(
  'a folder on the phone reads as its path',
  folderLabel('content://com.android.externalstorage.documents/tree/primary%3ADownload%2FKnightLoader'),
  'Download/KnightLoader',
);
expect(
  'a folder on a card keeps the card in front',
  folderLabel('content://com.android.externalstorage.documents/tree/1A2B-3C4D%3ABackups'),
  '1A2B-3C4D/Backups',
);
expect('the top of the phone reads as a slash', folderLabel('content://com.android.externalstorage.documents/tree/primary%3A'), '/');

expect('a count field takes digits up to the most', ['', '7', '365', '366', '3a', '-1', '1.5'].map((x) => countOf(x)), [
  null, 7, 365, 'refused', 'refused', 'refused', 'refused',
]);
expect('and holds no zero', countOf('0'), null);

expect('only the copies count, never a hand-made export', copiesIn(['knightloader-settings.json', 'notes.txt', ...copies]), copies.length);
expect('the bar has a pill per copy kept, the next dashed', slots(2, 5, true), ['kept', 'kept', 'next', 'free', 'free']);
expect('switched off, nothing is next', slots(2, 4, false), ['kept', 'kept', 'free', 'free']);
expect('a full folder fills the bar', slots(9, 3, true), ['kept', 'kept', 'kept']);
expect('past thirty kept the bar stays thirty long and fills in proportion', [slots(50, 60, true).length, slots(50, 60, true).filter((x) => x === 'kept').length], [30, 25]);

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('Automatic backups: due on plan, retried after an hour, named by the time, the oldest pruned, the folder read as a path.');
