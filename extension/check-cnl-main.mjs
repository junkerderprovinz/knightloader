// Runs cnl-main.js against a stand-in page that behaves like filecrypt's
// Click'n'Load helper: it sets `jdownloader` to false, waits for jdcheck.js
// (which its Content-Security-Policy blocks) and submits its form only once the
// flag reads true. The flag must survive the reset and the form must be handed
// over instead of leaving for port 9666.
//
// Run by CI and by hand: `node extension/check-cnl-main.mjs`.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const problems = [];

class FakeForm {
  constructor(action, fields) {
    this.action = action;
    this.fields = fields;
    this.sentToNetwork = false;
  }
}
FakeForm.prototype.submit = function () {
  this.sentToNetwork = true;
};

const posted = [];
const ctx = vm.createContext({
  location: { href: 'https://filecrypt.cc/helper.html?1' },
  URL,
  URLSearchParams,
  Response: class {},
  Event: class {},
  FormData: class {
    constructor(form) {
      this.entries = Object.entries(form.fields);
    }
    [Symbol.iterator]() {
      return this.entries[Symbol.iterator]();
    }
  },
  XMLHttpRequest: class {},
  HTMLFormElement: FakeForm,
  navigator: {},
  document: { addEventListener() {} },
  postMessage: (msg) => posted.push(msg),
  setTimeout,
});
ctx.window = ctx;

vm.runInContext(readFileSync(join(here, 'src', 'cnl-main.js'), 'utf8'), ctx, { filename: 'cnl-main.js' });

// The helper's own inline script, then its check once jdcheck.js has failed.
vm.runInContext('jdownloader = false;', ctx);
if (vm.runInContext('jdownloader', ctx) !== true) problems.push('the page set jdownloader to false and it stayed false, so a helper that waits for jdcheck.js never submits');
vm.runInContext('var jdownloader = false;', ctx);
if (vm.runInContext('jdownloader', ctx) !== true) problems.push('a page that declares var jdownloader = false clears the flag');

const form = new FakeForm('http://127.0.0.1:9666/flash/addcrypted2', { jk: 'function f(){ return \'00\';}', crypted: 'AAAA', source: 'filecrypt.cc' });
ctx.form = form;
vm.runInContext('if (jdownloader) form.submit();', ctx);
if (form.sentToNetwork) problems.push('the helper\'s form.submit() went out to port 9666 instead of being caught');
const caught = posted.find((m) => m?.['knightloader-cnl']);
if (!caught) problems.push('the helper\'s form.submit() was not handed to the relay script');
else if (caught.path !== '/flash/addcrypted2' || caught.fields.crypted !== 'AAAA') problems.push(`the handed-over submission reads ${JSON.stringify(caught)}`);

// A second page with working fetch, XHR and script elements, where the
// requests that are not Click'n'Load must still reach the network.
const makeXhr = (sends) =>
  class extends EventTarget {
    constructor() {
      super();
      // A browser runs the on* properties from the events themselves.
      for (const type of ['load', 'readystatechange']) this.addEventListener(type, (e) => this[`on${type}`]?.(e));
    }
    open(method, url) {
      this.url = url;
    }
    send() {
      sends.push(this.url);
    }
    get readyState() {
      return 1;
    }
    get status() {
      return 0;
    }
    get responseText() {
      return '';
    }
  };

const handed = [];
const realFetches = [];
const realSends = [];
const helperSends = [];
const helper = {
  XMLHttpRequest: makeXhr(helperSends),
  fetch: async () => new Response(''),
  addEventListener() {},
  setTimeout,
  Event,
};
class FakeScript {}
Object.defineProperty(FakeScript.prototype, 'src', {
  get() {
    return this.assigned ?? '';
  },
  set(value) {
    this.assigned = value;
  },
  configurable: true,
});
const page = vm.createContext({
  location: { href: 'https://links.example/folder/1' },
  URL,
  URLSearchParams,
  Response,
  Event,
  FormData,
  XMLHttpRequest: makeXhr(realSends),
  HTMLFormElement: class {},
  HTMLScriptElement: FakeScript,
  fetch: async (input) => {
    realFetches.push(String(input?.url ?? input));
    return new Response('');
  },
  open: () => helper,
  navigator: {},
  document: { addEventListener() {} },
  postMessage: (msg) => handed.push(msg),
  setTimeout,
});
page.window = page;
vm.runInContext(readFileSync(join(here, 'src', 'cnl-main.js'), 'utf8'), page, { filename: 'cnl-main.js' });
const tick = () => new Promise((r) => setTimeout(r, 5));
const cnlUrl = 'http://127.0.0.1:9666/flash/addcrypted2';

{
  const xhr = new page.XMLHttpRequest();
  let loads = 0;
  xhr.onload = () => loads++;
  xhr.open('POST', cnlUrl);
  xhr.send('jk=x&crypted=AAAA');
  await tick();
  if (loads !== 1) problems.push(`a caught XHR ran the page's onload ${loads} times`);
  if (xhr.readyState !== 4 || xhr.responseText !== 'success\r\n') problems.push('a caught XHR did not read as done with the listener answer');

  xhr.open('GET', '/api/next');
  xhr.send();
  if (!realSends.includes('/api/next')) problems.push('a request on an XHR reused after a Click\'n\'Load submission never reached the network');
  if (xhr.status !== 0 || xhr.readyState !== 1) problems.push('a reused XHR kept the answer of the earlier Click\'n\'Load submission');
  if (handed.length !== 1) problems.push(`one Click'n'Load XHR handed ${handed.length} submissions over`);
}

{
  handed.length = 0;
  await page.fetch(new URL(cnlUrl), { method: 'POST', body: 'jk=x&crypted=BBBB' });
  if (realFetches.length || handed[0]?.fields?.crypted !== 'BBBB') problems.push(`a fetch to a URL object was not caught: handed ${JSON.stringify(handed)}, sent ${JSON.stringify(realFetches)}`);

  handed.length = 0;
  await page.fetch(new Request(cnlUrl, { method: 'POST', body: new URLSearchParams({ jk: 'x', crypted: 'CCCC' }) }));
  if (handed[0]?.fields?.crypted !== 'CCCC') problems.push(`a fetch of a Request lost its body: handed ${JSON.stringify(handed)}`);
}

{
  handed.length = 0;
  const script = new page.HTMLScriptElement();
  script.src = 'http://127.0.0.1:9666/jdcheck.js';
  if (script.src !== 'http://127.0.0.1:9666/jdcheck.js') problems.push('the jdcheck.js probe was swallowed, so the redirect never answers it and the script fires neither load nor error');
  await page.fetch('http://127.0.0.1:9666/jdcheck.js');
  if (!realFetches.includes('http://127.0.0.1:9666/jdcheck.js')) problems.push('a fetch of jdcheck.js was answered in place of the redirect');
  if (handed.length) problems.push('the jdcheck.js probe was handed over as a submission');
}

{
  handed.length = 0;
  vm.runInContext('open("about:blank")', page);
  const xhr = new helper.XMLHttpRequest();
  let loads = 0;
  xhr.onload = () => loads++;
  xhr.open('POST', cnlUrl);
  xhr.send('jk=x&crypted=DDDD');
  await tick();
  if (helperSends.length || handed[0]?.fields?.crypted !== 'DDDD') problems.push('an XHR from a helper window was not caught');
  if (loads !== 1 || xhr.readyState !== 4) problems.push(`an XHR caught in a helper window ran onload ${loads} times and reads readyState ${xhr.readyState}`);
}

if (problems.length) {
  for (const p of problems) console.error(`✗ ${p}`);
  process.exit(1);
}
console.log('ok: a page cannot clear the jdownloader flag, every way a site submits is caught once, and the rest reaches the network');
