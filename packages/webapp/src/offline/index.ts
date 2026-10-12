import { type Entry } from '../store/entry'

export interface TreelikeChild {
  type: string
  hash: string
  name: string
  data?: Entry
}

export interface Treelike {
  type: string
  hash: string
  data: TreelikeChild[]
}

export interface OfflineDatabase {
  open: () => Promise<void>
  close: () => void
  sync: () => Promise<void>
  onEntries: (entries: Entry[]) => void
}

type TaskItem<T> = {
  resolve: (result: T) => void
  reject: (error: unknown) => void
  run: () => Promise<T>
}

type Generation = {
  root: Treelike
  trees: Map<string, Treelike>
  entries: Entry[]
}

export function createOfflineDatabase(baseUrl: string | URL): OfflineDatabase {
  const version = 2

  class TaskExecutor<T> {
    taskQueue: TaskItem<T>[] = []
    maxRunningCount: number
    runningCount = 0

    constructor(max: number) {
      this.maxRunningCount = max
    }

    queue(run: () => Promise<T>) {
      const task = new Promise<T>((resolve, reject) => {
        this.taskQueue.push({resolve, reject, run})
      })
      this.execute()
      return task
    }

    execute() {
      if (!this.taskQueue.length) return
      if (this.runningCount >= this.maxRunningCount) return

      this.runningCount++
      const task = this.taskQueue.shift()!
      task.run()
        .then(task.resolve, task.reject)
        .finally(() => {
          this.runningCount--
          this.execute()
        })
      this.execute()
    }
  }

  class TreeNotFoundError extends Error {}

  class TreeDatabase {
    db!: IDBDatabase

    open() {
      return new Promise<void>((resolve, reject) => {
        if (!('indexedDB' in globalThis)) {
          reject(new Error('IndexedDb is not supported'))
          return
        }
        const request = globalThis.indexedDB.open('gallery', version)
        request.onsuccess = () => {
          this.db = request.result
          resolve()
        }
        request.onupgradeneeded = (event: IDBVersionChangeEvent) => {
          this.upgrade(request.result, event.oldVersion)
        }
        request.onerror = () => reject(request.error)
      })
    }

    close() {
      this.db?.close()
    }

    upgrade(db: IDBDatabase, oldVersion: number) {
      if (oldVersion === 0) db.createObjectStore('trees')
      console.log(`Upgrade offline database with version ${version}`)
    }

    replaceGeneration(generation: Generation) {
      return new Promise<void>((resolve, reject) => {
        const transaction = this.db?.transaction(['trees'], 'readwrite')
        if (!transaction) {
          reject(new Error('Failed to create a database transaction'))
          return
        }

        const store = transaction.objectStore('trees')
        const keys = new Set<IDBValidKey>(generation.trees.keys())
        keys.add('root')
        for (const tree of generation.trees.values()) {
          store.put(tree, tree.hash)
        }
        store.put(generation.root, 'root')

        const request = store.openCursor()
        request.onsuccess = () => {
          const cursor = request.result
          if (!cursor) return
          if (!keys.has(cursor.key)) cursor.delete()
          cursor.continue()
        }
        request.onerror = () => reject(request.error)
        transaction.onabort = () => reject(transaction.error)
        transaction.onerror = () => reject(transaction.error)
        transaction.oncomplete = () => resolve()
      })
    }

    getTree(hash: string) {
      return new Promise<Treelike>((resolve, reject) => {
        const transaction = this.db?.transaction(['trees'], 'readonly')
        if (!transaction) {
          reject(new Error('Failed to create a database transaction'))
          return
        }

        const request = transaction.objectStore('trees').get(hash)
        request.onsuccess = () => {
          if (request.result) {
            resolve(request.result)
            return
          }
          reject(new TreeNotFoundError(`Could not find tree by key ${hash}`))
        }
        request.onerror = () => reject(request.error)
        transaction.onabort = () => reject(transaction.error)
        transaction.onerror = () => reject(transaction.error)
      })
    }
  }

  class ClientError extends Error {
    response: Response

    constructor(message: string, response: Response) {
      super(message)
      this.response = response
    }
  }

  const fetchExecutor = new TaskExecutor<Treelike>(8)
  const treeDatabase = new TreeDatabase()
  let syncTail = Promise.resolve()

  function isTreelike(value: unknown): value is Treelike {
    if (value === null || typeof value !== 'object') return false
    if (!('type' in value) || typeof value.type !== 'string') return false
    if (!('hash' in value) || typeof value.hash !== 'string') return false
    return 'data' in value && Array.isArray(value.data)
  }

  async function fetchTreeDirect(hash: string) {
    const treeUrl = new URL(`api/database/tree/${hash}.json`, baseUrl)
    const response = await fetch(treeUrl)
    if (!response.ok) {
      throw new ClientError(`Failed to fetch tree ${hash}`, response)
    }
    const tree: unknown = await response.json()
    if (!isTreelike(tree)) throw new Error(`Invalid tree response for ${hash}`)
    if (hash !== 'root' && tree.hash !== hash) {
      throw new Error(`Tree ${hash} returned hash ${tree.hash}`)
    }
    return tree
  }

  function fetchTree(hash: string) {
    return fetchExecutor.queue(() => fetchTreeDirect(hash))
  }

  async function fetchRoot() {
    try {
      return await fetchTree('root')
    } catch (error) {
      if (error instanceof ClientError && error.response.status === 404) {
        return undefined
      }
      throw error
    }
  }

  async function readServerTree(hash: string) {
    try {
      return await treeDatabase.getTree(hash)
    } catch (error) {
      if (!(error instanceof TreeNotFoundError)) throw error
      return fetchTree(hash)
    }
  }

  async function loadGeneration(
    root: Treelike,
    readTree: (hash: string) => Promise<Treelike>,
  ): Promise<Generation> {
    const trees = new Map<string, Treelike>()
    const seenHashes = new Set<string>()

    async function visit(tree: Treelike): Promise<Entry[]> {
      if (seenHashes.has(tree.hash)) return []
      seenHashes.add(tree.hash)
      trees.set(tree.hash, tree)

      const entries: Entry[] = []
      const childLoads: Promise<Entry[]>[] = []
      for (const child of tree.data) {
        if (child.type === 'entry' && child.data) entries.push(child.data)
        if (child.type === 'tree' && !seenHashes.has(child.hash)) {
          childLoads.push(readTree(child.hash).then(visit))
        }
      }
      const childEntries = await Promise.all(childLoads)
      for (const children of childEntries) {
        for (const entry of children) entries.push(entry)
      }
      return entries
    }

    return {root, trees, entries: await visit(root)}
  }

  function loadCachedGeneration(root: Treelike) {
    return loadGeneration(root, hash => treeDatabase.getTree(hash))
  }

  function loadServerGeneration(root: Treelike) {
    return loadGeneration(root, readServerTree)
  }

  async function loadCurrentGeneration(root: Treelike) {
    try {
      return await loadServerGeneration(root)
    } catch (error) {
      const missingChild = error instanceof ClientError
        && error.response.status === 404
      if (!missingChild) throw error

      const refreshedRoot = await fetchRoot()
      if (!refreshedRoot || refreshedRoot.hash === root.hash) throw error
      return loadServerGeneration(refreshedRoot)
    }
  }

  function publishEntries(
    entries: Entry[],
    onEntries: (entries: Entry[]) => void,
  ) {
    const seenHashes = new Set<string>()
    const uniqueEntries: Entry[] = []
    for (const entry of entries) {
      if (seenHashes.has(entry.hash)) continue
      seenHashes.add(entry.hash)
      uniqueEntries.push(entry)
    }
    onEntries(uniqueEntries)
    return uniqueEntries.length
  }

  async function sync() {
    const root = await fetchRoot()
    if (!root) return

    const databaseRoot = await treeDatabase.getTree('root').catch(error => {
      if (error instanceof TreeNotFoundError) return undefined
      throw error
    })
    if (databaseRoot?.hash === root.hash) {
      let databaseGeneration: Generation | undefined
      try {
        databaseGeneration = await loadCachedGeneration(databaseRoot)
      } catch (error) {
        if (!(error instanceof TreeNotFoundError)) throw error
        console.log(`Could not load the authorized offline database: ${error}`)
      }
      if (databaseGeneration) {
        console.log('Loading entries from offline database')
        const count = publishEntries(
          databaseGeneration.entries,
          database.onEntries,
        )
        console.log(`All ${count} entries loaded from offline database`)
        console.log('Offline database is in sync with server database')
        return
      }
    }

    console.log('Loading entries from server for offline database')
    const generation = await loadCurrentGeneration(root)
    await treeDatabase.replaceGeneration(generation)
    const count = publishEntries(generation.entries, database.onEntries)
    console.log(`All ${count} entries loaded from server`)
  }

  const database: OfflineDatabase = {
    open: () => treeDatabase.open(),
    close: () => treeDatabase.close(),
    sync() {
      const result = syncTail.then(sync, sync)
      syncTail = result.catch(() => undefined)
      return result
    },
    onEntries(_entries: Entry[]) {},
  }

  return database
}
