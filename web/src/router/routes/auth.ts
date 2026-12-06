/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { RouteRecordRaw } from 'vue-router'

export const authRoutes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'login',
    component: () => import('../../views/LoginView.vue'),
  },
  {
    path: '/accept-invite',
    name: 'accept-invite',
    component: () => import('../../views/AcceptInviteView.vue'),
  },
]
