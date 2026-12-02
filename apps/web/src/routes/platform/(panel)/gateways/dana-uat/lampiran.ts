// Lampiran UAT untuk Tim IT DANA: 1 positif + 1 negatif per API QR MPM ASPI, dengan bukti request/respons dari hasil
// yang tersimpan di halaman. Dibuka di jendela baru lalu dicetak ("Simpan sebagai PDF"); tanpa library PDF.
import type { UATStep } from './+page.server';

export type ApiCase = { sc: string; name: string; pos: string; neg: string; sheet: string; note?: string; na?: boolean };

// Isi sama dengan docs/integrations/dana-uat-qris-mpm-testcases.md.
export const API: ApiCase[] = [
	{ sc: '47', name: 'Generate QR MPM', pos: '18.6', neg: '18.7', sheet: '18.6, 18.7' },
	{ sc: '48', name: 'Decode QR MPM', pos: 'TC-48-P', neg: 'TC-48-N', sheet: '18.8, 18.9', note: 'Sisi issuer: dibuktikan DANA tidak melayaninya untuk merchant', na: true },
	{ sc: '49', name: 'Payment Redirect (Apply OTT)', pos: 'TC-49-P', neg: 'TC-49-N', sheet: '18.10, 18.11, 18.12', note: 'Sisi issuer: dibuktikan DANA tidak melayaninya untuk merchant', na: true },
	{ sc: '50', name: 'Payment Host to Host', pos: 'TC-50-P', neg: 'TC-50-N', sheet: '18.13, 18.14', note: 'Sisi issuer: dibuktikan DANA tidak melayaninya untuk merchant', na: true },
	{ sc: '51', name: 'Query Payment', pos: '18.15', neg: '18.16', sheet: '18.15, 18.16' },
	{ sc: '52', name: 'Payment Notification', pos: '18.17', neg: 'TC-56-N', sheet: '18.17, 18.18', note: 'Negatif diuji di verifikator callback EraPay' },
	{ sc: '77', name: 'Cancel Payment', pos: '18.19', neg: 'TC-57-N', sheet: '18.19, 18.20' },
	{ sc: '78', name: 'Refund Payment', pos: '18.21', neg: 'TC-58-N', sheet: '18.21, 18.22' }
];

// Penjelasan per kasus untuk pembaca di luar EraPay.
const EXPLAIN: Record<string, string> = {
	'18.6': 'Generate QR dengan merchantId dan storeId terdaftar, nominal Rp1.000.',
	'18.7': 'Generate QR dengan storeId yang tidak terdaftar.',
	'TC-48-P': 'Decode qrContent valid hasil Generate, dengan kredensial merchant.',
	'TC-48-N': 'Decode qrContent dengan CRC (tag 63) diubah.',
	'TC-49-P': 'Apply OTT dengan userResources ["OTT"], dengan kredensial merchant.',
	'TC-49-N': 'Apply OTT dengan userResources kosong.',
	'TC-50-P': 'Payment Host to Host Rp1.000, dengan kredensial merchant.',
	'TC-50-N': 'Payment Host to Host dengan nominal melebihi limit.',
	'18.15': 'Query setelah QR dipindai di aplikasi DANA sandbox tetapi belum dibayar.',
	'18.16': 'Query partnerReferenceNo berformat valid yang tidak pernah dibuat.',
	'18.17': 'Query setelah QR dibayar dari saldo DANA sandbox (status lunas yang dikirim lewat notifikasi).',
	'TC-56-N':
		'Notifikasi dengan X-SIGNATURE diubah, diverifikasi oleh kode verifikasi callback EraPay. Private key DANA tidak ada pada kami, jadi uji memakai pasangan kunci EraPay sendiri: kontrol bertanda tangan benar diterima, salinan yang diubah ditolak dan endpoint menjawab HTTP 400.',
	'18.19': 'Cancel QR yang belum dibayar.',
	'TC-57-N': 'Cancel partnerReferenceNo yang tidak pernah dibuat.',
	'18.21': 'Refund penuh Rp1.000 atas transaksi yang sudah dibayar.',
	'TC-58-N': 'Refund Rp2.000 atas transaksi Rp1.000 (melebihi nominal), sebelum refund penuh.'
};

// Self-contained: each names the sheet row and what it is, so the reader needs no other document.
// Sheet rows 18.1 to 18.5 ("Any Service"), run against Generate QR (47).
const GENERAL: { no: string; name: string; how: string }[] = [
	{ no: '18.1', name: 'Access Token Invalid', how: 'Tidak dapat dipicu: jalur QRIS core memakai signature RSA (asimetris) tanpa access token B2B. Diusulkan N/A.' },
	{ no: '18.2', name: 'Unauthorized Signature', how: 'Generate QR dengan X-SIGNATURE diganti nilai yang tidak valid.' },
	{ no: '18.3', name: 'Missing Mandatory Field', how: 'Generate QR dengan header X-TIMESTAMP kosong.' },
	{ no: '18.4', name: 'Invalid Field Format', how: 'Generate QR dengan amount.value "1000" (tanpa 2 desimal).' },
	{ no: '18.5', name: 'Conflict (X-EXTERNAL-ID sama)', how: 'Dua Generate QR di hari yang sama dengan X-EXTERNAL-ID yang sama; yang dinilai request kedua.' }
];

const QUESTIONS = [
	'Baris 18.5 (Conflict, X-EXTERNAL-ID yang sama dikirim dua kali di hari yang sama, harap 4094700): sandbox tetap menjawab 2004700 untuk request kedua. Bagaimana cara memicu 4094700 di sandbox QRIS core?',
	'Baris 18.1 (Access Token Invalid, harap 4014701): jalur QRIS core memakai signature RSA tanpa access token B2B, jadi tidak bisa dipicu. Boleh diisi N/A?',
	'Baris 18.8, 18.9 (Decode QR), 18.10, 18.11 (Payment Redirect), 18.12 (Apply OTT), 18.13, 18.14 (Payment Host to Host): ini API sisi issuer. Sandbox meminta Authorization-Customer untuk Decode dan Apply OTT, dan tidak melayani Payment Host to Host (lihat TC-48, TC-49, TC-50). Boleh diisi N/A untuk merchant acquirer?',
	'Baris 18.7 (Invalid Merchant, harap 4044708): 4044708 muncul bila storeId tidak terdaftar, sedangkan merchantId salah dijawab 4004701 "Merchant Not Valid". Pemicu mana yang benar?',
	'Baris 18.17 dan 18.18 (Payment Notification): URL callback mana yang terdaftar untuk sandbox QRIS core, dan apakah callback merchant juga diuji dengan kasus negatif?',
	'Baris 18.22 (Refund In Progress): sheet menulis 2027800, sedangkan sandbox menjawab 2025800. Apakah kode yang benar 2025800?',
	'TC-57-N (cancel partnerReferenceNo yang tidak pernah dibuat): sandbox menjawab 2005700 Successful. Apakah ini perilaku sandbox saja, dan bagaimana di produksi?',
	'TC-58-N (refund melebihi nominal transaksi): sandbox menjawab 4035802 "Exceeds Transaction Amount Limit", bukan 4045813 Invalid Amount (tabel ASPI). Apakah 4035802 kode resmi DANA untuk kasus ini?'
];

const esc = (s: string) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!);

export function status(a: ApiCase, s: UATStep | undefined): string {
	if (!s) return 'Belum dijalankan';
	if (!s.ok) return 'Tidak sesuai';
	return a.na ? 'N/A terbukti' : 'Lulus';
}

function caseHTML(kind: string, a: ApiCase, no: string, s: UATStep | undefined): string {
	const st = status(a, s);
	const cls = !s ? 'none' : s.ok ? 'ok' : 'bad';
	const head = `<h3>${kind} · <span class="mono">${esc(no)}</span> <span class="badge ${cls}">${st}</span></h3><p>${esc(EXPLAIN[no] ?? s?.name ?? '')}</p>`;
	if (!s) return `<div class="case">${head}</div>`;
	return `<div class="case">${head}
<table class="kv"><tr><th>Diharapkan</th><td class="mono">${esc(s.expected)}</td></tr><tr><th>Didapat</th><td class="mono">${esc(s.got || '—')}</td></tr><tr><th>URL</th><td class="mono">${esc(s.url)}</td></tr></table>
<p class="lbl">Request</p><pre>${esc(s.request)}</pre><p class="lbl">Response</p><pre>${esc(s.response)}</pre></div>`;
}

export function lampiranHTML(results: Record<string, UATStep>, printedAt: Date): string {
	const when = printedAt.toLocaleString('id-ID', { dateStyle: 'long', timeStyle: 'short' });
	const rows = API.map((a) => {
		const cell = (no: string) => `<td>${status(a, results[no])}<br><span class="mono muted">${esc(no)}${results[no]?.got ? ' · ' + esc(results[no].got) : ''}</span></td>`;
		return `<tr><td><b class="mono">${a.sc}</b> ${esc(a.name)}</td><td class="mono">${a.sheet}</td>${cell(a.pos)}${cell(a.neg)}</tr>`;
	}).join('');
	const sections = API.map(
		(a) => `<section><h2><span class="mono">${a.sc}</span> ${esc(a.name)}</h2>${a.note ? `<p class="muted">${esc(a.note)}</p>` : ''}${caseHTML('Positif', a, a.pos, results[a.pos])}${caseHTML('Negatif', a, a.neg, results[a.neg])}</section>`
	).join('');
	const general = GENERAL.map((g) => {
		const s = results[g.no];
		const st = !s ? (g.no === '18.1' ? 'N/A' : 'Belum dijalankan') : s.ok ? 'Lulus' : 'Tidak sesuai';
		const cls = !s ? 'none' : s.ok ? 'ok' : 'bad';
		const ev = s
			? `<table class="kv"><tr><th>Diharapkan</th><td class="mono">${esc(s.expected)}</td></tr><tr><th>Didapat</th><td class="mono">${esc(s.got || '—')}</td></tr><tr><th>URL</th><td class="mono">${esc(s.url)}</td></tr></table><p class="lbl">Request</p><pre>${esc(s.request)}</pre><p class="lbl">Response</p><pre>${esc(s.response)}</pre>`
			: '';
		return `<div class="case"><h3>Baris ${g.no} · ${esc(g.name)} <span class="badge ${cls}">${st}</span></h3><p>${esc(g.how)}</p>${ev}</div>`;
	}).join('');
	return `<!doctype html><html lang="id"><head><meta charset="utf-8"><title>Lampiran UAT QRIS MPM EraPay x DANA</title><style>
@page{size:A4;margin:14mm}
body{font:10.5pt/1.45 system-ui,-apple-system,"Segoe UI",sans-serif;color:#2a0a10;margin:0}
h1{font-size:17pt;margin:0 0 4px;color:#8a0a1f}h2{font-size:13pt;margin:22px 0 4px;color:#8a0a1f;border-bottom:2px solid #c8102e;padding-bottom:3px;break-after:avoid}
h3{font-size:11pt;margin:12px 0 2px}p{margin:3px 0}.muted{color:#6b5a5d}.mono{font-family:Consolas,ui-monospace,monospace}
table{border-collapse:collapse;width:100%}th,td{border:1px solid #e5d9d0;padding:4px 6px;text-align:left;vertical-align:top}thead th{background:#fff8f0}
.kv th{width:22%;background:#fff8f0;font-weight:600}.lbl{font-weight:700;margin-top:6px}
pre{white-space:pre-wrap;word-break:break-all;font:8pt/1.35 Consolas,ui-monospace,monospace;background:#faf6f2;border:1px solid #eee3da;padding:6px;margin:2px 0}
.case{break-inside:avoid-page}.badge{font-size:8.5pt;padding:1px 7px;border-radius:9px;font-weight:700}.ok{background:#d1fae5;color:#065f46}.bad{background:#fee2e2;color:#991b1b}.none{background:#eee;color:#555}
ol{padding-left:18px}li{margin:3px 0}
</style></head><body>
<h1>Lampiran Test Case UAT QRIS MPM: EraPay × DANA</h1>
<p class="muted">Untuk Tim IT DANA. Acuan: SNAP QR MPM, SNAP Developer Site ASPI (Transfer Kredit → MPM → Aplikasi Pengujian) dan sheet "Skenario Functional Test - QRIS MPM" (18.x). Lingkungan: sandbox DANA (api.sandbox.dana.id), jalur QRIS core, nominal Rp1.000, tanpa uang nyata. Dicetak ${esc(when)}.</p>
<p class="muted">EraPay berperan sebagai acquirer-side aggregator: memanggil Generate, Query, Cancel, Refund dan menerima Payment Notification. Decode, Apply OTT, dan Payment Host to Host adalah API sisi issuer. Kode respons memakai kode service DANA (Query 55, Notify 56, Cancel 57, Refund 58).</p>
<p class="muted"><b>Penomoran.</b> Nomor 18.1 sampai 18.22 adalah nomor baris di sheet "Skenario Functional Test - QRIS MPM (New)" dari DANA. Nomor TC-xx-P (positif) dan TC-xx-N (negatif) adalah kasus tambahan EraPay supaya setiap API ASPI punya 1 positif dan 1 negatif; xx = kode service (ASPI untuk 48–50, DANA untuk 56–58).</p>
<h2>Ringkasan</h2><table><thead><tr><th>API (kode ASPI)</th><th>Baris sheet</th><th>Positif</th><th>Negatif</th></tr></thead><tbody>${rows}</tbody></table>
${sections}
<section><h2>Skenario umum (baris 18.1, 18.2, 18.3, 18.4, 18.5)</h2><p class="muted">Baris "Any Service" di sheet, dijalankan terhadap Generate QR (47).</p>${general}</section>
<h2>Pertanyaan untuk Tim IT DANA</h2><ol>${QUESTIONS.map((q) => `<li>${esc(q)}</li>`).join('')}</ol>
<script>addEventListener('load',()=>setTimeout(()=>print(),300))</script>
</body></html>`;
}
