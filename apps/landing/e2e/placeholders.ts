// SPDX-License-Identifier: Elastic-2.0

// What static-server does with the placeholders of a build, as far as the tests need it. The rule is
// the one of static-server.

const placeholder = /https:(?:\/|\\u002F|\\\/){2}__ss_(\w+?)__\.invalid/g
const openingTag = /<([A-Za-z][\w-]*)((?:\s[^<>]*?)?)(\/?)>/g
const attribute = /([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+)))?/g
const voidElements = 'area base br col embed hr img input link meta source track wbr'.split(' ')
const slashes = ['/', '\\u002F', '\\/']

const namesIn = (text: string) => [...text.matchAll(placeholder)].map((match) => match[1]!)

// An element goes when an attribute names an empty value. `data-ss-any` stays while one value is set.
function shouldRemove(attributes: string, empty: Set<string>): boolean {
  return [...attributes.matchAll(attribute)].some((match) => {
    const names = namesIn(match[2] ?? match[3] ?? match[4] ?? '')
    if (names.length === 0) return false
    return match[1] === 'data-ss-any'
      ? names.every((name) => empty.has(name))
      : names.some((name) => empty.has(name))
  })
}

// The index after the end tag of the element whose opening tag ends at `start`.
function elementEnd(text: string, tag: string, start: number): number {
  const pattern = new RegExp(`<(/?)${tag}\\b[^>]*?(/?)>`, 'gi')
  pattern.lastIndex = start
  let depth = 1
  for (let match = pattern.exec(text); match; match = pattern.exec(text)) {
    if (match[1]) depth -= 1
    else if (!match[2]) depth += 1
    if (depth === 0) return pattern.lastIndex
  }
  throw new Error(`the document ends inside the element <${tag}>`)
}

export function removeEmptyElements(text: string, empty: Set<string>): string {
  let out = ''
  let position = 0
  const tags = new RegExp(openingTag)
  for (let match = tags.exec(text); match; match = tags.exec(text)) {
    if (!shouldRemove(match[2]!, empty)) continue
    out += text.slice(position, match.index)
    const tag = match[1]!
    position =
      match[3] || voidElements.includes(tag.toLowerCase())
        ? tags.lastIndex
        : elementEnd(text, tag, tags.lastIndex)
    tags.lastIndex = position
  }
  return out + text.slice(position)
}

export function substitute(
  text: string,
  suffix: string,
  origin: string,
  values: Record<string, string>,
): string {
  const empty = new Set(namesIn(text).filter((name) => name !== 'origin' && !values[name]))
  let result = suffix === '.html' ? removeEmptyElements(text, empty) : text
  for (const slash of slashes) {
    const written = (value: string) => value.replaceAll('/', slash)
    result = result.replaceAll(`https:${slash}${slash}__ss_origin__.invalid`, written(origin))
    for (const name of [...Object.keys(values), ...empty]) {
      result = result.replaceAll(`https:${slash}${slash}__ss_${name}__.invalid`, written(values[name] ?? ''))
    }
    result = result.replaceAll(`${slash}__ss_base__`, '')
  }
  return result
}
