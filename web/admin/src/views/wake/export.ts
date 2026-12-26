import type { WakeSample } from '@/api/wake'
import { toCsv } from '@/lib/csv'
import { zip, type ZipEntry } from '@/lib/zip'

/** Recordings in one archive, to bound what is held in memory. */
export const PART = 500

interface Sink {
  stopped(): boolean
  progress(done: number): void
  archive(parts: Uint8Array<ArrayBuffer>[], index: number, count: number): void
}

/**
 * Fetches each recording and hands out archives of WAV files with their
 * manifest. A recording deleted in between is left out. Returns how many went
 * out; when stopped, the archive being filled is dropped.
 */
export async function collect(samples: WakeSample[], fetch: (id: string) => Promise<WakeSample>, sink: Sink): Promise<number> {
  const count = Math.ceil(samples.length / PART)
  let done = 0
  for (let index = 0; index < count; index++) {
    const files: ZipEntry[] = []
    const rows: (string | number)[][] = [['file', 'language', 'model_version', 'sensitivity', 'duration_ms', 'created_at', 'expires_at']]
    for (const listed of samples.slice(index * PART, (index + 1) * PART)) {
      if (sink.stopped()) return done
      let sample: WakeSample
      try {
        sample = await fetch(listed.id)
      } catch (e) {
        // Consent ended or it expired since the list was read.
        if ((e as { status?: number }).status === 404) continue
        throw e
      }
      if (!sample.audio) continue
      const name = `${sample.id}.wav`
      files.push({ name, data: Uint8Array.from(atob(sample.audio), (c) => c.charCodeAt(0)) })
      rows.push([name, sample.language, sample.model_version, sample.sensitivity, sample.duration_ms, sample.created_at, sample.expires_at])
      sink.progress(done + files.length)
    }
    if (!files.length) continue
    files.push({ name: 'manifest.csv', data: new TextEncoder().encode(toCsv(rows)) })
    sink.archive(zip(files), index, count)
    done += files.length - 1
  }
  return done
}
