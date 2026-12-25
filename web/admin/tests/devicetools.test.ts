import { describe, expect, test, vi } from 'vitest'
import type { Schemas } from '../src/api/http/contract'
import { thingModelFrom, thingModelTo } from '../src/api/http/map'
import { startRefreshing } from '../src/lib/refresh'
import { editedProperty, type PropertyDraft } from '../src/lib/thingModel'
import { argumentFields, buildArguments } from '../src/lib/toolArguments'

const draft = (patch: Partial<PropertyDraft>): PropertyDraft => ({
  id: 'volume', name: 'Volume', type: 'int', access: 'rw', unit: '%', min: '0', max: '100', options: '',
  readService: 'self.get_device_status', readPath: '/audio_speaker/volume', writeService: 'self.audio_speaker.set_volume', writeArgument: 'volume', ...patch,
})

describe('a thing model saved from the console', () => {
  // Members that no version of this console knows, at every level.
  const stored = {
    added_later: { a: 1 },
    properties: [
      {
        id: 'volume', type: 'int', access: 'rw', min: 0, max: 100, step: 5, unit: '%', vendor_note: 'keep',
        read: { service: 'self.get_device_status', path: '/audio_speaker/volume', scale: 2 },
        write: { service: 'self.audio_speaker.set_volume', argument: 'volume', delay: 1 },
      },
    ],
    events: [{ id: 'fall', level: 'warning' }],
    services: [{ id: 'self.reboot', source: 'mcp', hidden: true, user_only: true, timeout: 9 }],
  } as unknown as Schemas['ThingModel']

  test('keeps what the editor does not know through load, edit and save', () => {
    const model = thingModelFrom(stored)
    const edited = { ...model, properties: [editedProperty(model.properties[0], draft({ name: 'Loudness', max: '80' }))] }
    const sent = thingModelTo(edited) as unknown as Record<'added_later' | 'properties' | 'events' | 'services', Record<string, unknown>[]>
    expect(sent.added_later).toEqual({ a: 1 })
    expect(sent.properties[0]).toMatchObject({
      name: 'Loudness', max: 80, step: 5, vendor_note: 'keep',
      read: { scale: 2, path: '/audio_speaker/volume' },
      write: { delay: 1, argument: 'volume' },
    })
    expect(sent.events[0]).toMatchObject({ level: 'warning' })
    expect(sent.services[0]).toMatchObject({ source: 'mcp', hidden: true, user_only: true, timeout: 9 })
  })

  test('drops what the operator took away', () => {
    const model = thingModelFrom(stored)
    const property = editedProperty(model.properties[0], draft({ access: 'r', unit: '', type: 'string', readPath: '' }))
    expect(property).not.toHaveProperty('write')
    expect(property).not.toHaveProperty('unit')
    expect(property).not.toHaveProperty('max')
    expect(property).not.toHaveProperty('step')
    expect(property.read).not.toHaveProperty('path')
  })
})

describe('arguments from a schema', () => {
  const fields = argumentFields({
    type: 'object',
    required: ['volume'],
    properties: { volume: { type: 'integer', minimum: 0, maximum: 100 }, flash: { type: 'boolean' }, theme: { enum: ['light', 'dark'] }, extra: { type: 'object' } },
  })!

  test('are typed, and empty ones are left out', () => {
    expect(fields.map((f) => f.kind)).toEqual(['integer', 'boolean', 'enum', 'json'])
    expect(buildArguments(fields, { volume: '40', flash: false, theme: '', extra: '{"a":1}' })).toEqual({ args: { volume: 40, flash: false, extra: { a: 1 } }, problems: {} })
  })

  test('are checked before anything is sent', () => {
    expect(buildArguments(fields, {}).problems).toEqual({ volume: { key: 'required' } })
    expect(buildArguments(fields, { volume: '1.5' }).problems.volume).toEqual({ key: 'badInteger' })
    expect(buildArguments(fields, { volume: '101', extra: '{' }).problems).toEqual({ volume: { key: 'aboveMax', n: 100 }, extra: { key: 'badJson' } })
  })

  test('tell no arguments from arguments the schema does not describe', () => {
    expect(argumentFields(undefined)).toEqual([])
    expect(argumentFields({ type: 'object', properties: {} })).toEqual([])
    expect(argumentFields({ type: 'object' })).toBeNull()
  })
})

describe('refreshing a page', () => {
  test('pauses while hidden, never overlaps and stops', async () => {
    vi.useFakeTimers()
    let listener = () => {}
    const page = { hidden: false, addEventListener: (_: string, l: () => void) => (listener = l), removeEventListener: () => {} }
    let release = () => {}
    const run = vi.fn(() => new Promise<void>((resolve) => (release = resolve)))
    const stop = startRefreshing(run, 1000, page)

    await vi.advanceTimersByTimeAsync(3000)
    expect(run).toHaveBeenCalledTimes(1)
    release()
    page.hidden = true
    await vi.advanceTimersByTimeAsync(3000)
    expect(run).toHaveBeenCalledTimes(1)
    page.hidden = false
    listener()
    expect(run).toHaveBeenCalledTimes(2)
    release()
    stop()
    await vi.advanceTimersByTimeAsync(3000)
    expect(run).toHaveBeenCalledTimes(2)
    vi.useRealTimers()
  })
})
