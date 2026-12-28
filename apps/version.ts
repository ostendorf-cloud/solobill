// SPDX-License-Identifier: Elastic-2.0

/** The release built into the static files. Local builds have no release notes. */
export function releaseInfo(version?: string) {
  const value = version?.trim()
  const tag = !value || value === 'dev' ? '' : `v${value.replace(/^v/, '')}`
  return {
    tag,
    url: tag ? `https://github.com/ostendorf-cloud/solobill/releases/tag/${tag}` : '',
  }
}
