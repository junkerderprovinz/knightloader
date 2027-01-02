import { expect, it } from 'vitest';

// Words of the form of address each language does not use. French, Indonesian,
// Malay, Hindi, Russian and Ukrainian are polite, the rest familiar, as in
// GlimStone's components on the same pages. Words that also mean something
// else, such as Estonian "saate" (episode), are left out.
const OTHER_FORM: Record<string, string> = {
  bg: 'вас ваш ваша ваше ваши вашия вашата вашето вашите можете искате изберете въведете влезте',
  ca: 'vostè vostre vostra vostres podeu voleu trieu introduïu torneu inicieu escriviu',
  cs: 'vás vám váš vaše vaši vašeho vašem vašich můžete chcete vyberte zadejte',
  el: 'σας εσάς εσείς μπορείτε θέλετε επιλέξτε διαλέξτε',
  es: 'usted ustedes seleccione introduzca pulse',
  et: 'teie teile teil valige sisestage',
  fa: 'شما کنید می‌کنید می‌توانید می‌خواهید دارید بزنید',
  fi: 'teidän teitä teille voitte valitkaa',
  fr: 'tu ton tes toi veux peux',
  gl: 'vostede vostedes introduza',
  he: 'לכם שלכם אתכם אתם בחרו לחצו משלכם',
  hi: 'तुम तुम्हारा तुम्हारी तुम्हारे तुम्हें चुनो करो खोलो',
  hr: 'vas vam vaš vaša vaše vaši vašem možete želite odaberite unesite',
  hu: 'ön önt önnek önök kattintson',
  id: 'kamu kau ponselmu',
  it: 'vostro vostra vostri vostre inserisca',
  lt: 'jūs jūsų jums galite norite pasirinkite įveskite',
  lv: 'jūs jūsu jums varat vēlaties izvēlieties ievadiet',
  ms: 'kamu awak telefonmu',
  nl: 'uw uzelf',
  pl: 'państwo państwa możecie wybierzcie',
  pt: 'você vocês selecione introduza arraste compare recarregue',
  ro: 'dumneavoastră dvs puteți doriți alegeți introduceți',
  ru: 'ты тебя тебе твой твоя твоё твою твои твоего твоей твоих можешь хочешь выбери введи',
  sk: 'vás vám váš vaša vaše vaši vašej vášho môžete chcete vyberte zadajte',
  sl: 'vas vam vaš vaša vaše želite izberite vnesite',
  sr: 'вас вам ваш ваша ваше ваши можете желите изаберите унесите',
  tr: 'sizin sizi istiyorsanız isterseniz seçin',
  uk: 'ти тебе тобі твій твоя твоє твою твої твого твоєї твоїх можеш хочеш вибери введи',
};

const tables = import.meta.glob<string>(['./locales/*.ts', '../../../mobile/src/i18n/*.ts'], {
  query: '?raw',
  import: 'default',
  eager: true,
});

it('each language of the web and the phone app keeps to one form of address', () => {
  const found: string[] = [];
  for (const [path, source] of Object.entries(tables)) {
    const words = OTHER_FORM[path.match(/(\w+)\.ts$/)![1]];
    if (!words) continue;
    const inWord = '[\\p{L}\\p{M}\\u200c]';
    const other = new RegExp(`(?<!${inWord})(?:${words.replaceAll(' ', '|')})(?!${inWord})`, 'giu');
    source.split('\n').forEach((line, i) => {
      for (const word of line.replace(/\{\w+\}/g, '').match(other) ?? []) found.push(`${path}:${i + 1} ${word}`);
    });
  }
  expect(Object.keys(tables).length).toBeGreaterThan(80);
  expect(found).toEqual([]);
});
