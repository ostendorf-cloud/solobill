// SPDX-License-Identifier: Elastic-2.0

import type { Reporter, TestCase, TestResult, TestStep } from '@playwright/test/reporter'

// Playwright assertion errors and action logs can include form values and callback URLs.
export default class ImageReporter implements Reporter {
  onStepEnd(_test: TestCase, _result: TestResult, step: TestStep) {
    if (step.category === 'test.step') console.log(step.error ? 'Failed' : 'Passed', step.title)
  }

  onTestEnd(test: TestCase, result: TestResult) {
    console.log(result.status, test.title)
  }
}
