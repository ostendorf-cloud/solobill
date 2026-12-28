// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { substitute } from '../../landing/e2e/placeholders.ts'
import { releaseInfo } from '../../version.ts'

test('local builds have no release and tags have one prefix', () => {
  for (const version of [undefined, '', ' ', 'dev']) {
    assert.deepEqual(releaseInfo(version), { tag: '', url: '' })
  }
  assert.deepEqual(releaseInfo('v1.2.3'), releaseInfo('1.2.3'))
})

const notes = 'https://github.com/ostendorf-cloud/solobill/releases/tag/'
const version = process.env.VERSION?.trim()
const tag = version && version !== 'dev' ? (version.startsWith('v') ? version : `v${version}`) : ''
const addresses = { imprint_url: 'https://example.com/imprint', privacy_url: 'https://example.com/privacy' }

for (const locale of ['en-US', 'de-DE']) {
  const german = locale === 'de-DE'
  const path = `../.output/public/${german ? 'de-DE/' : ''}getting-started/run-solobill/index.html`
  for (const legal of [true, false]) {
    test(`generated ${locale} footer with legal addresses ${legal}`, () => {
      const html = readFileSync(new URL(path, import.meta.url), 'utf8')
      assert.match(html, /<title>[^<]*Solobill/)
      const footer = html.match(/<footer\b[^>]*>.*?<\/footer>/s)?.[0]
      assert.ok(footer)
      const rendered = substitute(footer, '.html', 'https://example.com', legal ? addresses : {})
      const anchors = [...rendered.matchAll(/<a\b[^>]*href="([^"]*)"[^>]*>(.*?)<\/a>/gs)]
      const links = anchors.filter(
        ([, href]) => href.startsWith(notes) || Object.values(addresses).includes(href),
      )
      const expected = legal ? Object.values(addresses) : []
      const build = german ? 'Entwicklungsversion' : 'Development build'
      if (tag) {
        expected.push(notes + tag)
        const release = links.at(-1)
        assert.ok(release)
        assert.equal(release[2], tag)
        const label = german ? 'Versionshinweise zu Solobill' : 'Release notes for Solobill'
        assert.ok(release[0].includes(`aria-label="${label} ${tag}"`))
        assert.ok(!rendered.includes(build))
      } else {
        assert.equal(rendered.split(`<span>${build}</span>`).length, 2)
        assert.ok(anchors.every(([anchor]) => !anchor.includes(build)))
      }
      assert.deepEqual(
        links.map(([, href]) => href),
        expected,
      )
    })
  }
}
