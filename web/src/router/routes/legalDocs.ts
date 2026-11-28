import type { RouteRecordRaw } from 'vue-router'

// The privacy notice and the data processing agreement of the app (issue
// #165). The privacy path under the language prefix is the one govue fixes,
// /de/privacy and /en/privacy (legalPath). govue has no page for an agreement,
// so /de/dpa and /en/dpa are the app's own. A visitor needs no session to
// read either: the views never call the API, and the shell shows the links of
// a signed in user only when /me answers.
//
// govue's /datenschutz and /avv aliases and the redirect of /privacy by
// language are language.HandleLegal, which the frontend server's app mode does
// not offer. An unprefixed /privacy reaches this route through withLocale's
// redirect.
export const legalDocRoutes: RouteRecordRaw[] = [
  {
    path: '/privacy',
    name: 'privacy',
    component: () => import('../../views/PrivacyView.vue'),
  },
  {
    path: '/dpa',
    name: 'dpa',
    component: () => import('../../views/AvvView.vue'),
  },
]
