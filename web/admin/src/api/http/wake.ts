// Wake words on top of the admin API.
import type { WakeService } from '../wake'
import type { HttpClient } from './client'

export function createHttpWake(client: HttpClient): WakeService {
  const product = (id: string) => ({ path: { product_id: id } })
  return {
    words: async (id) => (await client.request('GET /products/{product_id}/wake-words', product(id))).items,
    addWord: (id, body) => client.request('POST /products/{product_id}/wake-words', { ...product(id), body }),
    setWordStatus: (id, status) => client.request('PATCH /wake-words/{wake_word_id}', { path: { wake_word_id: id }, body: { status } }),
    addModel: (id, body) => client.request('POST /wake-words/{wake_word_id}/models', { path: { wake_word_id: id }, body }),
    uploadModel(id, file, control) {
      const form = new FormData()
      form.append('file', file)
      return client.upload('PUT /wake-models/{model_id}/file', form, { ...control, path: { model_id: id } })
    },
    updateModel: (id, body) => client.request('PATCH /wake-models/{model_id}', { path: { model_id: id }, body }),

    settings: (id) => client.request('GET /products/{product_id}/wake-settings', product(id)),
    setSettings: (id, body) => client.request('PUT /products/{product_id}/wake-settings', { ...product(id), body }),

    statistics: (id, range) => client.request('GET /products/{product_id}/wake-statistics', { ...product(id), query: range }),

    recordingCounts: (id) => client.request('GET /products/{product_id}/wake-recordings', product(id)),
    samples: (id, cursor) => client.request('GET /products/{product_id}/wake-samples', { ...product(id), query: { cursor, limit: 100 } }),
    sample: (id) => client.request('GET /wake-samples/{sample_id}', { path: { sample_id: id } }),
  }
}
