// SPDX-License-Identifier: Elastic-2.0

import type { Role } from '@solobill/api-client'

/** Owners and members write customers and invoices. */
export function canWrite(role: Role | undefined): boolean {
  return role === 'owner' || role === 'member'
}

/** Only an owner changes the settings of a business. */
export function canManage(role: Role | undefined): boolean {
  return role === 'owner'
}
