import { redirect } from '@sveltejs/kit';

// Salah ketik umum: /developer → /developers.
export const load = () => redirect(308, '/developers');
