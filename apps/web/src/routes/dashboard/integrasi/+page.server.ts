import { fail, redirect } from '@sveltejs/kit';
import { SESSION_COOKIE } from '../../../lib/server/auth';
import { SCOPES, createKey, deleteKey, listKeys, revokeKey, rotateKey } from '../../../lib/server/apikeys';
import { API_HOST } from '../../../lib/utils/apiHost';
import { call, done, int, newIdemKey, read, str } from '../../../lib/server/gw';
import { qrSvg } from '../../../lib/server/payments';
import type { Actions, PageServerLoad } from './$types';

export type QGAccount = {
	has_qris: boolean;
	qris_name?: string;
	qris_payload?: string;
	has_secret: boolean;
	secret_hint?: string;
	packages: string[];
	exact_amount: boolean;
	ready: boolean;
	activation_status?: string;
	webhook_path: string;
};
export type Topup = {
	id: string;
	amount: number;
	status: 'requested' | 'confirmed' | 'rejected' | 'cancelled';
	method: 'manual' | 'qris';
	qr_payload?: string;
	expires_at?: string;
	created_at: string;
};
export type Movement = { at: string; kind: string; source_id: string; direction: 'debit' | 'credit'; amount: number };
export type ListenerInfo = { available: boolean; release?: { version_name: string; size_bytes: number; sha256: string; note?: string; created_at: string } };
export type QGEvent = { id: string; received_at: string; package: string; title: string; text: string; amount?: number; status: 'matched' | 'unmatched' | 'ignored'; reason?: string; payment_id?: string };
export type Endpoint = { id: string; url: string; status: string; secret_hint: string; created_at: string; secret?: string };
export type Delivery = {
	id: string;
	endpoint_id: string;
	event_type: string;
	status: string;
	attempts: number;
	next_attempt_at: string | null;
	last_http_status: number | null;
	last_error: string | null;
	redelivery_of: string | null;
	created_at: string;
};

const STATUSES = ['pending', 'succeeded', 'dead', 'cancelled'];
const KEY = 'api_key:manage';
const HOOK = 'webhook:manage';
const QG = 'merchant:read';

// Satu halaman beberapa kemampuan: tiap bagian tetap dijaga izinnya sendiri (Go memeriksa ulang setiap panggilan).
function session(locals: App.Locals, cookies: import('@sveltejs/kit').Cookies, perm?: string) {
	const u = locals.user;
	const token = cookies.get(SESSION_COOKIE);
	if (!u || !token) redirect(303, '/login');
	if (!u.merchantId || !(perm ? u.permissions.includes(perm) : [KEY, HOOK, QG].some((p) => u.permissions.includes(p)))) redirect(303, '/dashboard');
	return token;
}

export const load: PageServerLoad = async ({ locals, cookies, fetch, url }) => {
	const token = session(locals, cookies);
	const perms = locals.user!.permissions;
	const canKeys = perms.includes(KEY);
	const canHooks = perms.includes(HOOK);
	const status = url.searchParams.get('status') ?? '';
	const q = STATUSES.includes(status) ? `&status=${status}` : '';
	const wanted = url.searchParams.get('tab');
	// Tab QRISGate: akun QRISGate tenant (kunci dan secret milik tenant); hanya ada bila API-nya mendukung dan izin merchant:read ada.
	const canQG = perms.includes(QG);
	const qg = canQG ? await read<{ fee: number; balance: number; account: QGAccount }>(fetch, token, '/v1/qrisgate') : null;
	const [qgEvents, topups, history, listener] = qg
		? await Promise.all([
				read<{ data: QGEvent[] }>(fetch, token, '/v1/qrisgate/events'),
				read<{ data: Topup[] }>(fetch, token, '/v1/qrisgate/topups'),
				read<{ data: Movement[] }>(fetch, token, '/v1/qrisgate/history'),
				read<ListenerInfo>(fetch, token, '/v1/qrisgate/listener')
			])
		: [null, null, null, null];
	const qgTopups = topups?.data ?? [];
	// Hanya top-up QRIS yang masih bisa dibayar punya qr_payload; QR digambar di server.
	const qgQr: Record<string, string> = {};
	for (const tp of qgTopups) if (tp.qr_payload) qgQr[tp.id] = await qrSvg(tp.qr_payload);
	const fallback = canKeys ? 'keys' : canHooks ? 'webhooks' : 'qrisgate';
	const tab = wanted === 'qrisgate' && canQG ? 'qrisgate' : wanted === 'webhooks' && canHooks ? 'webhooks' : wanted === 'keys' && canKeys ? 'keys' : fallback;
	const [keys, endpoints, deliveries] = await Promise.all([
		canKeys ? listKeys(fetch, token) : Promise.resolve(null),
		canHooks ? read<{ data: Endpoint[] }>(fetch, token, '/v1/webhook-endpoints') : Promise.resolve(null),
		canHooks ? read<{ data: Delivery[] }>(fetch, token, `/v1/webhook-deliveries?limit=50${q}`) : Promise.resolve(null)
	]);
	return {
		tab,
		canQG,
		qgAccount: qg?.account ?? null,
		qgEvents: qgEvents?.data ?? [],
		qgFee: qg?.fee ?? 0,
		qgBalance: qg?.balance ?? 0,
		qgTopups,
		qgQr,
		qgHistory: history?.data ?? [],
		qgListener: listener,
		qgIdem: newIdemKey('qgtopup'),
		canEditQG: perms.includes('merchant:write'),
		// URL publik API untuk disalin ke dashboard QRISGate; kosong = halaman menampilkan placeholder.
		apiBase: (process.env.ERAPAY_PUBLIC_API_URL || API_HOST).replace(/\/$/, ''),
		canKeys,
		canHooks,
		keys,
		endpoints: endpoints?.data ?? null,
		deliveries: deliveries?.data ?? null,
		status
	};
};

export const actions: Actions = {
	// Tester QRISGate: checklist yang sama dengan tester platform + status Listener; tidak ada data yang berubah.
	qgTest: async ({ cookies, fetch, locals }) => {
		const token = session(locals, cookies, 'merchant:write');
		const r = await call<{ ok: boolean; steps: { name: string; ok: boolean; code?: string; message?: string }[] }>(fetch, token, 'POST', '/v1/qrisgate/account/test', {});
		return r.ok ? { qgTest: r.value } : fail(400, { qgTestError: true });
	},
	// Tiga langkah penyiapan QRISGate, masing-masing berdiri sendiri. Aturan (validasi QRIS, CRC, paket, rahasia) ada di Go.
	qgQris: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, 'merchant:write');
		const f = await request.formData();
		const r = await call<{ qris_name: string }>(fetch, token, 'PUT', '/v1/qrisgate/qris', { payload: str(f, 'payload') });
		return r.ok ? { savedQris: r.value.qris_name } : fail(r.status === 422 ? 422 : 400, { accountError: 'qris', unavailable: r.status === 422 });
	},
	qgPackages: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, 'merchant:write');
		const f = await request.formData();
		const packages = str(f, 'packages').split(/[\s,]+/).filter(Boolean);
		const r = await call(fetch, token, 'PUT', '/v1/qrisgate/packages', { packages });
		return r.ok ? { savedPackages: true } : fail(r.status === 422 ? 422 : 400, { accountError: 'packages', unavailable: r.status === 422 });
	},
	// Rahasia listener: hanya ada di respons ini; tidak disimpan di server web.
	qgSecret: async ({ cookies, fetch, locals }) => {
		const token = session(locals, cookies, 'merchant:write');
		const r = await call<{ secret: string }>(fetch, token, 'POST', '/v1/qrisgate/listener-secret', {});
		return r.ok ? { newSecret: r.value.secret } : fail(r.status === 422 ? 422 : 400, { accountError: 'secret', unavailable: r.status === 422 });
	},
	// Top-up saldo QRISGate: aturan (nominal, izin, idempotency, saldo) ada di Go; di sini hanya meneruskan.
	qgTopup: async ({ request, locals, cookies, fetch }) => {
		const token = session(locals, cookies, 'merchant:write');
		const f = await request.formData();
		const amount = int(f, 'amount');
		if (!Number.isFinite(amount) || amount <= 0) return fail(400, { topupError: true });
		const r = await call(fetch, token, 'POST', '/v1/qrisgate/topups', { amount }, str(f, 'idem'));
		return r.ok ? { sent: true } : fail(r.status === 409 ? 409 : 400, { topupError: true });
	},
	qgTopupQris: async ({ request, locals, cookies, fetch }) => {
		const token = session(locals, cookies, 'merchant:write');
		const f = await request.formData();
		const amount = int(f, 'amount');
		if (!Number.isFinite(amount) || amount <= 0) return fail(400, { topupError: true });
		const r = await call(fetch, token, 'POST', '/v1/qrisgate/topups/qris', { amount }, str(f, 'idem') + '-q');
		return r.ok ? { sentQris: true } : fail(r.status === 409 || r.status === 422 ? r.status : 400, { topupError: true, unavailable: r.status === 422 });
	},
	qgCancel: async ({ request, locals, cookies, fetch }) => {
		const token = session(locals, cookies, 'merchant:write');
		const id = str(await request.formData(), 'id');
		const r = await call(fetch, token, 'POST', `/v1/qrisgate/topups/${encodeURIComponent(id)}/cancel`, {});
		return r.ok ? { cancelled: true } : fail(400, { topupError: true });
	},
	keyCreate: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, KEY);
		const form = await request.formData();
		const name = String(form.get('name') ?? '').trim();
		// Satu key = semua akses pembayaran: semua scope yang dipegang pembuat (Go tetap memvalidasi).
		const scopes = SCOPES.map((s) => s.id).filter((s) => locals.user!.permissions.includes(s));
		if (!name || name.length > 80) return fail(400, { message: 'Nama wajib diisi (maks. 80 karakter).', name });
		if (scopes.length === 0) return fail(400, { message: 'Akun Anda tidak punya izin pembayaran.', name });
		const res = await createKey(fetch, token, name, scopes);
		if (!res.ok) return fail(400, { message: res.message, name });
		// Secret hanya ada di respons ini; tidak disimpan di server web.
		return { createdKey: res.value };
	},
	keyDelete: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, KEY);
		const id = String((await request.formData()).get('id') ?? '');
		// Go hanya menghapus key yang sudah dicabut: bila masih aktif, cabut dulu lalu hapus.
		let res = await deleteKey(fetch, token, id);
		if (!res.ok && (await revokeKey(fetch, token, id)).ok) res = await deleteKey(fetch, token, id);
		return res.ok ? { deleted: id } : fail(400, { message: res.message });
	},
	keyRotate: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, KEY);
		const f = await request.formData();
		const id = String(f.get('id') ?? '');
		const grace = Math.min(86400, Math.max(0, Number(f.get('grace') ?? 0) || 0));
		const res = await rotateKey(fetch, token, id, grace);
		return res.ok ? { createdKey: res.value } : fail(400, { message: res.message });
	},
	// Pengamanan key: aturan (validasi CIDR, mode butuh secret, audit) ada di Go; di sini hanya meneruskan.
	keyAllowlist: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, KEY);
		const f = await request.formData();
		const cidrs = str(f, 'cidrs').split(/[\s,]+/).filter(Boolean);
		const r = await call(fetch, token, 'PUT', `/v1/api-keys/${encodeURIComponent(str(f, 'id'))}/ip-allowlist`, { cidrs });
		return r.ok ? { done: true } : fail(400, { message: r.status === 400 ? 'Daftar IP tidak valid (maks. 20 IP/CIDR, 0.0.0.0/0 tidak boleh).' : r.message });
	},
	keyHmacMode: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, KEY);
		const f = await request.formData();
		const r = await call(fetch, token, 'PUT', `/v1/api-keys/${encodeURIComponent(str(f, 'id'))}/hmac-mode`, { mode: str(f, 'mode') });
		return r.ok ? { done: true } : fail(r.status === 409 ? 409 : 400, { message: r.status === 409 ? 'Buat secret HMAC dulu sebelum mengaktifkan tanda tangan.' : r.message });
	},
	// Secret HMAC hanya ada di respons ini; tidak disimpan di server web.
	keyHmacSecret: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, KEY);
		const id = str(await request.formData(), 'id');
		const r = await call<{ hmac_secret: string; key_ref: string }>(fetch, token, 'POST', `/v1/api-keys/${encodeURIComponent(id)}/hmac-secret`, {});
		return r.ok ? { hmacSecret: r.value } : fail(r.status === 503 ? 503 : 400, { message: r.status === 503 ? 'Server belum dikonfigurasi untuk secret HMAC.' : r.message });
	},
	hookCreate: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, HOOK);
		const url = str(await request.formData(), 'url');
		if (!url.startsWith('https://')) return fail(400, { message: 'URL harus diawali https://' });
		const r = await call<Endpoint>(fetch, token, 'POST', '/v1/webhook-endpoints', { url });
		return r.ok ? { createdHook: r.value } : fail(400, { message: r.message });
	},
	hookRotate: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, HOOK);
		const id = str(await request.formData(), 'id');
		const r = await call<Endpoint>(fetch, token, 'POST', `/v1/webhook-endpoints/${encodeURIComponent(id)}/rotate-secret`);
		return r.ok ? { createdHook: r.value } : fail(400, { message: r.message });
	},
	// Tes webhook: kirim satu event uji bertanda tangan ke endpoint ini dan tampilkan jawaban penerima (tidak ada data yang berubah).
	hookTest: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, HOOK);
		const id = str(await request.formData(), 'id');
		const r = await call<{ ok: boolean; http_status: number; latency_ms: number; error?: string; content_type?: string; body?: string }>(fetch, token, 'POST', `/v1/webhook-endpoints/${encodeURIComponent(id)}/test`, {});
		return r.ok ? { hookTest: { id, ...r.value } } : fail(400, { message: r.message });
	},
	hookDisable: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, HOOK);
		const id = str(await request.formData(), 'id');
		return done(await call(fetch, token, 'POST', `/v1/webhook-endpoints/${encodeURIComponent(id)}/disable`));
	},
	hookRedeliver: async ({ request, cookies, fetch, locals }) => {
		const token = session(locals, cookies, HOOK);
		const id = str(await request.formData(), 'id');
		return done(await call(fetch, token, 'POST', `/v1/webhook-deliveries/${encodeURIComponent(id)}/redeliver`));
	}
};
