// SPDX-License-Identifier: Elastic-2.0

import { mkdir, readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { dirname, join, sep } from 'node:path'

/** Run after prerendering so neither the crawler nor the sitemap sees the aliases. */
export async function writeEnglishAliases(
  root: string,
  baseURL: string,
  locales: readonly [string, ...string[]],
) {
  const base = baseURL.replace(/\/+$/, '')
  const [english] = locales
  // Duxt also emits redirect trees for locales this site does not serve.
  for (const dir of await readdir(root, { withFileTypes: true })) {
    if (dir.isDirectory() && /^[a-z]{2}-[A-Z]{2}$/.test(dir.name) && !locales.includes(dir.name))
      await rm(join(root, dir.name), { recursive: true })
  }
  for (const file of await readdir(root, { recursive: true })) {
    const parts = file.split(sep)
    if (parts.pop() !== 'index.html') continue
    const first = parts[0] ?? ''
    if (first === english || first.startsWith('_') || ['devtools', 'assets', '404', '200'].includes(first))
      continue

    const path = join(root, file)
    const html = await readFile(path, 'utf8')
    // Duxt writes section redirects outside the router, without the mount or trailing slash.
    const target =
      /^<!DOCTYPE html><html><head><script>location\.replace\("(\/[^"]+)"/.exec(html)?.[1] ??
      /^<!DOCTYPE html><html><head><meta http-equiv="refresh" content="0; url=(\/[^"]+)"/.exec(html)?.[1]
    if (target && !target.startsWith('//')) {
      const mounted = base && target.startsWith(base + '/') ? target : base + target
      await writeFile(path, html.replaceAll(target, mounted.replace(/\/*$/, '/')))
    }
    if (locales.includes(first)) continue
    if (first && !target && !html.includes('rel="canonical"')) continue

    const url = [base, ...parts.map(encodeURIComponent), '']
      .join('/')
      .replaceAll('&', '&amp;')
      .replaceAll('"', '&quot;')
    const alias = join(root, english, file)
    await mkdir(dirname(alias), { recursive: true })
    await writeFile(
      alias,
      `<!doctype html><meta http-equiv="refresh" content="0; url=${url}"><a href="${url}">${url}</a>\n`,
      { flag: 'wx' },
    )
  }
}
