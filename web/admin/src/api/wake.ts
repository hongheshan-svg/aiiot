// Wake words: the words of a product and their models, what the product does
// about them, what became of wake-ups and the recordings collected with
// consent. The shapes are the API's own; both backends implement this.
import type { UploadControl } from './firmware'
import type { Schemas } from './http/contract'
import type { Page } from './types'

export type WakeWord = Schemas['WakeWord']
export type WakeModel = Schemas['WakeModel']
export type NewWakeWord = Schemas['NewWakeWord']
export type NewWakeModel = Schemas['NewWakeModel']
export type WakeSettings = Schemas['WakeSettings']
export type Sensitivity = WakeSettings['sensitivity']
export type WakeStatistics = Schemas['WakeStatistics']
export type WakeStatRow = Schemas['WakeStatRow']
export type WakeCounts = Schemas['WakeCounts']
export type RecordingCounts = Schemas['WakeRecordingCounts']
export type WakeSample = Schemas['WakeSample']

export interface WakeService {
  /** Oldest first, each with its model versions, newest first. */
  words(productId: string): Promise<WakeWord[]>
  addWord(productId: string, input: NewWakeWord): Promise<WakeWord>
  setWordStatus(id: string, status: WakeWord['status']): Promise<WakeWord>
  addModel(wordId: string, input: NewWakeModel): Promise<WakeModel>
  uploadModel(modelId: string, file: File, control?: UploadControl): Promise<WakeModel>
  updateModel(modelId: string, patch: Schemas['WakeModelUpdate']): Promise<WakeModel>

  settings(productId: string): Promise<WakeSettings>
  setSettings(productId: string, settings: WakeSettings): Promise<WakeSettings>

  statistics(productId: string, range: { from?: string; to?: string }): Promise<WakeStatistics>

  recordingCounts(productId: string): Promise<RecordingCounts>
  /** Those that may be taken out, without audio. */
  samples(productId: string, cursor?: string): Promise<Page<WakeSample>>
  /** One recording with its audio; every call is recorded in the audit log. */
  sample(id: string): Promise<WakeSample>
}
