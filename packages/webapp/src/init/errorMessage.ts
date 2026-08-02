export function getActionableErrorMessage(error: unknown): string {
  let current: unknown = error
  let message = `${error}`
  const seen = new Set<unknown>()
  while (current instanceof Error && !seen.has(current)) {
    seen.add(current)
    message = current.message
    current = current.cause
  }
  if (current !== undefined && !(current instanceof Error)) {
    message = `${current}`
  }
  return message
}
