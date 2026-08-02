import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { spawnSync } from 'node:child_process'
import test from 'node:test'

import nearley from 'nearley'

import {
  orAst,
  parse,
  stringifyAst,
  traverseAst,
  valueAst,
} from '../../packages/query/src/index.js'
import grammar from '../../packages/query/src/parser/grammar.js'

import { assertParity } from './compare.mjs'

const parityBinary = process.env.PARITY_BIN

function runGo(inputs) {
  const result = spawnSync(parityBinary, ['query.parser'], {
    encoding: 'utf8',
    input: JSON.stringify({ inputs }),
    maxBuffer: 4 * 1024 * 1024,
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

function runGoPluginAST() {
  const result = spawnSync(parityBinary, ['query.parser'], {
    encoding: 'utf8',
    input: JSON.stringify({ operation: 'plugin-ast' }),
  })
  assert.equal(result.status, 0, result.stderr)
  return JSON.parse(result.stdout)
}

async function oracleInput(input) {
  try {
    const ast = await parse(input.text)
    let resultCount = 1
    if (input.text.trim().length) {
      const parser = new nearley.Parser(nearley.Grammar.fromCompiled(grammar))
      parser.feed(input.text)
      resultCount = parser.results.length
    }
    const result = { resultCount, raw: JSON.stringify(ast) }
    if (input.stringify) {
      result.string = stringifyAst(ast)
      result.mutated = JSON.stringify(ast)
    }
    return result
  } catch (error) {
    const message = error.message
    const snapshot = {
      name: error.name,
      kind: error.token ? 'syntax' : error.offset === undefined
        ? 'empty-results' : 'lexer',
      message,
      messageLength: message.length,
      messageSha256: createHash('sha256').update(message).digest('hex'),
    }
    if (error.offset !== undefined) snapshot.offset = error.offset
    if (error.token !== undefined)
      snapshot.token = JSON.parse(JSON.stringify(error.token))
    return { error: snapshot }
  }
}

async function oracle(inputs) {
  const results = []
  for (const input of inputs) results.push(await oracleInput(input))
  return results
}

test('query parser production oracle is pinned', async () => {
  assert.equal(process.versions.node, '22.23.2')
  const pins = [
    ['../../packages/query/src/parser/grammar.js',
      '56b85d49454322192a4f4490ee41dd1f9e43c3edc98e4df190e6c4e3ecf9f970'],
    ['../../packages/query/src/parser/index.js',
      '652513bbb40396c66a5a7378a5174c7c071d7db47b33420f642ec6aa2d42e75c'],
    ['../../packages/query/src/index.js',
      '552f4e5b0c9a7b89afe68688ec2f7c2680964c1abdba0b22e099bb77707f618f'],
  ]
  for (const [path, hash] of pins) {
    const source = await readFile(new URL(path, import.meta.url))
    assert.equal(createHash('sha256').update(source).digest('hex'), hash)
  }
})

test('query AST, precedence, normalization, and UTF-16 production differential', async () => {
  const inputs = [
    { text: 'foo', stringify: true },
    { text: 'foo or bar baz', stringify: true },
    { text: 'foo bar or baz', stringify: true },
    { text: 'a and b and c', stringify: true },
    { text: 'not(foo bar)', stringify: true },
    { text: '(foo or bar)', stringify: true },
    { text: 'key:value', stringify: true },
    { text: 'size>=10', stringify: true },
    { text: 'COUNT(face) != 2', stringify: true },
    { text: 'exists(tag)', stringify: true },
    { text: 'tag in (a, "b c")', stringify: true },
    { text: 'tag all in (a b)', stringify: true },
    { text: 'x in [a : z]', stringify: true },
    { text: 'foo order by COUNT(date) DESC', stringify: true },
    { text: 'order by date', stringify: true },
    { text: '🌌 foo', stringify: true },
    { text: '"🌌" foo', stringify: true },
    { text: '"a\nb" c', stringify: true },
    { text: 'e\u0301', stringify: true },
    { text: '×÷', stringify: true },
    { text: 'MiXeD', stringify: true },
    { text: '"foo', stringify: true },
    { text: '"foo bar', stringify: true },
  ]
  assertParity('query success corpus', runGo(inputs), await oracle(inputs))
})

test('query ambiguity and shared empty mutation production differential', async () => {
  const inputs = [
    { text: 'key:/foo://baz', stringify: true },
    { text: '', stringify: false },
    { text: ' \t\n\ufeff', stringify: true },
    { text: '', stringify: false },
  ]
  const expected = await oracle(inputs)
  assert.equal(expected[0].resultCount, 3)
  assert.notEqual(expected[1].raw, expected[3].raw)
  assertParity('query ambiguity and empty singleton', runGo(inputs), expected)
})

test('query plugin AST coercion and mixed traversal production differential', () => {
  const values = [null, undefined, 0, -0, Number.NaN, true]
    .map(value => stringifyAst(valueAst(value)))
  const directions = [0, -0, Number.NaN, '', false, null, undefined]
    .map(direction => stringifyAst({
      type: 'orderBy',
      value: { type: 'orderKey', value: 'date', col: 0 },
      direction,
      col: 0,
    }))
  const child = valueAst('x')
  const mixed = orAst([child, 'literal', 0])
  const mixedTrace = []
  traverseAst(mixed, { before: ast => {
    mixedTrace.push(ast.type)
  } })
  const expected = {
    values,
    directions,
    mixedTrace,
    mixedString: stringifyAst(mixed),
    missingIsUndefined: stringifyAst({ col: 3 }) === undefined,
  }
  assertParity('query plugin AST', runGoPluginAST(), expected)
})

test('query structured failures and exact messages production differential', async () => {
  const inputs = [
    'foo:', 'foo and', 'order by', 'count(foo)', 'foo )', 'foo: bar',
    'foo all IN (bar)', 'foo in ()', 'foo in (bar,)', 'or ', 'foo\nbar',
  ].map(text => ({ text, stringify: false }))
  const expected = await oracle(inputs)
  assert.equal(expected[4].error.messageSha256,
    '426a580cb4cec847b7d0f1a9a32508c4abb81e8694e3858cc966b6adf9fb0ce9')
  assert.equal(expected[10].error.messageSha256,
    '8446263c67c50c30624fa1bc8f940e36dae65821353ece1730e9d3653bdd922e')
  assertParity('query failure corpus', runGo(inputs), expected)
})

test('query differential comparator has teeth', async () => {
  const inputs = [{ text: 'foo or bar baz', stringify: true }]
  const expected = await oracle(inputs)
  const perturbed = structuredClone(expected)
  perturbed[0].resultCount++
  assert.throws(
    () => assertParity('perturbed query result order', runGo(inputs), perturbed),
    /perturbed query result order parity mismatch/,
  )
})
