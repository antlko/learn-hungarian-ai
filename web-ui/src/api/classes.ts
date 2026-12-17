import { http } from './http'
import type {
  ClassCreateRequest,
  ClassesResponse,
  ClassPatchRequest,
  ClassSession,
  ClassSuggestions,
} from '@/types'

/**
 * «Занятия» — live lessons with a teacher. Nothing here makes a card or touches
 * the streak; `suggest` only proposes grammar topics from the learner's notes.
 */
export const classesApi = {
  list: (from: string, to: string) =>
    http.get<ClassesResponse>(`/api/classes?from=${from}&to=${to}`),
  create: (body: ClassCreateRequest) => http.post<ClassSession>('/api/classes', body),
  get: (id: number) => http.get<ClassSession>(`/api/classes/${id}`),
  patch: (id: number, body: ClassPatchRequest) => http.patch<ClassSession>(`/api/classes/${id}`, body),
  remove: (id: number) => http.del<void>(`/api/classes/${id}`),
  suggest: (id: number, lang: string) =>
    http.post<ClassSuggestions>(`/api/classes/${id}/suggest`, { lang }),
}
