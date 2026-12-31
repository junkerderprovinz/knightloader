import { renderToStaticMarkup } from 'react-dom/server';
import { expect, it } from 'vitest';

import { BrandMark } from './ReadmeButton';

it('keeps the gradients of one logo apart when it stands on the page twice', () => {
  const svg = '<svg><linearGradient id="a"/><path fill="url(#a)"/></svg>';
  const html = renderToStaticMarkup(
    <>
      <BrandMark svg={svg} />
      <BrandMark svg={svg} />
    </>,
  );
  const ids = [...html.matchAll(/ id="([^"]+)"/g)].map((m) => m[1]);
  expect(new Set(ids).size).toBe(2);
  expect([...html.matchAll(/url\(#([^)]+)\)/g)].map((m) => m[1])).toEqual(ids);
});
