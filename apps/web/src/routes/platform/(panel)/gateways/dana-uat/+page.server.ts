import { fail } from '@sveltejs/kit';
import { guardPlatform, platformApi } from '../../../../../lib/server/platform';
import type { Actions, PageServerLoad } from './$types';

export type UATStep = {
	no: string;
	name: string;
	optional: boolean;
	expected: string;
	got: string;
	ok: boolean;
	url: string;
	request: string;
	response: string;
	qr?: string;
	ref?: string;
};

const ACTIONS = new Set(['auto', 'qr', 'pending', 'paid', 'refund']);

export const load: PageServerLoad = async ({ locals, cookies }) => {
	guardPlatform(locals, cookies);
	return {};
};

export const actions: Actions = {
	// Satu langkah skenario UAT QRIS MPM ke sandbox DANA (kredensial sandbox tersimpan, jalur core).
	run: async ({ request, cookies, locals, fetch }) => {
		const token = guardPlatform(locals, cookies);
		const f = await request.formData();
		const action = String(f.get('action') ?? '');
		const ref = String(f.get('ref') ?? '').trim();
		if (!ACTIONS.has(action)) return fail(400, { error: 'Langkah tidak dikenal.' });
		if (action !== 'auto' && action !== 'qr' && !/^[0-9a-z]{25}$/.test(ref)) return fail(400, { error: 'Buat QR dulu.' });
		const r = await platformApi<{ steps: UATStep[] }>(fetch, token, 'POST', '/gateway-credentials/dana/sandbox/uat', { action, ref });
		if (!r.ok) return fail(r.status === 0 ? 503 : r.status, { error: r.message });
		return { steps: r.value.steps };
	}
};
