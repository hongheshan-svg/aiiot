// What a reviewer can switch on to see the states that need a misbehaving server.

export interface Scenario {
  /** Every request takes a few seconds, so loading states are visible. */
  slow: boolean
  /** `once`: each kind of read fails the first time, so retry works. */
  fail: 'off' | 'once' | 'always'
  /** Lists come back empty. */
  empty: boolean
}

const STORAGE_KEY = 'aiiot.admin.scenario'
const storage = typeof window === 'undefined' ? undefined : window.sessionStorage

function load(): Scenario {
  const off: Scenario = { slow: false, fail: 'off', empty: false }
  try {
    return { ...off, ...JSON.parse(storage?.getItem(STORAGE_KEY) ?? '{}') }
  } catch {
    return off
  }
}

export const scenario: Scenario = load()

export function setScenario(next: Partial<Scenario>): void {
  Object.assign(scenario, next)
  storage?.setItem(STORAGE_KEY, JSON.stringify(scenario))
}
