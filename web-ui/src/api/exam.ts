import { http } from './http'
import type {
  ExamCultureTopic,
  ExamLanguageTopic,
  ExamMockQuestion,
  ExamOverview,
  ExamProgress,
  ExamProgressPatch,
  ExamTrack,
} from '@/types'

/** «Подготовка к экзамену» (ADR-096). Content is read-only; the only write is the learner's own mark on a ticket. */
export const examApi = {
  overview: () => http.get<ExamOverview>('/api/exam'),
  language: (code: string) =>
    http.get<{ topic: ExamLanguageTopic; progress: ExamProgress }>(`/api/exam/language/${encodeURIComponent(code)}`),
  culture: (code: string) =>
    http.get<{ topic: ExamCultureTopic; progress: ExamProgress }>(`/api/exam/culture/${encodeURIComponent(code)}`),
  cultureMock: () =>
    http.get<{ questions: ExamMockQuestion[] }>('/api/exam/culture/mock').then((r) => r.questions),
  mark: (track: ExamTrack, code: string, patch: ExamProgressPatch) =>
    http.put<ExamProgress>(`/api/exam/${track}/${encodeURIComponent(code)}/progress`, patch),
}
