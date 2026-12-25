// SPDX-License-Identifier: Elastic-2.0

/**
 * The file name of a downloaded PDF: the one of `Content-Disposition` when the browser may read the
 * header, else one built from the invoice number. Path separators never get into a name.
 */
export function pdfFileName(disposition: string | null, fallback: string): string {
  const encoded = /filename\*=UTF-8''([^;]+)/i.exec(disposition ?? '')?.[1]
  const plain = /filename="?([^";]+)"?/i.exec(disposition ?? '')?.[1]
  let name = plain
  if (encoded) {
    try {
      name = decodeURIComponent(encoded)
    } catch {
      name = plain
    }
  }
  return (name || `${fallback}.pdf`).replace(/[/\\]/g, '-')
}
