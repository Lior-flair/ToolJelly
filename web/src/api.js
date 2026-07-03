import axios from 'axios';
export const api = axios.create({ baseURL: '/api', timeout: 120_000 });
api.interceptors.request.use((config) => {
    const token = sessionStorage.getItem('adminToken');
    if (token)
        config.headers['X-Admin-Token'] = token;
    return config;
});
export function messageOf(error) {
    if (axios.isAxiosError(error))
        return error.response?.data?.error || error.message;
    return error instanceof Error ? error.message : 'Something went wrong';
}
