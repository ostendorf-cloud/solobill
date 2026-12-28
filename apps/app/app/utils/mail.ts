// SPDX-License-Identifier: Elastic-2.0

/** UUIDv7 stores the creation time in its first 48 bits. */
export function mailAttemptId() {
  const random = crypto.randomUUID()
  const stamp = Date.now().toString(16).padStart(12, '0')
  return stamp.slice(0, 8) + '-' + stamp.slice(8) + '-7' + random.slice(15)
}

export const mailKeys = {
  host: 'mail.host',
  username: 'mail.username',
  sender_name: 'mail.sender_name',
  sender: 'mail.sender',
  reply_to: 'mail.reply_to',
  bcc: 'mail.bcc',
  sending: 'mail.sending',
  accepted: 'mail.accepted',
  failed: 'mail.failed',
  unknown: 'mail.unknown',
  dns: 'mail.dns',
  connection: 'mail.connection',
  tls: 'mail.tls',
  authentication: 'mail.authentication',
  refused: 'mail.refused',
  attachment: 'mail.attachment',
} as const
