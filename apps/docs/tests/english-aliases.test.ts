// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = '.output/public'
const base = '/__ss_base__/'
const read = (file: string) => readFileSync(join(root, file), 'utf8')

test('each English alias redirects to a real page under exactly one base', () => {
  const aliases = readdirSync(join(root, 'en-US'), { recursive: true, encoding: 'utf8' })
  for (const route of [
    '',
    'getting-started/',
    'getting-started/run-solobill/',
    'api/businesses/createbusiness/',
  ]) {
    assert.ok(aliases.includes(route + 'index.html'), route)
  }
  for (const file of aliases) {
    assert.doesNotMatch(file, /^(?:de-DE|en-US|devtools|assets|_|404|200)/)
    if (!file.endsWith('index.html')) continue
    const target = base + file.slice(0, -'index.html'.length)
    const html = read('en-US/' + file)
    assert.ok(html.includes(`http-equiv="refresh" content="0; url=${target}"`), file)
    assert.ok(html.includes(`href="${target}"`), file)
    assert.doesNotMatch(html, /canonical|alternate/)
    assert.ok(existsSync(join(root, file)), file)
  }
})

test('both locale roots and folders lead to their own first page', () => {
  for (const locale of ['', 'de-DE/']) {
    for (const folder of ['', 'getting-started/']) {
      const html = read(locale + folder + 'index.html')
      assert.ok(html.includes(`url=${base}${locale}getting-started/run-solobill/"`), html.slice(0, 250))
    }
  }
})

test('sitemaps, canonical links and alternates omit the alias tree', () => {
  for (const locale of ['en-US', 'de-DE']) {
    const sitemap = read('__sitemap__/' + locale + '.xml')
    assert.doesNotMatch(sitemap, /\/en-US\//)
    const prefix = locale === 'en-US' ? '' : 'de-DE/'
    const html = read(prefix + 'getting-started/run-solobill/index.html')
    const links = html.match(/<link [^>]*rel="(?:canonical|alternate)"[^>]*>/g)
    assert.ok(links && links.length > 1)
    assert.doesNotMatch(links.join(''), /\/en-US\//)
    assert.ok(
      links.some((link) =>
        link.includes(
          `rel="canonical" href="https://__ss_origin__.invalid${base}${prefix}getting-started/run-solobill/"`,
        ),
      ),
    )
  }
})

test('old guide links stay under the mount in the requested language', () => {
  for (const prefix of ['', 'de-DE/']) {
    const html = read(prefix + 'guides/connect-casecount/index.html')
    const target = prefix + 'guides/use-an-api-token/'
    assert.ok(html.includes('url=' + base + target + '"'), html.slice(0, 300))
    if (html.includes('location.replace('))
      assert.ok(html.includes('location.replace("' + base + target + '"'), html.slice(0, 300))
    assert.ok(existsSync(join(root, target, 'index.html')))
  }
  assert.deepEqual(
    readdirSync(root)
      .filter((name) => /^[a-z]{2}-[A-Z]{2}$/.test(name))
      .sort(),
    ['de-DE', 'en-US'],
  )
})
