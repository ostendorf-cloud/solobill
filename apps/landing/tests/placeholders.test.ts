// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { substitute } from '../e2e/placeholders'

const value = (name: string) => `https://__ss_${name}__.invalid`

describe('the stand-in for static-server', () => {
  it('removes an element with an empty value, with what is inside', () => {
    const html = `<p><a href="${value('a')}"><a>x</a></a>y</p>`
    expect(substitute(html, '.html', 'https://example.com', {})).toBe('<p>y</p>')
  })

  it('keeps an element while one value of data-ss-any is set', () => {
    const html = `<div data-ss-any="${value('a')} ${value('b')}">x</div>`
    expect(substitute(html, '.html', 'https://example.com', { b: 'on' })).toBe(
      '<div data-ss-any=" on">x</div>',
    )
  })
})
