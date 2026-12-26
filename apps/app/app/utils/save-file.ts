// SPDX-License-Identifier: Elastic-2.0

/** Saves a downloaded file under a name. */
export function saveFile(content: Blob, name: string) {
  const url = URL.createObjectURL(content)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  document.body.append(link)
  link.click()
  link.remove()
  // The download starts after the click returns.
  setTimeout(() => URL.revokeObjectURL(url), 60_000)
}
