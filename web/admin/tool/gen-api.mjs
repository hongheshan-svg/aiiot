// Writes src/api/http/contract.ts from the API contract, so that the types of the
// HTTP client cannot drift from it. `--check` fails when the file is stale.
// It knows the parts of OpenAPI the contract uses and refuses the rest.
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { parse } from 'yaml'

const source = fileURLToPath(new URL('../../../api/openapi/admin-v1.yaml', import.meta.url))
const target = fileURLToPath(new URL('../src/api/http/contract.ts', import.meta.url))
const spec = parse(readFileSync(source, 'utf8'))

const known = new Set(['$ref', 'type', 'enum', 'anyOf', 'properties', 'required', 'additionalProperties', 'items',
  'description', 'format', 'pattern', 'minLength', 'maxLength', 'minimum', 'maximum', 'minItems', 'maxItems', 'minProperties', 'maxProperties', 'uniqueItems', 'writeOnly', 'default', 'example', 'contentEncoding'])

const quote = (text) => `'${text.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}'`
const key = (name) => (/^[A-Za-z_]\w*$/.test(name) ? name : quote(name))

function type(schema) {
  for (const word of Object.keys(schema)) if (!known.has(word)) throw new Error(`gen-api: unsupported keyword ${word}`)
  if (schema.$ref) return `Schemas['${schema.$ref.split('/').at(-1)}']`
  if (schema.anyOf) return schema.anyOf.map(type).join(' | ')
  if (schema.enum) return schema.enum.map((v) => (v === null ? 'null' : quote(v))).join(' | ')
  if (Array.isArray(schema.type)) return schema.type.map((t) => type({ ...schema, type: t })).join(' | ')
  switch (schema.type) {
    case undefined:
      return 'unknown'
    case 'string':
      return 'string'
    case 'integer':
    case 'number':
      return 'number'
    case 'boolean':
      return 'boolean'
    case 'null':
      return 'null'
    case 'array':
      return `Array<${type(schema.items)}>`
    case 'object': {
      if (schema.additionalProperties) return `Record<string, ${type(schema.additionalProperties)}>`
      if (!schema.properties) return 'Record<string, unknown>'
      const required = new Set(schema.required ?? [])
      const members = Object.entries(schema.properties).map(([name, s]) => `${key(name)}${required.has(name) ? '' : '?'}: ${type(s)}`)
      return `{ ${members.join('; ')} }`
    }
    default:
      throw new Error(`gen-api: unsupported type ${schema.type}`)
  }
}

const resolve = (node) => (node?.$ref ? node.$ref.slice(2).split('/').reduce((at, part) => at[part], spec) : node)
const content = (node) => Object.values(resolve(node)?.content ?? {})[0]?.schema

const operations = []
for (const [path, item] of Object.entries(spec.paths)) {
  for (const method of ['get', 'post', 'put', 'patch', 'delete']) {
    const op = item[method]
    if (!op) continue
    const parameters = [...(item.parameters ?? []), ...(op.parameters ?? [])].map(resolve)
    const query = parameters.filter((p) => p.in === 'query').map((p) => `${key(p.name)}${p.required ? '' : '?'}: ${type(p.schema)}`)
    const body = content(op.requestBody)
    const ok = Object.entries(op.responses).find(([status]) => status.startsWith('2'))
    const answer = ok && content(ok[1])
    operations.push(`  ${quote(`${method.toUpperCase()} ${path}`)}: {
    query: ${query.length ? `{ ${query.join('; ')} }` : 'never'}
    body: ${body ? type(body) : 'never'}
    response: ${answer ? type(answer) : 'void'}
  }`)
  }
}

const schemas = Object.entries(spec.components.schemas).map(([name, s]) => `  ${name}: ${type(s)}`)

const output = `// Generated from api/openapi/admin-v1.yaml by tool/gen-api.mjs. Do not edit;
// run \`pnpm gen:api\` after the contract changes.

export type Schemas = {
${schemas.join('\n')}
}

export type Operations = {
${operations.join('\n')}
}

export const errorCodes = [
${spec.components.schemas.ErrorCode.enum.map((c) => `  ${quote(c)},`).join('\n')}
] as const
`

if (process.argv.includes('--check')) {
  let current = ''
  try {
    current = readFileSync(target, 'utf8')
  } catch {
    // Missing is as stale as it gets.
  }
  if (current !== output) {
    console.error('src/api/http/contract.ts is stale: run `pnpm gen:api`.')
    process.exit(1)
  }
} else writeFileSync(target, output)
