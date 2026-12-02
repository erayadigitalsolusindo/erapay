import { redirect } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';

// QRISGate sudah digabung ke Integrasi (tab QRISGate); tautan lama tetap jalan. Unduhan APK tetap di ./apk.
export const load: PageServerLoad = () => redirect(308, '/dashboard/integrasi?tab=qrisgate');
