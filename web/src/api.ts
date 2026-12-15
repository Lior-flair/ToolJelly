import { serverText } from './serverText'
import { locale } from './i18n'
import axios from 'axios'

export const api = axios.create({ baseURL: '/api', timeout: 120_000 })

api.interceptors.request.use((config) => {
  config.headers['Accept-Language'] = locale.value
  const token = sessionStorage.getItem('adminToken')
  if (token) config.headers['X-Admin-Token'] = token
  return config
})

export function messageOf(error: unknown): string {
  if (axios.isAxiosError(error)) return serverText(error.response?.data?.error || error.message)
  return serverText(error instanceof Error ? error.message : 'Something went wrong')
}
