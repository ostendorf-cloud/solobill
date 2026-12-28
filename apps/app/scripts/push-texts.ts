// SPDX-License-Identifier: Elastic-2.0

// Keep the install and notification names in sync with app.name. The worker reads
// translated push.message texts from push-texts.json. --check only compares files.
import { readdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { format, resolveConfig } from 'prettier'
import source from '../i18n/locales/en-US.json' with { type: 'json' }
import { flatten, type Messages } from './i18n-check-lib.ts'

const root = fileURLToPath(new URL('..', import.meta.url))
const name = source.app.name
const prefix = 'push.message.'

const texts: Record<string, Record<string, string>> = {}
const dir = join(root, 'i18n', 'locales')
for (const file of (await readdir(dir)).filter((name) => name.endsWith('.json')).sort()) {
  const flat = flatten(JSON.parse(await readFile(join(dir, file), 'utf8')) as Messages)
  texts[file.replace(/\.json$/, '')] = Object.fromEntries(
    Object.entries(flat)
      .filter(([key]) => key.startsWith(prefix))
      .map(([key, text]) => {
        const resolved = text.replaceAll("@:{'app.name'}", name)
        if (resolved.includes('@:')) throw new Error(`Unresolved link in ${file}: ${key}`)
        return [key.slice(prefix.length), resolved]
      }),
  )
}
async function update(file: string, output: string) {
  const target = join(root, 'public', file)
  if (process.argv.includes('--check')) {
    if ((await readFile(target, 'utf8').catch(() => '')) !== output) {
      console.error(`public/${file} is stale. Run \`task generate:web-push\`.`)
      process.exitCode = 1
    }
  } else {
    await writeFile(target, output)
  }
}

await update('push-texts.json', `${JSON.stringify(texts, null, 2)}\n`)
const manifest = JSON.parse(await readFile(join(root, 'public/manifest.json'), 'utf8'))
manifest.name = manifest.short_name = name
const filepath = join(root, 'public/manifest.json')
await update(
  'manifest.json',
  await format(JSON.stringify(manifest), { ...(await resolveConfig(filepath)), filepath }),
)
const worker = await readFile(join(root, 'public/sw.js'), 'utf8')
const title = /^ {4}title: '[^']*',/m
if (!title.test(worker)) throw new Error('Missing notification title in sw.js')
await update('sw.js', worker.replace(title, `    title: '${name}',`))
