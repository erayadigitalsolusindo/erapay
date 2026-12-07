import { json, error } from '@sveltejs/kit';
import type { RequestHandler } from './$types';

const BASE = process.env.ERAPAY_API_URL ?? 'http://localhost:8080';

// Konsol "Coba langsung" di /developers. API tidak mengaktifkan CORS untuk browser, jadi panggilan lewat server web ini.
// Bukan proxy terbuka: hanya metode+path endpoint bertanda tangan Bearer yang didokumentasikan, ke host API tetap.
// Key dikirim per request dan tidak disimpan; tidak ada sesi/cookie yang ikut diteruskan.
const ID = '[A-Za-z0-9-]{1,64}';
const ALLOWED: [string, RegExp][] = [
	['POST', /^\/v1\/payments$/],
	['GET', new RegExp(`^/v1/payments(/${ID}(/timeline)?)?$`)],
	['POST', new RegExp(`^/v1/payments/${ID}/inquiry$`)],
	['GET', /^\/v1\/(reports\/summary|balance|settlement\/unsettled|api-keys\/self)$/],
	['POST', new RegExp(`^/v1/sandbox/payments/${ID}/simulate$`)]
];
const KEEP = ['content-type', 'retry-after', 'location', 'x-request-id'];

export const POST: RequestHandler = async ({ request }) => {
	let b: { method?: string; path?: string; query?: string; key?: string; idempotency?: string; body?: string };
	try {
		b = await request.json();
	} catch {
		error(400, 'invalid JSON');
	}
	const method = String(b.method ?? '');
	const path = String(b.path ?? '');
	const query = String(b.query ?? '');
	const key = String(b.key ?? '');
	if (!ALLOWED.some(([m, re]) => m === method && re.test(path))) error(400, 'endpoint not allowed');
	if (!/^epk_(sbx|live)_\S{8,200}$/.test(key)) error(400, 'API key must look like epk_sbx_… or epk_live_…');
	if (query && !/^[A-Za-z0-9_=&.:%+-]{1,300}$/.test(query)) error(400, 'invalid query');
	const headers: Record<string, string> = { Authorization: `Bearer ${key}` };
	const idem = String(b.idempotency ?? '');
	if (idem) {
		if (!/^[A-Za-z0-9._:-]{8,128}$/.test(idem)) error(400, 'invalid Idempotency-Key');
		headers['Idempotency-Key'] = idem;
	}
	let body: string | undefined;
	if (method === 'POST') {
		body = String(b.body ?? '{}');
		if (body.length > 16_384) error(400, 'body too large');
		headers['Content-Type'] = 'application/json';
	}

	const t0 = Date.now();
	try {
		const res = await fetch(BASE + path + (query ? `?${query}` : ''), { method, headers, body, signal: AbortSignal.timeout(45_000) });
		const text = (await res.text()).slice(0, 262_144);
		const out: Record<string, string> = {};
		res.headers.forEach((v, k) => KEEP.includes(k) && (out[k] = v));
		return json({ status: res.status, ms: Date.now() - t0, headers: out, body: text });
	} catch {
		return json({ status: 0, ms: Date.now() - t0, headers: {}, body: '' });
	}
};
