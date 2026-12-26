// SPDX-License-Identifier: Elastic-2.0

/**
 * The file name of a downloaded PDF: the one of `Content-Disposition` when the browser may read the
 * header, else one built from the invoice number. Path separators never get into a name.
 */
export function pdfFileName(disposition: string | null, fallback: string, extension = 'pdf'): string {
  const encoded = /filename\*=UTF-8''([^;]+)/i.exec(disposition ?? '')?.[1]
  // A quoted name runs to its closing quote and may hold `;` and escaped quotes.
  const [, quoted, token] = /filename=(?:"((?:\\.|[^"\\])*)"|([^;]+))/i.exec(disposition ?? '') ?? []
  const plain = quoted?.replace(/\\(.)/g, '$1') ?? token
  let name = plain
  if (encoded) {
    try {
      name = decodeURIComponent(encoded)
    } catch {
      name = plain
    }
  }
  return (name || `${fallback}.${extension}`).replace(/[/\\]/g, '-')
}
