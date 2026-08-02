import type {
  TAst,
  TPlugin,
  TPluginManager,
  TQueryAst,
  TQueryContext,
  TQueryPlugin,
} from "@home-gallery/types";
import {toAbsoluteUrl} from "../utils/toAbsoluteUrl";

type TSemanticEmbedding = {
  model: string
  version: string
  data: number[]
}

type TStoredEmbedding = TSemanticEmbedding & {
  schema: number
  dimensions: number
  encoding: 'float32'
}

type TSemanticScore = {
  embedding: TSemanticEmbedding
  scores: WeakMap<object, number>
}

type TSemanticQueryState = {
  comparisons: WeakMap<TQueryAst, TSemanticScore | null>
  scores: TSemanticScore[]
}

const MAX_CACHE_ENTRIES = 32
const MIN_SIMILARITY = 0.5
const embeddingCache = new Map<string, Promise<TSemanticEmbedding>>()

const SemanticQueryPlugin: TPlugin = {
  name: 'semantic',
  version: '1.0',
  async initialize(manager: TPluginManager) {
    manager.register('query', semanticQuery)
  }
}

export default SemanticQueryPlugin

const semanticQuery: TQueryPlugin = {
  name: 'semantic',
  order: 10,
  transformRules: [
    {
      types: ['query'],
      transform: transformSemanticQuery,
    },
    {
      types: ['keyValue'],
      keys: ['semantic'],
      transform(ast) {
        const valueAst = ast.value as TAst
        return {
          ...ast,
          type: 'cmp',
          op: ':',
          value: {
            type: 'text',
            value: `${valueAst?.value || ''}`,
            col: valueAst?.col ?? ast.col,
          }
        }
      }
    },
  ],
  async prepareQuery(ast, context) {
    const comparisons = findAst(ast, child => (
      child.type == 'cmp' &&
      child.key == 'semantic' &&
      child.op == ':'
    ))
    const preparedComparisons = new WeakMap<TQueryAst, TSemanticScore | null>()
    const scores: TSemanticScore[] = []
    for (const comparison of comparisons) {
      const value = comparison.value as TAst
      const text = `${value?.value || ''}`.trim()
      if (!text) {
        preparedComparisons.set(comparison, null)
        continue
      }
      const embedding = await getTextEmbedding(text)
      const score: TSemanticScore = {
        embedding,
        scores: new WeakMap<object, number>(),
      }
      preparedComparisons.set(comparison, score)
      scores.push(score)
    }
    context.plugin.semantic = {
      comparisons: preparedComparisons,
      scores,
    } satisfies TSemanticQueryState
  },
  queryHandler(ast, context) {
    return handleSemanticCmp(ast, context) || handleSemanticOrder(ast, context)
  }
}

function transformSemanticQuery(ast: TAst): TAst {
  const value = transformFreeText(ast.value as TAst)
  if (!ast.orderBy && findAst(value, child => (
    (child.type == 'keyValue' || child.type == 'cmp') &&
    child.key == 'semantic'
  )).length) {
    return {...ast, value, orderBy: semanticOrder(ast.col)}
  }
  return {...ast, value}
}

function transformFreeText(ast: TAst | undefined): TAst | undefined {
  if (!ast) {
    return ast
  }
  if (isBareText(ast)) {
    return semanticComparison(collectText(ast).join(' ').trim(), ast.col)
  }
  if (
    (ast.type == 'terms' || ast.type == 'and') &&
    Array.isArray(ast.value)
  ) {
    const bare = ast.value.filter(child => isBareText(child))
    const explicit = ast.value
      .filter(child => !isBareText(child))
      .map(child => transformFreeText(child) || child)
    if (!bare.length) {
      return {...ast, value: explicit}
    }
    const text = bare.flatMap(child => collectText(child)).join(' ').trim()
    return {
      ...ast,
      value: [semanticComparison(text, bare[0].col), ...explicit],
    }
  }
  if (Array.isArray(ast.value)) {
    return {
      ...ast,
      value: ast.value.map(child => transformFreeText(child) || child),
    }
  }
  if (
    (ast.type == 'not' || ast.type == 'paren') &&
    typeof ast.value == 'object'
  ) {
    return {...ast, value: transformFreeText(ast.value) || ast.value}
  }
  return ast
}

function semanticComparison(text: string, col: number): TAst {
  return {
    type: 'cmp',
    key: 'semantic',
    op: ':',
    value: {type: 'text', value: text, col},
    col,
  }
}

function semanticOrder(col: number): TAst {
  return {
    type: 'orderBy',
    value: {type: 'orderKey', value: 'semantic', col},
    direction: 'desc',
    col,
  }
}

function isBareText(ast: TAst | undefined): boolean {
  if (!ast) {
    return false
  }
  if (['value', 'text', 'identifier'].includes(ast.type)) {
    return true
  }
  if (ast.type == 'terms' && Array.isArray(ast.value)) {
    return ast.value.every(child => isBareText(child))
  }
  return false
}

function collectText(ast: TAst): string[] {
  if (Array.isArray(ast.value)) {
    return ast.value.flatMap(child => collectText(child))
  }
  return typeof ast.value == 'string' ? [ast.value] : []
}

function findAst(
  ast: TAst | undefined,
  predicate: (ast: TAst) => boolean,
): TQueryAst[] {
  if (!ast) {
    return []
  }
  const result = predicate(ast) ? [ast as TQueryAst] : []
  if (Array.isArray(ast.value)) {
    return result.concat(...ast.value.map(child => findAst(child, predicate)))
  }
  if (typeof ast.value == 'object') {
    result.push(...findAst(ast.value, predicate))
  }
  if (ast.orderBy) {
    result.push(...findAst(ast.orderBy, predicate))
  }
  return result
}

async function getTextEmbedding(text: string): Promise<TSemanticEmbedding> {
  const key = text.toLocaleLowerCase()
  const cached = embeddingCache.get(key)
  if (cached) {
    embeddingCache.delete(key)
    embeddingCache.set(key, cached)
    return cached
  }

  const request = fetch(toAbsoluteUrl('text-embed'), {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({text}),
  }).then(async response => {
    const body = await response.json().catch(() => ({}))
    if (!response.ok) {
      const message = body?.error?.message || `HTTP ${response.status}`
      throw new Error(`Semantic search failed: ${message}`)
    }
    if (
      body?.model != 'siglip' ||
      typeof body?.version != 'string' ||
      !isVector(body?.data)
    ) {
      throw new Error('Semantic search failed: invalid ML API response')
    }
    return {
      model: body.model,
      version: body.version,
      data: body.data,
    }
  }).catch(error => {
    embeddingCache.delete(key)
    throw error
  })

  embeddingCache.set(key, request)
  while (embeddingCache.size > MAX_CACHE_ENTRIES) {
    const oldest = embeddingCache.keys().next().value
    if (oldest === undefined) {
      break
    }
    embeddingCache.delete(oldest)
  }
  return request
}

function handleSemanticCmp(
  ast: TQueryAst,
  context: TQueryContext,
): boolean {
  if (ast.type != 'cmp' || ast.key != 'semantic' || ast.op != ':') {
    return false
  }
  const state: TSemanticQueryState | undefined = context.plugin.semantic
  const score = state?.comparisons.get(ast)
  ast.filter = score ? entry => scoreEntry(entry, score) : () => false
  return true
}

function handleSemanticOrder(
  ast: TQueryAst,
  context: TQueryContext,
): boolean {
  if (ast.type != 'orderKey' || ast.value != 'semantic') {
    return false
  }
  const state: TSemanticQueryState | undefined = context.plugin.semantic
  const scores = state?.scores || []
  ast.scoreFn = entry => scores.reduce(
    (max, score) => Math.max(max, score.scores.get(entry) ?? -1),
    -1,
  )
  ast.direction = 'desc'
  return true
}

function scoreEntry(entry: object, score: TSemanticScore): boolean {
  const stored = getStoredEmbedding(entry)
  if (!stored || !sameSpace(stored, score.embedding)) {
    return false
  }
  const similarity = cosineSimilarity(stored.data, score.embedding.data)
  score.scores.set(entry, similarity)
  return similarity >= MIN_SIMILARITY
}

function getStoredEmbedding(entry: object): TStoredEmbedding | null {
  const value = (entry as {semanticEmbedding?: unknown}).semanticEmbedding
  if (!value || typeof value != 'object') {
    return null
  }
  const embedding = value as Partial<TStoredEmbedding>
  if (
    embedding.schema != 1 ||
    embedding.model != 'siglip' ||
    typeof embedding.version != 'string' ||
    embedding.encoding != 'float32' ||
    !isVector(embedding.data) ||
    embedding.dimensions != embedding.data.length
  ) {
    return null
  }
  return embedding as TStoredEmbedding
}

function sameSpace(
  stored: TStoredEmbedding,
  query: TSemanticEmbedding,
): boolean {
  return stored.model == query.model &&
    stored.version == query.version &&
    stored.dimensions == query.data.length
}

function isVector(value: unknown): value is number[] {
  return Array.isArray(value) &&
    value.length > 0 &&
    value.every(item => typeof item == 'number' && Number.isFinite(item))
}

function cosineSimilarity(a: number[], b: number[]): number {
  let dot = 0
  let magnitudeA = 0
  let magnitudeB = 0
  for (let index = 0; index < a.length; index++) {
    dot += a[index] * b[index]
    magnitudeA += a[index] * a[index]
    magnitudeB += b[index] * b[index]
  }
  const denominator = Math.sqrt(magnitudeA) * Math.sqrt(magnitudeB)
  return denominator ? dot / denominator : -1
}
