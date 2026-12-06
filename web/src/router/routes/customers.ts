/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { RouteRecordRaw } from 'vue-router'

// Customer list with create, edit and soft delete (issue #72).
export const customerRoutes: RouteRecordRaw[] = [
  {
    path: '/customers',
    name: 'customers',
    component: () => import('../../views/CustomersView.vue'),
    meta: { nav: { labelKey: 'customers.nav', order: 30 } },
  },
]
