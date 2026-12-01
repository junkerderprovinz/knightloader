import { describe, expect, it } from 'vitest';

import { groupPages, SETTINGS_GROUPS } from './groups';

const ids = (groups: ReturnType<typeof groupPages>) => groups.map((g) => [g.id, g.pages.map((p) => p.id)]);
const pages = (...names: string[]) => names.map((id) => ({ id, modules: null }));

describe('the settings groups', () => {
  it('put every page the server lists into its group, in the group order', () => {
    const server = pages(
      'look', 'appearance', 'accounts', 'integrations', 'collector', 'downloads', 'archives', 'rules',
      'network', 'pairing', 'instances', 'access', 'resolvers', 'torrents', 'automation', 'shortcuts',
      'browsertools', 'advanced', 'health', 'help',
    );
    expect(ids(groupPages(server))).toEqual([
      ['app', ['look', 'appearance', 'shortcuts']],
      ['downloading', ['downloads', 'collector', 'archives', 'rules', 'torrents', 'resolvers', 'automation']],
      ['services', ['accounts', 'integrations', 'browsertools']],
      ['connection', ['network', 'pairing', 'instances', 'access']],
      ['system', ['advanced', 'health', 'help']],
    ]);
  });

  it('keep General and Appearance at the top', () => {
    expect(SETTINGS_GROUPS[0]).toEqual({ id: 'app', pages: ['look', 'appearance', 'shortcuts'] });
  });

  it('leave out a page the server does not list, and a group left empty', () => {
    expect(ids(groupPages(pages('look', 'downloads', 'help')))).toEqual([
      ['app', ['look']],
      ['downloading', ['downloads']],
      ['system', ['help']],
    ]);
  });

  it('put a page no group names after the page the server lists before it', () => {
    expect(ids(groupPages(pages('look', 'accounts', 'debriddrive', 'help', 'brandnew')))).toEqual([
      ['app', ['look']],
      ['services', ['accounts', 'debriddrive']],
      ['system', ['help', 'brandnew']],
    ]);
  });

  it('put an unnamed first page into the first group', () => {
    expect(ids(groupPages(pages('brandnew', 'help')))).toEqual([
      ['app', ['brandnew']],
      ['system', ['help']],
    ]);
  });
});
