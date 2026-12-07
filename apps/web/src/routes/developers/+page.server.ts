import { isLang } from '../../lib/i18n/messages';
import type { PageServerLoad } from './$types';

// Bahasa dan tema dari cookie yang sama dengan dasbor (erapay_lang, erapay_theme), supaya SSR langsung sesuai pilihan.
// Tanpa pilihan, bawaannya gelap; "system" (dipilih di dasbor) diikuti OS di sisi klien.
export const load: PageServerLoad = ({ cookies }) => {
	const lang = cookies.get('erapay_lang');
	const theme = cookies.get('erapay_theme');
	return { lang: isLang(lang) ? lang : 'id', theme: (theme === 'light' ? 'light' : 'dark') as 'light' | 'dark', followOS: theme === 'system' };
};
