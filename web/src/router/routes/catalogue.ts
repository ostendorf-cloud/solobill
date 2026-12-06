/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { RouteRecordRaw } from 'vue-router'

// Catalogue list with create, edit and soft delete (issue #72).
export const catalogueRoutes: RouteRecordRaw[] = [
  {
    path: '/catalogue',
    name: 'catalogue',
    component: () => import('../../views/CatalogueView.vue'),
    meta: { nav: { labelKey: 'catalogue.nav', order: 40 } },
  },
]
