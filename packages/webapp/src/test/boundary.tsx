import { Component, type ReactNode } from 'react'

/** Renders a crash as an alert so a test can assert the app did not crash. */
export class Boundary extends Component<{children: ReactNode}, {error?: Error}> {
  state: {error?: Error} = {}

  static getDerivedStateFromError(error: Error) {
    return {error}
  }

  render() {
    return this.state.error
      ? <p role="alert">crashed: {this.state.error.message}</p>
      : this.props.children
  }
}
