type Level = 'trace' | 'debug' | 'info' | 'warn' | 'error'

type BrowserLogger = Record<Level, (...args: unknown[]) => void>

type BrowserLoggerFactory = {
  (module: string): BrowserLogger
  setLevel: (level: Level) => void
}

const levels: Level[] = ['trace', 'debug', 'info', 'warn', 'error']
let minimumLevel: Level = 'info'

function write(level: Level, module: string, args: unknown[]) {
  if (levels.indexOf(level) < levels.indexOf(minimumLevel))
    return

  const method = level == 'trace' ? 'debug' : level
  console[method]({levelName: level, module}, ...args)
}

function createLogger(module: string): BrowserLogger {
  return Object.fromEntries(levels.map(level => [
    level,
    (...args: unknown[]) => write(level, module, args),
  ])) as BrowserLogger
}

const Logger = ((module: string) => createLogger(module)) as BrowserLoggerFactory
Logger.setLevel = level => {
  minimumLevel = level
}

export default Logger
