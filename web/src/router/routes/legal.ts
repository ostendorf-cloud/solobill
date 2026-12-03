import type { RouteRecordRaw } from 'vue-router'

// The terms of use (issue #164). The path under the language prefix is the
// one govue fixes, /de/terms and /en/terms (legalPath). A visitor needs no
// session to read it: the view never calls the API, and the shell shows the
// links of a signed in user only when /me answers.
//
// govue's /agb alias and the redirect of /terms by language are
// language.HandleLegal, which the frontend server's app mode does not offer.
// An unprefixed /terms reaches this route through withLocale's redirect.
export const legalRoutes: RouteRecordRaw[] = [
  {
    path: '/terms',
    name: 'terms',
    component: () => import('../../views/TermsView.vue'),
  },
]
