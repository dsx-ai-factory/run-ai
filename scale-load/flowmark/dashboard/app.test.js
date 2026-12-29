/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const SCRIPT = fs.readFileSync(path.join(__dirname, 'app.js'), 'utf8');
const PUBLISHED = 'https://dsx-ai-factory.github.io/run-ai/flowmark';
const FIXTURES = JSON.parse(fs.readFileSync(path.join(__dirname, 'fixtures', 'manifest.json'), 'utf8')).runs;

function element() {
  return {
    textContent: '', innerHTML: '', value: '', dataset: {},
    classList: { add() {}, remove() {}, toggle() {} },
    addEventListener() {},
    querySelectorAll: () => [],
  };
}

async function open(search, runs = FIXTURES, docs = {}) {
  const requests = [];
  const elements = {};
  const context = {
    URLSearchParams,
    location: { search, hash: '', pathname: '/flowmark/' },
    history: { replaceState() {} },
    document: {
      getElementById: (id) => (elements[id] ||= element()),
      querySelectorAll: () => [],
    },
    fetch: async (url) => {
      requests.push(url);
      if (path.basename(url) === 'manifest.json') return { ok: true, status: 200, json: async () => ({ runs }) };
      const name = path.basename(url);
      if (name in docs) return { ok: true, status: 200, json: async () => docs[name] };
      const file = path.join(__dirname, 'fixtures', name);
      return { ok: true, status: 200, json: async () => JSON.parse(fs.readFileSync(file, 'utf8')) };
    },
  };
  vm.runInNewContext(SCRIPT, context);
  await new Promise((resolve) => setImmediate(resolve));
  return {
    requests,
    notice: (elements.notice || element()).textContent,
    html: Object.values(elements).map((el) => el.innerHTML).join('\n'),
  };
}

function dataQuery(value) {
  return `?data=${encodeURIComponent(value)}`;
}

const supported = [
  ['', '.'],
  ['?data=', '.'],
  ['?cluster=kwok', '.'],
  [dataQuery('fixtures'), 'fixtures'],
  [dataQuery('fixtures/'), 'fixtures'],
  [dataQuery(PUBLISHED), PUBLISHED],
  [dataQuery(`${PUBLISHED}/`), PUBLISHED],
];

for (const [search, base] of supported) {
  test(`reads the results from ${base} for ${JSON.stringify(search)}`, async () => {
    const page = await open(search);
    assert.deepEqual(page.requests, [`${base}/manifest.json`, ...FIXTURES.map((file) => `${base}/${file}`)]);
    assert.equal(page.notice, '');
  });
}

const unsupported = [
  'my-results',
  'Fixtures',
  './fixtures',
  'fixtures/2026',
  '.',
  '/',
  'https://example.com/flowmark',
  '//example.com/flowmark',
  'http://localhost:8000/fixtures',
  `${PUBLISHED}/archive`,
  `${PUBLISHED}.example.com`,
];

for (const value of unsupported) {
  test(`sends no request for ?data=${value}`, async () => {
    const page = await open(dataQuery(value));
    assert.deepEqual(page.requests, []);
    assert.equal(page.notice, `Could not load the results: ?data= must be one of: fixtures, ${PUBLISHED}`);
  });
}

const invalidRunFiles = [
  '../results-20261014T015011Z.json',
  'archive/results-20261014T015011Z.json',
  'results-/../../other.json',
  'results-%2e%2e%2fother.json',
  'results-20261014T015011Z.json?other',
  'results-not-a-report.json',
  'results-\\..\\..\\other.json',
  'other.json',
  '',
];

for (const file of invalidRunFiles) {
  test(`does not request the listed run ${JSON.stringify(file)}`, async () => {
    const page = await open('', [file, FIXTURES[0]]);
    assert.deepEqual(page.requests, ['./manifest.json', `./${FIXTURES[0]}`]);
    assert.equal(page.notice, '');
    assert.ok(page.html.includes(`1 listed run could not be read: ${file}`));
  });
}

for (const entry of [[FIXTURES[1]], { toString: 1, valueOf: 1 }, null, 7]) {
  test(`does not request the listed non-string ${JSON.stringify(entry)}`, async () => {
    const page = await open('', [entry, FIXTURES[0]]);
    assert.deepEqual(page.requests, ['./manifest.json', `./${FIXTURES[0]}`]);
    assert.equal(page.notice, '');
    assert.ok(page.html.includes('1 listed run could not be read: '));
  });
}

test('names the unreadable runs when there is no run to show', async () => {
  const page = await open('', ['other.json']);
  assert.ok(page.html.includes('No runs to show.'));
  assert.ok(page.html.includes('1 listed run could not be read: other.json'));
});

for (const doc of [{}, null, { metadata: {} }, { sections: {} }]) {
  test(`reports a results file that holds ${JSON.stringify(doc)}`, async () => {
    const page = await open('', FIXTURES, { [FIXTURES[1]]: doc });
    assert.ok(page.html.includes(`1 listed run could not be read: ${FIXTURES[1]}`));
  });
}
