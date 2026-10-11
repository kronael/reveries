export default class NoSkipsReporter {
  skipped = []

  onTestEnd(test, result) {
    if (result.status === 'skipped' || test.expectedStatus === 'skipped') {
      this.skipped.push(test.titlePath().join(' › '))
    }
  }

  onEnd() {
    if (!this.skipped.length) return
    console.error(`Failed: required suite skipped ${this.skipped.length} tests`)
    for (const title of this.skipped) console.error(`- ${title}`)
    return { status: 'failed' }
  }
}
