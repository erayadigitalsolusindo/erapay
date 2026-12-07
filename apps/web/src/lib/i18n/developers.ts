// Teks halaman /developers. Terpisah dari messages.ts (seperti landing.ts). Kode contoh tidak diterjemahkan, tetap di komponen.
// Nilai string berisi HTML statis tepercaya (<code>, <strong>, <a>) dan dirender dengan {@html}; "{base}" diganti Base URL.
import type { Lang } from './messages';

type Pair = [string, string];
const P = (a: string[][]) => a as Pair[];

const id = {
	title: 'EraPay API · Dokumentasi Developer',
	doc: 'Dokumentasi Developer',
	login: 'Masuk',
	onPage: 'Di halaman ini',
	search: 'Cari di dokumentasi',
	searchPh: 'Cari… (tekan /)',
	none: 'Tidak ada hasil untuk “{q}”',
	copy: 'Salin',
	copied: 'Tersalin',
	verify: 'Verifikasi',
	toc: P([
		['overview', 'Ringkasan'],
		['auth', 'Autentikasi'],
		['signing', 'Tanda tangan HMAC'],
		['idem', 'Idempotency'],
		['create', 'Buat pembayaran'],
		['status', 'Status'],
		['check', 'Cek status manual'],
		['endpoints', 'Daftar endpoint'],
		['try', 'Coba langsung'],
		['webhook', 'Webhook'],
		['errors', 'Error'],
		['limits', 'Batas & keamanan'],
		['sandbox', 'Sandbox']
	]),
	ovLead: 'Satu API untuk membuat pembayaran QRIS dan menerima hasilnya lewat webhook. Kode Anda cukup memanggil <strong>EraPay</strong>; pemilihan dan pengelolaan gateway pembayaran diurus server.',
	features: P([
		['REST + JSON', 'Resource berbasis path, metode HTTP standar, body JSON, dan kode status HTTP yang tepat.'],
		['API key per lingkungan', 'Key sandbox (epk_sbx_…) dan produksi (epk_live_…) terpisah total; key satu lingkungan tidak berlaku di lingkungan lain.'],
		['Tanda tangan HMAC', 'Setiap request bisa ditandatangani (timestamp + nonce + signature) sehingga tahan manipulasi dan replay. Direkomendasikan untuk produksi.'],
		['Webhook bertanda tangan', 'Setiap event dikirim dengan HMAC-SHA256 dan batas waktu 5 menit, jadi mudah diverifikasi.'],
		['Idempotent', 'Aman di-retry: Idempotency-Key dan body yang sama selalu mengembalikan hasil pertama.'],
		['Cek status manual', 'Webhook belum datang? Tanyakan status terkini ke gateway kapan saja lewat satu endpoint.']
	]),
	ovNote: 'Base URL: <code>{base}</code> · JSON UTF-8 · uang selalu integer rupiah (tanpa desimal) · setiap respons memuat <code>X-Request-Id</code>; sertakan nilainya saat menghubungi support.',

	authH: 'Autentikasi',
	authP: 'Buat key di dashboard → <a href="/dashboard/integrasi?tab=keys">Integrasi → API Keys</a> dan beri nama. Satu key mencakup semua akses pembayaran (buat, baca, laporan, saldo); tidak ada pilihan scope. <strong>Secret hanya tampil sekali</strong>, jadi langsung simpan di secret manager atau environment variable server Anda.',
	authSelf: 'Untuk memastikan key yang Anda pakai, panggil <code>GET /v1/api-keys/self</code>; hasilnya <code>key_id</code>, <code>prefix</code>, <code>merchant_id</code>, <code>environment</code>, dan <code>scopes</code>.',
	authNote: '<strong>Kenapa payout dan refund tidak bisa lewat API key?</strong> API key adalah identitas <em>mesin</em> (server POS), sedangkan uang keluar butuh kontrol yang bertumpu pada identitas <em>manusia</em>: persetujuan dua pihak (pembuat ≠ penyetuju) dan MFA saat menyetujui payout, rekening tujuan yang sudah terverifikasi dengan masa tunggu setelah diganti, serta jejak audit. Karena itu payout, refund, pengelolaan rekening bank, dan webhook hanya bisa lewat sesi dashboard. Akibatnya, key yang bocor paling jauh dipakai untuk membuat atau membaca pembayaran — tidak pernah untuk memindahkan dana atau mengalihkan tujuan penarikan.',

	signH: 'Tanda tangan HMAC',
	signRec: '<strong>Rekomendasi keamanan:</strong> untuk key produksi, aktifkan mode <code>hmac_required</code> dan daftarkan <a href="/developers" data-go="limits">allowlist IP</a>. Key yang bocor lalu tidak berguna tanpa HMAC secret, dan request yang disadap tidak bisa diputar ulang. Bearer polos cukup untuk uji coba di sandbox.',
	signP1: 'Dengan Bearer saja, siapa pun yang memegang key bisa memakainya. Dengan HMAC, setiap request ditandatangani memakai <em>HMAC secret</em> yang tidak pernah dikirim lewat jaringan; server menghitung ulang tanda tangan dan menolak request bila body, path, atau waktunya berubah. Aktifkan dengan membuat HMAC secret pada key di <a href="/dashboard/integrasi?tab=keys">Integrasi → API Keys</a> (tampil sekali, bersama <code>key_ref</code>), lalu pilih mode:',
	signModes: [
		'<code>bearer</code> — hanya Bearer (default).',
		'<code>hmac_optional</code> — Bearer maupun HMAC diterima; cocok untuk masa transisi.',
		'<code>hmac_required</code> — hanya request bertanda tangan; Bearer polos ditolak dengan <code>HMAC_REQUIRED</code>. <strong>Direkomendasikan untuk produksi.</strong>'
	],
	signP2: 'Kirim empat header: <code>X-Api-Key</code> (isi dengan <code>key_ref</code>), <code>X-Api-Timestamp</code> (epoch detik UTC), <code>X-Api-Nonce</code> (8–64 karakter <code>A-Za-z0-9_-</code>, unik di tiap request), dan <code>X-Api-Signature</code> (hex). Signature = <code>HMAC_SHA256(secret, string_to_sign)</code>, dengan string_to_sign berupa tujuh baris dipisah newline:',
	signFmt: 'HMAC-SHA256\n<METHOD huruf besar>\n<path persis tanpa host, mis. /v1/payments>\n<query: kunci & nilai terurut, di-URL-encode, mis. from=2026-10-01&limit=20; kosong bila tidak ada>\n<timestamp>\n<nonce>\n<SHA-256 hex dari body; body kosong = hash string kosong>',
	signP3: 'Penyebab gagal yang paling sering: jam server berbeda lebih dari 5 menit → <code>TIMESTAMP_SKEW</code>; nonce dipakai ulang → <code>NONCE_REPLAY</code>; signature tidak cocok → <code>INVALID_SIGNATURE</code> (periksa urutan query dan hash body). Body bertanda tangan maksimal 1 MiB. Bila penyimpanan nonce sedang bermasalah, server membalas <code>503 HMAC_UNAVAILABLE</code>: aman di-retry, dan jalur Bearer tidak terpengaruh.',

	idemH: 'Idempotency',
	idemP: 'Kirim header <code>Idempotency-Key</code> (8–128 karakter: huruf, angka, <code>. _ : -</code>) pada setiap operasi yang mengubah uang, misalnya membuat pembayaran. Satu key mewakili satu niat bisnis, misalnya satu pesanan.',
	idemList: [
		'Key sama + body sama → hasil pertama dikembalikan lagi, tanpa membuat pembayaran baru.',
		'Key sama + body berbeda → <code>409 IDEMPOTENCY_CONFLICT</code>.',
		'Timeout atau koneksi putus → <strong>ulangi dengan key yang sama</strong>; jangan membuat key baru.'
	],

	createH: 'Buat pembayaran',
	createP: '<code>POST /v1/payments</code> membuat pembayaran QRIS. Body hanya boleh berisi <code>merchant_reference</code>, <code>amount</code> (integer rupiah), <code>currency</code>, <code>payment_method</code>, <code>description</code>, <code>outlet_id</code>, dan <code>expires_at</code>; field lain ditolak. Fee, status, dan pilihan gateway ditentukan server.',
	createRes: 'Respons 201',
	createNote: '<code>qr_code.value</code> berisi payload QRIS mentah — render sebagai gambar QR di aplikasi Anda. Respons <code>202</code> dengan <code>status: "unknown"</code> <strong>bukan berarti gagal</strong>: jangan membuat pembayaran baru, tunggu webhook atau lakukan <a href="/developers" data-go="check">cek status manual</a>.',

	statusH: 'Status',
	states: ['QR sudah terbit, menunggu pembayar', 'Sudah dibayar (final)', 'Ditolak gateway (final)', 'QR kedaluwarsa (final)', 'Dibatalkan (final)', 'Gateway belum memberi jawaban pasti. Bukan gagal: jangan buat pembayaran baru, tunggu webhook atau cek status manual'],
	statusNote: '<code>settlement_status</code> (<code>not_expected · expected · settled</code>) dan <code>refunded_amount</code> berdiri sendiri, terpisah dari <code>status</code>. Tandai pesanan lunas <strong>hanya</strong> bila <code>status == "succeeded"</code> (dari webhook atau GET) — jangan dari redirect pelanggan, karena bisa dipalsukan.',

	checkH: 'Cek status manual',
	checkP1: 'Webhook adalah cara utama menerima hasil. Namun bila webhook belum tiba, atau status <code>pending</code>/<code>unknown</code> bertahan terlalu lama, Anda bisa menanyakan status terkini langsung ke gateway lewat <code>POST /v1/payments/{id}/inquiry</code>. <code>{id}</code> adalah <code>id</code> dari EraPay, bukan <code>merchant_reference</code>; untuk mencarinya pakai <code>GET /v1/payments?merchant_reference=…</code>.',
	checkSteps: [
		'<strong>1. Kirim pengecekan.</strong> <code>POST /v1/payments/{id}/inquiry</code> dengan header <code>Content-Type: application/json</code> dan body <code>{}</code>. Hanya berlaku untuk pembayaran <code>pending</code>/<code>unknown</code>; pembayaran yang sudah final dibiarkan apa adanya.',
		'<strong>2. Baca hasilnya.</strong> Respons <code>200 {"status":"ok"}</code> hanya berarti pengecekan berhasil dijalankan — <em>bukan</em> status pembayarannya. Ambil status terbaru lewat <code>GET /v1/payments/{id}</code>.',
		'<strong>3. Biarkan server yang memutuskan.</strong> Server menerapkan hasilnya dan memverifikasi nominal; Anda tidak pernah mengubah status sendiri. Riwayat perubahan tersedia di <code>GET /v1/payments/{id}/timeline</code>.'
	],
	checkErr: P([
		['404 · PAYMENT_NOT_FOUND', 'id tidak ada atau milik merchant lain'],
		['409 · NOT_SENT_TO_GATEWAY', 'Gateway belum memberi referensi (QR belum dibuat di gateway), jadi belum ada yang bisa dicek. Buat ulang pembayaran bila perlu'],
		['409 · AMOUNT_MISMATCH', 'Gateway melaporkan sukses dengan nominal berbeda. Status tidak diubah otomatis; hubungi EraPay untuk ditinjau'],
		['502 · INQUIRY_FAILED', 'Gateway tidak menjawab (retryable) — coba lagi nanti'],
		['503 · INQUIRY_NOT_SUPPORTED', 'Gateway untuk pembayaran ini tidak mendukung pengecekan status']
	]),
	checkNote: 'Jangan memanggilnya berulang tanpa jeda: beri jeda beberapa detik dan batasi jumlah percobaan (<a href="/developers" data-go="limits">batas laju</a> tetap berlaku). Pengecekan ke gateway bisa memakan waktu hingga 30 detik, jadi set timeout klien minimal 40 detik.',

	epH: 'Daftar endpoint',
	epHead: ['Metode', 'Path', 'Keterangan'],
	ep: [
		'Membuat pembayaran QRIS (Idempotency-Key wajib)',
		'Membaca satu pembayaran; QR tersedia selama masih pending',
		'Daftar pembayaran. Filter: status, merchant_reference, from, to, limit (1–100), cursor. Halaman berikutnya lewat next_cursor',
		'Cek status manual ke gateway; hasilnya dibaca dengan GET di atas',
		'Riwayat perubahan status satu pembayaran',
		'Ringkasan periode: from, to (YYYY-MM-DD, WIB), currency; maksimal 366 hari',
		'Saldo: payable, pending, available, in_payout, on_hold (parameter currency, default IDR)',
		'Pembayaran sukses yang belum masuk batch settlement (parameter limit, currency)',
		'Identitas key yang sedang dipakai',
		'Simulasi hasil paid | expired | failed (hanya key sandbox, bila diaktifkan)'
	],
	epNote: 'Semua request selain GET wajib menyertakan <code>Content-Type: application/json</code>; bila tidak, server membalas 415.',

	hookH: 'Webhook',
	hookP1: 'Daftarkan URL HTTPS di <a href="/dashboard/integrasi?tab=webhooks">Integrasi → Webhook</a> dan simpan secret <code>whsec_…</code>. Event yang dikirim: <code>payment.succeeded|failed|expired|cancelled</code>, <code>refund.*</code>, dan <code>payout.*</code>. Setiap pengiriman membawa header <code>X-EraPay-Signature</code>, <code>X-EraPay-Event-Id</code>, dan <code>X-EraPay-Delivery-Attempt</code>.',
	hookPayload: 'Payload',
	hookP2: 'Header <code>X-EraPay-Signature: t=&lt;unix&gt;,v1=&lt;hex&gt;</code> dihitung dengan <code>v1 = HMAC_SHA256(secret, "&lt;t&gt;." + raw_body)</code>. Hitung atas <strong>raw body</strong> (sebelum di-parse), bandingkan secara constant-time, dan tolak bila <code>t</code> berselisih lebih dari 5 menit dari jam Anda.',
	hookList: [
		'Balas <strong>2xx</strong> secepatnya (timeout 10 detik) lalu proses di belakang. Pengiriman yang gagal diulang hingga 8 kali, kemudian masuk dead-letter dan bisa dikirim ulang manual dari dashboard.',
		'Pengiriman bersifat <strong>at-least-once</strong>: simpan <code>id</code> event dan abaikan duplikat. Urutan tidak dijamin, jadi andalkan <code>status</code> dan <code>final_at</code>, bukan urutan kedatangan.'
	],

	errH: 'Error',
	errP: 'Error memakai format <a href="https://www.rfc-editor.org/rfc/rfc9457" target="_blank" rel="noreferrer">RFC 9457</a> (<code>application/problem+json</code>). Cabangkan logika Anda dari <code>code</code>, bukan dari <code>detail</code> yang bisa berubah. Respons 429/503 membawa <code>Retry-After</code>; respons 201 membawa <code>Location</code>. Objek <code>error</code> bersarang (isinya sama) masih dikirim untuk klien lama dan akan dihapus.',
	errFmt: 'Format',
	err: [
		'Body atau parameter salah; field yang tidak dikenal ditolak',
		'Key tidak ada atau salah, atau ada masalah tanda tangan HMAC (lihat bagian HMAC)',
		'Tidak punya izin, merchant belum aktif, atau IP tidak ada di allowlist key',
		'Tidak ditemukan atau milik merchant lain',
		'Key sama dengan body berbeda, atau masih berjalan (retryable); lihat juga Cek status manual',
		'Content-Type bukan application/json',
		'Ditolak aturan bisnis',
		'Terlalu banyak request — tunggu sesuai Retry-After',
		'Gateway tidak menjawab saat cek status (retryable)',
		'Layanan sementara tidak tersedia (retryable)',
		'retryable: ulangi dengan key yang sama'
	],

	limH: 'Batas & keamanan',
	limRate: '<strong>Batas laju.</strong> Request dihitung per menit, per key dan per alamat IP. Bila terlampaui, server membalas <code>429 RATE_LIMITED</code> dengan header <code>Retry-After</code> (detik); tunggu lalu ulangi.',
	limIp: '<strong>Allowlist IP.</strong> Tiap key bisa dibatasi hingga 20 IP atau CIDR (<code>0.0.0.0/0</code> ditolak). Request dari alamat lain dijawab <code>403 IP_NOT_ALLOWED</code>, sehingga key yang bocor tidak berguna di luar server Anda. Gunakan IP tetap server Anda.',
	limTips: '<strong>Checklist produksi</strong><ul><li>Simpan key dan secret di environment variable atau secret manager; jangan di kode browser atau aplikasi mobile.</li><li>Aktifkan <code>hmac_required</code> dan allowlist IP pada key produksi.</li><li>Verifikasi webhook atas raw body dan simpan id event untuk membuang duplikat.</li><li>Rotasi key segera bila dicurigai bocor.</li><li>Selalu pakai HTTPS.</li></ul>',

	tryH: 'Coba langsung',
	tryP: 'Kirim request sungguhan ke API langsung dari halaman ini, seperti Swagger. Pilih endpoint, isi parameter, lalu tekan <strong>Kirim</strong>. Sebaiknya pakai key sandbox <code>epk_sbx_…</code>. Request diteruskan lewat server web EraPay, jadi allowlist IP pada key akan melihat IP server tersebut, bukan IP Anda.',
	tryKey: 'API key',
	tryKeyPh: 'epk_sbx_…',
	tryWarn: 'Key hanya disimpan di memori halaman ini dan dikirim sekali per request; hilang saat halaman ditutup. Jangan pakai key produksi di komputer bersama.',
	tryEp: 'Endpoint',
	tryId: 'ID pembayaran',
	tryQuery: 'Query (mis. limit=5)',
	tryBody: 'Body JSON',
	tryIdem: 'Idempotency-Key (opsional)',
	trySend: 'Kirim',
	tryCurl: 'Salin cURL',
	tryRes: 'Respons',
	tryTime: 'ms',
	tryEmpty: 'Belum ada respons — tekan Kirim.',
	tryNet: 'Tidak bisa menjangkau API (jaringan/timeout).',
	tryBtn: 'Coba',
	tryNoKey: 'Isi API key dulu.',

	guides: 'Panduan',
	reference: 'Referensi API',
	heroTitle: 'Terima pembayaran QRIS dengan REST API yang aman.',
	ctaStart: 'Mulai cepat',
	ctaSign: 'Tanda tangan HMAC',
	statEp: 'Endpoint',
	statSt: 'Status pembayaran',
	statHm: 'Direkomendasikan untuk produksi',
	theme: 'Ganti tema',

	sbH: 'Sandbox',
	sbP: 'Pakai key <code>epk_sbx_…</code>. Di luar produksi, payout hanya <em>dry run</em> sehingga tidak ada transfer nyata. Untuk mengubah hasil pembayaran tanpa memindai QR, gunakan simulator:'
};

export type Dev = typeof id;

const en: Dev = {
	title: 'EraPay API · Developer Documentation',
	doc: 'Developer Documentation',
	login: 'Sign in',
	onPage: 'On this page',
	search: 'Search the docs',
	searchPh: 'Search… (press /)',
	none: 'No results for “{q}”',
	copy: 'Copy',
	copied: 'Copied',
	verify: 'Verify',
	toc: P([
		['overview', 'Overview'],
		['auth', 'Authentication'],
		['signing', 'HMAC signing'],
		['idem', 'Idempotency'],
		['create', 'Create a payment'],
		['status', 'Status'],
		['check', 'Manual status check'],
		['endpoints', 'Endpoint list'],
		['try', 'Try it live'],
		['webhook', 'Webhooks'],
		['errors', 'Errors'],
		['limits', 'Limits & security'],
		['sandbox', 'Sandbox']
	]),
	ovLead: 'One API to create QRIS payments and receive the result by webhook. Your code only ever calls <strong>EraPay</strong>; choosing and operating the payment gateway is handled server-side.',
	features: P([
		['REST + JSON', 'Path-based resources, standard HTTP methods, JSON bodies, and accurate HTTP status codes.'],
		['Per-environment API keys', 'Sandbox (epk_sbx_…) and live (epk_live_…) keys are fully separate; a key from one environment never works in the other.'],
		['HMAC signing', 'Every request can be signed (timestamp + nonce + signature), making it tamper- and replay-proof. Recommended for production.'],
		['Signed webhooks', 'Every event is sent with an HMAC-SHA256 signature and a 5-minute time window, so it is easy to verify.'],
		['Idempotent', 'Safe to retry: the same Idempotency-Key and body always return the first result.'],
		['Manual status check', 'Webhook not here yet? Ask the gateway for the current status at any time with one endpoint.']
	]),
	ovNote: 'Base URL: <code>{base}</code> · JSON UTF-8 · money is always an integer in rupiah (no decimals) · every response carries <code>X-Request-Id</code>; include it when you contact support.',

	authH: 'Authentication',
	authP: 'Create a key in the dashboard → <a href="/dashboard/integrasi?tab=keys">Integrations → API Keys</a> and give it a name. One key covers all payment access (create, read, reports, balance); there is no scope to choose. <strong>The secret is shown only once</strong>, so store it straight away in your secret manager or server environment variables.',
	authSelf: 'To confirm which key you are using, call <code>GET /v1/api-keys/self</code>; it returns <code>key_id</code>, <code>prefix</code>, <code>merchant_id</code>, <code>environment</code>, and <code>scopes</code>.',
	authNote: '<strong>Why can’t payouts and refunds use an API key?</strong> An API key is a <em>machine</em> identity (a POS server), while moving money out needs controls built on a <em>human</em> identity: two-person approval (requester ≠ approver) and MFA when approving a payout, verified destination accounts with a waiting period after a change, and an audit trail. So payouts, refunds, bank-account management, and webhooks are available only through a dashboard session. The result: a leaked key can at worst create or read payments — never move funds or redirect where withdrawals go.',

	signH: 'HMAC signing',
	signRec: '<strong>Security recommendation:</strong> for live keys, enable <code>hmac_required</code> mode and set an <a href="/developers" data-go="limits">IP allowlist</a>. A leaked key is then useless without the HMAC secret, and an intercepted request cannot be replayed. Plain Bearer is fine for sandbox testing.',
	signP1: 'With Bearer alone, anyone who holds the key can use it. With HMAC, each request is signed with an <em>HMAC secret</em> that never travels over the network; the server recomputes the signature and rejects the request if the body, path, or time was altered. To enable it, create an HMAC secret on the key in <a href="/dashboard/integrasi?tab=keys">Integrations → API Keys</a> (shown once, together with <code>key_ref</code>), then pick a mode:',
	signModes: [
		'<code>bearer</code> — Bearer only (default).',
		'<code>hmac_optional</code> — both Bearer and HMAC are accepted; handy during migration.',
		'<code>hmac_required</code> — signed requests only; a plain Bearer is rejected with <code>HMAC_REQUIRED</code>. <strong>Recommended for production.</strong>'
	],
	signP2: 'Send four headers: <code>X-Api-Key</code> (set to the <code>key_ref</code>), <code>X-Api-Timestamp</code> (UTC epoch seconds), <code>X-Api-Nonce</code> (8–64 chars <code>A-Za-z0-9_-</code>, unique per request), and <code>X-Api-Signature</code> (hex). Signature = <code>HMAC_SHA256(secret, string_to_sign)</code>, where string_to_sign is seven newline-separated lines:',
	signFmt: 'HMAC-SHA256\n<METHOD, upper case>\n<exact path without host, e.g. /v1/payments>\n<query: keys & values sorted, URL-encoded, e.g. from=2026-10-01&limit=20; empty if none>\n<timestamp>\n<nonce>\n<SHA-256 hex of the body; empty body = hash of the empty string>',
	signP3: 'The most common causes of failure: a clock more than 5 minutes off → <code>TIMESTAMP_SKEW</code>; a reused nonce → <code>NONCE_REPLAY</code>; a mismatched signature → <code>INVALID_SIGNATURE</code> (check query ordering and the body hash). Signed bodies are limited to 1 MiB. If the nonce store is unavailable, the server answers <code>503 HMAC_UNAVAILABLE</code>: safe to retry, and Bearer is unaffected.',

	idemH: 'Idempotency',
	idemP: 'Send an <code>Idempotency-Key</code> header (8–128 chars: letters, digits, <code>. _ : -</code>) on every operation that changes money, such as creating a payment. One key stands for one business intent, for example one order.',
	idemList: [
		'Same key + same body → the first result is returned again, without creating a new payment.',
		'Same key + different body → <code>409 IDEMPOTENCY_CONFLICT</code>.',
		'Timeout or dropped connection → <strong>retry with the same key</strong>; do not generate a new one.'
	],

	createH: 'Create a payment',
	createP: '<code>POST /v1/payments</code> creates a QRIS payment. The body may only contain <code>merchant_reference</code>, <code>amount</code> (integer rupiah), <code>currency</code>, <code>payment_method</code>, <code>description</code>, <code>outlet_id</code>, and <code>expires_at</code>; any other field is rejected. Fee, status, and gateway selection are decided by the server.',
	createRes: 'Response 201',
	createNote: '<code>qr_code.value</code> is the raw QRIS payload — render it as a QR image in your app. A <code>202</code> with <code>status: "unknown"</code> <strong>does not mean failure</strong>: do not create a new payment; wait for the webhook or run a <a href="/developers" data-go="check">manual status check</a>.',

	statusH: 'Status',
	states: ['QR issued, waiting for the payer', 'Paid (final)', 'Rejected by the gateway (final)', 'QR expired (final)', 'Cancelled (final)', 'The gateway has not given a definitive answer. Not a failure: do not create a new payment; wait for the webhook or check manually'],
	statusNote: '<code>settlement_status</code> (<code>not_expected · expected · settled</code>) and <code>refunded_amount</code> stand on their own, separate from <code>status</code>. Mark an order as paid <strong>only</strong> when <code>status == "succeeded"</code> (from a webhook or GET) — never from the customer redirect, which can be forged.',

	checkH: 'Manual status check',
	checkP1: 'Webhooks are the primary way to get results. But if a webhook has not arrived, or <code>pending</code>/<code>unknown</code> lasts too long, you can ask the gateway for the current status directly with <code>POST /v1/payments/{id}/inquiry</code>. <code>{id}</code> is the EraPay <code>id</code>, not your <code>merchant_reference</code>; to find it use <code>GET /v1/payments?merchant_reference=…</code>.',
	checkSteps: [
		'<strong>1. Send the check.</strong> <code>POST /v1/payments/{id}/inquiry</code> with the header <code>Content-Type: application/json</code> and body <code>{}</code>. It only applies to <code>pending</code>/<code>unknown</code> payments; a payment that is already final is left untouched.',
		'<strong>2. Read the result.</strong> A <code>200 {"status":"ok"}</code> only means the check ran — it is <em>not</em> the payment status. Fetch the latest status with <code>GET /v1/payments/{id}</code>.',
		'<strong>3. Let the server decide.</strong> The server applies the result and verifies the amount; you never change a status yourself. The change history is at <code>GET /v1/payments/{id}/timeline</code>.'
	],
	checkErr: P([
		['404 · PAYMENT_NOT_FOUND', 'The id does not exist or belongs to another merchant'],
		['409 · NOT_SENT_TO_GATEWAY', 'The gateway has not returned a reference yet (the QR was not created at the gateway), so there is nothing to check. Create the payment again if needed'],
		['409 · AMOUNT_MISMATCH', 'The gateway reports success with a different amount. The status is not changed automatically; contact EraPay for review'],
		['502 · INQUIRY_FAILED', 'The gateway did not answer (retryable) — try again later'],
		['503 · INQUIRY_NOT_SUPPORTED', 'The gateway for this payment does not support status checks']
	]),
	checkNote: 'Do not call it in a tight loop: wait a few seconds between tries and cap the number of attempts (the <a href="/developers" data-go="limits">rate limit</a> still applies). The gateway check can take up to 30 seconds, so set your client timeout to at least 40 seconds.',

	epH: 'Endpoint list',
	epHead: ['Method', 'Path', 'Description'],
	ep: [
		'Create a QRIS payment (Idempotency-Key required)',
		'Read one payment; the QR is available while it is still pending',
		'List payments. Filters: status, merchant_reference, from, to, limit (1–100), cursor. Get the next page with next_cursor',
		'Manual status check at the gateway; read the result with the GET above',
		'Status change history of one payment',
		'Period summary: from, to (YYYY-MM-DD, WIB), currency; up to 366 days',
		'Balance: payable, pending, available, in_payout, on_hold (currency parameter, default IDR)',
		'Succeeded payments not yet in a settlement batch (limit and currency parameters)',
		'Identity of the key in use',
		'Simulate the outcome paid | expired | failed (sandbox keys only, when enabled)'
	],
	epNote: 'Every request other than GET must send <code>Content-Type: application/json</code>; otherwise the server answers 415.',

	hookH: 'Webhooks',
	hookP1: 'Register an HTTPS URL in <a href="/dashboard/integrasi?tab=webhooks">Integrations → Webhooks</a> and keep the <code>whsec_…</code> secret. Events sent: <code>payment.succeeded|failed|expired|cancelled</code>, <code>refund.*</code>, and <code>payout.*</code>. Every delivery carries the headers <code>X-EraPay-Signature</code>, <code>X-EraPay-Event-Id</code>, and <code>X-EraPay-Delivery-Attempt</code>.',
	hookPayload: 'Payload',
	hookP2: 'The <code>X-EraPay-Signature: t=&lt;unix&gt;,v1=&lt;hex&gt;</code> header is computed as <code>v1 = HMAC_SHA256(secret, "&lt;t&gt;." + raw_body)</code>. Compute it over the <strong>raw body</strong> (before parsing), compare in constant time, and reject if <code>t</code> is more than 5 minutes away from your clock.',
	hookList: [
		'Reply <strong>2xx</strong> as soon as possible (10-second timeout) and process in the background. Failed deliveries are retried up to 8 times, then dead-lettered, and can be resent manually from the dashboard.',
		'Delivery is <strong>at-least-once</strong>: store the event <code>id</code> and ignore duplicates. Order is not guaranteed, so rely on <code>status</code> and <code>final_at</code>, not on arrival order.'
	],

	errH: 'Errors',
	errP: 'Errors use the <a href="https://www.rfc-editor.org/rfc/rfc9457" target="_blank" rel="noreferrer">RFC 9457</a> format (<code>application/problem+json</code>). Branch your logic on <code>code</code>, not on <code>detail</code>, which may change. 429/503 responses carry <code>Retry-After</code>; 201 responses carry <code>Location</code>. The nested <code>error</code> object (same content) is still sent for old clients and will be removed.',
	errFmt: 'Format',
	err: [
		'Bad body or parameter; unknown fields are rejected',
		'Missing or invalid key, or an HMAC signature problem (see the HMAC section)',
		'No permission, merchant not active, or the IP is not on the key’s allowlist',
		'Not found or belongs to another merchant',
		'Same key with a different body, or still in progress (retryable); see also Manual status check',
		'Content-Type is not application/json',
		'Rejected by a business rule',
		'Too many requests — wait as Retry-After says',
		'The gateway did not answer the status check (retryable)',
		'Service temporarily unavailable (retryable)',
		'retryable: retry with the same key'
	],

	limH: 'Limits & security',
	limRate: '<strong>Rate limit.</strong> Requests are counted per minute, per key and per IP address. When exceeded, the server answers <code>429 RATE_LIMITED</code> with a <code>Retry-After</code> header (seconds); wait, then retry.',
	limIp: '<strong>IP allowlist.</strong> Each key can be restricted to up to 20 IPs or CIDRs (<code>0.0.0.0/0</code> is rejected). Requests from any other address get <code>403 IP_NOT_ALLOWED</code>, so a leaked key is useless outside your servers. Use your servers’ fixed IPs.',
	limTips: '<strong>Production checklist</strong><ul><li>Keep keys and secrets in environment variables or a secret manager; never in browser or mobile-app code.</li><li>Enable <code>hmac_required</code> and an IP allowlist on live keys.</li><li>Verify webhooks over the raw body and store event ids to drop duplicates.</li><li>Rotate a key immediately if you suspect a leak.</li><li>Always use HTTPS.</li></ul>',

	tryH: 'Try it live',
	tryP: 'Send real requests to the API straight from this page, like Swagger. Pick an endpoint, fill in the parameters, then press <strong>Send</strong>. Prefer a sandbox <code>epk_sbx_…</code> key. Requests are forwarded through the EraPay web server, so a key’s IP allowlist sees that server’s IP, not yours.',
	tryKey: 'API key',
	tryKeyPh: 'epk_sbx_…',
	tryWarn: 'The key lives only in this page’s memory and is sent once per request; it is gone when you close the page. Do not use a live key on a shared computer.',
	tryEp: 'Endpoint',
	tryId: 'Payment ID',
	tryQuery: 'Query (e.g. limit=5)',
	tryBody: 'JSON body',
	tryIdem: 'Idempotency-Key (optional)',
	trySend: 'Send',
	tryCurl: 'Copy cURL',
	tryRes: 'Response',
	tryTime: 'ms',
	tryEmpty: 'No response yet — press Send.',
	tryNet: 'Could not reach the API (network/timeout).',
	tryBtn: 'Try',
	tryNoKey: 'Enter an API key first.',

	guides: 'Guides',
	reference: 'API Reference',
	heroTitle: 'Accept QRIS payments with a secure REST API.',
	ctaStart: 'Quick start',
	ctaSign: 'HMAC signing',
	statEp: 'Endpoints',
	statSt: 'Payment statuses',
	statHm: 'Recommended for production',
	theme: 'Toggle theme',

	sbH: 'Sandbox',
	sbP: 'Use an <code>epk_sbx_…</code> key. Outside production, payouts are only a <em>dry run</em>, so no real transfer happens. To change a payment’s outcome without scanning the QR, use the simulator:'
};

const ja: Dev = {
	title: 'EraPay API · 開発者ドキュメント',
	doc: '開発者ドキュメント',
	login: 'ログイン',
	onPage: 'このページ',
	search: 'ドキュメント内を検索',
	searchPh: '検索…（/ キー）',
	none: '「{q}」に一致する結果はありません',
	copy: 'コピー',
	copied: 'コピー済み',
	verify: '検証',
	toc: P([
		['overview', '概要'],
		['auth', '認証'],
		['signing', 'HMAC 署名'],
		['idem', '冪等性'],
		['create', '決済の作成'],
		['status', 'ステータス'],
		['check', '手動ステータス確認'],
		['endpoints', 'エンドポイント一覧'],
		['try', 'ライブ実行'],
		['webhook', 'Webhook'],
		['errors', 'エラー'],
		['limits', '制限とセキュリティ'],
		['sandbox', 'サンドボックス']
	]),
	ovLead: 'QRIS 決済の作成と、Webhook による結果の受信を 1 つの API で行えます。お客様のコードが呼び出すのは<strong>EraPay だけ</strong>で、決済ゲートウェイの選択と運用はサーバー側で処理されます。',
	features: P([
		['REST + JSON', 'パスベースのリソース、標準の HTTP メソッド、JSON ボディ、正確な HTTP ステータスコード。'],
		['環境ごとの API キー', 'サンドボックス（epk_sbx_…）と本番（epk_live_…）のキーは完全に別で、一方の環境のキーは他方では使えません。'],
		['HMAC 署名', 'すべてのリクエストに署名（タイムスタンプ + ノンス + 署名）でき、改ざんとリプレイを防ぎます。本番での利用を推奨します。'],
		['署名付き Webhook', '各イベントは HMAC-SHA256 署名と 5 分の有効時間付きで送られるため、検証が簡単です。'],
		['冪等', '安全に再試行できます。同じ Idempotency-Key と同じボディなら、常に最初の結果が返ります。'],
		['手動ステータス確認', 'Webhook がまだ届かない場合も、1 つのエンドポイントでゲートウェイの現在の状態をいつでも確認できます。']
	]),
	ovNote: 'Base URL：<code>{base}</code> · JSON UTF-8 · 金額は常に整数のルピア（小数なし）· すべてのレスポンスに <code>X-Request-Id</code> が付きます。サポートへの問い合わせ時にお知らせください。',

	authH: '認証',
	authP: 'ダッシュボードの <a href="/dashboard/integrasi?tab=keys">連携 → API キー</a> でキーを作成し、名前を付けます。1 つのキーで決済に関するすべての操作（作成・参照・レポート・残高）ができ、スコープの選択はありません。<strong>シークレットは 1 度しか表示されない</strong>ため、すぐにシークレットマネージャーやサーバーの環境変数に保管してください。',
	authSelf: '使用中のキーを確認するには <code>GET /v1/api-keys/self</code> を呼び出します。<code>key_id</code>、<code>prefix</code>、<code>merchant_id</code>、<code>environment</code>、<code>scopes</code> が返ります。',
	authNote: '<strong>なぜペイアウトと返金は API キーで実行できないのか？</strong> API キーは<em>マシン</em>（POS サーバー）の ID ですが、出金には<em>人間</em>の ID を前提とした統制が必要です。すなわち、ペイアウト承認時の二者承認（申請者 ≠ 承認者）と MFA、確認済みの送金先口座（変更後は待機期間あり）、そして監査証跡です。そのため、ペイアウト、返金、銀行口座の管理、Webhook の管理はダッシュボードのセッションからのみ可能です。結果として、漏えいしたキーでできるのは決済の作成と参照まで。資金の移動や出金先の変更は決してできません。',

	signH: 'HMAC 署名',
	signRec: '<strong>セキュリティ推奨：</strong>本番キーでは <code>hmac_required</code> モードを有効にし、<a href="/developers" data-go="limits">IP 許可リスト</a>を設定してください。キーが漏えいしても HMAC シークレットがなければ使えず、傍受されたリクエストを再送することもできません。サンドボックスでのテストなら Bearer のみでも問題ありません。',
	signP1: 'Bearer のみの場合、キーを持つ人なら誰でも使えてしまいます。HMAC では、ネットワーク上に送られない <em>HMAC シークレット</em>で各リクエストに署名します。サーバーは署名を再計算し、ボディ・パス・時刻が改ざんされていれば拒否します。有効にするには、<a href="/dashboard/integrasi?tab=keys">連携 → API キー</a>のキーで HMAC シークレットを作成し（<code>key_ref</code> とともに 1 度だけ表示）、モードを選びます：',
	signModes: [
		'<code>bearer</code> — Bearer のみ（既定）。',
		'<code>hmac_optional</code> — Bearer と HMAC の両方を受け付けます。移行期間に便利です。',
		'<code>hmac_required</code> — 署名付きリクエストのみ。Bearer のみのリクエストは <code>HMAC_REQUIRED</code> で拒否されます。<strong>本番での利用を推奨します。</strong>'
	],
	signP2: '4 つのヘッダーを送ります：<code>X-Api-Key</code>（<code>key_ref</code> を設定）、<code>X-Api-Timestamp</code>（UTC のエポック秒）、<code>X-Api-Nonce</code>（8〜64 文字の <code>A-Za-z0-9_-</code>、リクエストごとに一意）、<code>X-Api-Signature</code>（16 進）。署名 = <code>HMAC_SHA256(secret, string_to_sign)</code> で、string_to_sign は改行区切りの 7 行です：',
	signFmt: 'HMAC-SHA256\n<METHOD（大文字）>\n<ホストを除いた正確なパス。例：/v1/payments>\n<クエリ：キーと値をソートし URL エンコード。例：from=2026-10-01&limit=20（なければ空）>\n<タイムスタンプ>\n<ノンス>\n<ボディの SHA-256（16 進）。ボディが空なら空文字列のハッシュ>',
	signP3: '失敗の原因で最も多いのは次の 3 つです。時計が 5 分以上ずれている → <code>TIMESTAMP_SKEW</code>、ノンスの再利用 → <code>NONCE_REPLAY</code>、署名の不一致 → <code>INVALID_SIGNATURE</code>（クエリの並び順とボディのハッシュを確認）。署名付きボディは最大 1 MiB です。ノンスの保存先が利用できない場合は <code>503 HMAC_UNAVAILABLE</code> が返ります。再試行しても安全で、Bearer には影響しません。',

	idemH: '冪等性',
	idemP: '決済の作成など、お金が動くすべての操作には <code>Idempotency-Key</code> ヘッダー（8〜128 文字：英数字と <code>. _ : -</code>）を付けてください。1 つのキーは 1 つの業務上の意図（例：1 件の注文）を表します。',
	idemList: [
		'同じキー + 同じボディ → 新しい決済は作られず、最初の結果が再び返されます。',
		'同じキー + 異なるボディ → <code>409 IDEMPOTENCY_CONFLICT</code>。',
		'タイムアウトや通信断 → <strong>同じキーで再試行</strong>してください。新しいキーは作らないでください。'
	],

	createH: '決済の作成',
	createP: '<code>POST /v1/payments</code> で QRIS 決済を作成します。ボディに指定できるのは <code>merchant_reference</code>、<code>amount</code>（整数のルピア）、<code>currency</code>、<code>payment_method</code>、<code>description</code>、<code>outlet_id</code>、<code>expires_at</code> のみで、それ以外のフィールドは拒否されます。手数料・ステータス・ゲートウェイの選択はサーバーが決定します。',
	createRes: 'レスポンス 201',
	createNote: '<code>qr_code.value</code> は QRIS のペイロードそのものです。アプリ側で QR 画像として表示してください。<code>status: "unknown"</code> の <code>202</code> は<strong>失敗を意味しません</strong>。新しい決済は作らず、Webhook を待つか<a href="/developers" data-go="check">手動でステータスを確認</a>してください。',

	statusH: 'ステータス',
	states: ['QR 発行済み、支払い待ち', '支払い済み（確定）', 'ゲートウェイが拒否（確定）', 'QR の有効期限切れ（確定）', 'キャンセル済み（確定）', 'ゲートウェイから確定的な応答がありません。失敗ではありません。新しい決済は作らず、Webhook を待つか手動で確認してください'],
	statusNote: '<code>settlement_status</code>（<code>not_expected · expected · settled</code>）と <code>refunded_amount</code> は <code>status</code> とは独立しています。注文を支払い済みにするのは <code>status == "succeeded"</code>（Webhook または GET）のときだけにしてください。偽造され得る顧客のリダイレクトを根拠にしないでください。',

	checkH: '手動ステータス確認',
	checkP1: '結果の受信は Webhook が基本です。ただし Webhook が届かない、または <code>pending</code>/<code>unknown</code> が長引く場合は、<code>POST /v1/payments/{id}/inquiry</code> でゲートウェイに現在の状態を直接問い合わせできます。<code>{id}</code> は EraPay の <code>id</code> であり、<code>merchant_reference</code> ではありません。<code>GET /v1/payments?merchant_reference=…</code> で検索できます。',
	checkSteps: [
		'<strong>1. 確認を送る。</strong><code>Content-Type: application/json</code> ヘッダーとボディ <code>{}</code> で <code>POST /v1/payments/{id}/inquiry</code> を呼び出します。対象は <code>pending</code>/<code>unknown</code> の決済のみで、すでに確定した決済は変更されません。',
		'<strong>2. 結果を読む。</strong><code>200 {"status":"ok"}</code> は確認が実行されたことを示すだけで、決済のステータスでは<em>ありません</em>。最新のステータスは <code>GET /v1/payments/{id}</code> で取得してください。',
		'<strong>3. 判断はサーバーに任せる。</strong>サーバーが結果を反映し、金額も検証します。ステータスを自分で変更することはありません。変更履歴は <code>GET /v1/payments/{id}/timeline</code> で確認できます。'
	],
	checkErr: P([
		['404 · PAYMENT_NOT_FOUND', 'id が存在しない、または他の加盟店のものです'],
		['409 · NOT_SENT_TO_GATEWAY', 'ゲートウェイからまだ参照番号が返っていない（QR がゲートウェイで作成されていない）ため、確認できる対象がありません。必要なら決済を作り直してください'],
		['409 · AMOUNT_MISMATCH', 'ゲートウェイが異なる金額で成功を報告しています。ステータスは自動では変更されません。EraPay にお問い合わせください'],
		['502 · INQUIRY_FAILED', 'ゲートウェイが応答しませんでした（再試行可）— しばらくしてからやり直してください'],
		['503 · INQUIRY_NOT_SUPPORTED', 'この決済のゲートウェイはステータス確認に対応していません']
	]),
	checkNote: '間隔を空けずに連続で呼び出さないでください。数秒あけ、試行回数にも上限を設けてください（<a href="/developers" data-go="limits">レート制限</a>は適用されます）。ゲートウェイへの確認には最大 30 秒かかるため、クライアントのタイムアウトは 40 秒以上にしてください。',

	epH: 'エンドポイント一覧',
	epHead: ['メソッド', 'パス', '説明'],
	ep: [
		'QRIS 決済の作成（Idempotency-Key 必須）',
		'決済を 1 件取得。pending の間は QR を取得できます',
		'決済の一覧。フィルター：status、merchant_reference、from、to、limit（1〜100）、cursor。次ページは next_cursor で取得',
		'ゲートウェイへの手動ステータス確認。結果は上の GET で取得',
		'1 件の決済のステータス変更履歴',
		'期間サマリー：from、to（YYYY-MM-DD、WIB）、currency。最大 366 日',
		'残高：payable、pending、available、in_payout、on_hold（currency パラメーター、既定は IDR）',
		'まだ精算バッチに入っていない成功決済（limit、currency パラメーター）',
		'使用中のキーの情報',
		'結果 paid | expired | failed のシミュレート（サンドボックスキーのみ、有効な場合）'
	],
	epNote: 'GET 以外のリクエストはすべて <code>Content-Type: application/json</code> が必須です。ない場合、サーバーは 415 を返します。',

	hookH: 'Webhook',
	hookP1: '<a href="/dashboard/integrasi?tab=webhooks">連携 → Webhook</a> で HTTPS の URL を登録し、<code>whsec_…</code> シークレットを保管してください。送信されるイベント：<code>payment.succeeded|failed|expired|cancelled</code>、<code>refund.*</code>、<code>payout.*</code>。各送信には <code>X-EraPay-Signature</code>、<code>X-EraPay-Event-Id</code>、<code>X-EraPay-Delivery-Attempt</code> ヘッダーが付きます。',
	hookPayload: 'ペイロード',
	hookP2: '<code>X-EraPay-Signature: t=&lt;unix&gt;,v1=&lt;hex&gt;</code> ヘッダーは <code>v1 = HMAC_SHA256(secret, "&lt;t&gt;." + raw_body)</code> で計算されます。パース前の<strong>生のボディ</strong>に対して計算し、定数時間で比較し、<code>t</code> が自分の時計と 5 分以上ずれていたら拒否してください。',
	hookList: [
		'できるだけ早く <strong>2xx</strong> を返し（タイムアウト 10 秒）、処理はバックグラウンドで行ってください。失敗した送信は最大 8 回再試行され、その後デッドレターになり、ダッシュボードから手動で再送できます。',
		'配信は <strong>at-least-once</strong> です。イベントの <code>id</code> を保存して重複を無視してください。順序は保証されないため、到着順ではなく <code>status</code> と <code>final_at</code> を基準にしてください。'
	],

	errH: 'エラー',
	errP: 'エラーは <a href="https://www.rfc-editor.org/rfc/rfc9457" target="_blank" rel="noreferrer">RFC 9457</a>（<code>application/problem+json</code>）形式です。変更される可能性のある <code>detail</code> ではなく、<code>code</code> で処理を分岐してください。429/503 には <code>Retry-After</code>、201 には <code>Location</code> が付きます。入れ子の <code>error</code> オブジェクト（同じ内容）は旧クライアント向けにまだ送られますが、廃止予定です。',
	errFmt: '形式',
	err: [
		'ボディまたはパラメーターが不正。未知のフィールドは拒否されます',
		'キーが無い／不正、または HMAC 署名の問題（HMAC の項を参照）',
		'権限がない、加盟店が有効でない、またはキーの許可リストにない IP',
		'存在しない、または他の加盟店のものです',
		'同じキーで異なるボディ、または処理中（再試行可）。手動ステータス確認も参照',
		'Content-Type が application/json ではありません',
		'ビジネスルールにより拒否',
		'リクエストが多すぎます — Retry-After に従って待ってください',
		'ステータス確認でゲートウェイが応答しませんでした（再試行可）',
		'サービスが一時的に利用できません（再試行可）',
		'retryable：同じキーで再試行してください'
	],

	limH: '制限とセキュリティ',
	limRate: '<strong>レート制限。</strong>リクエストはキーごと、IP アドレスごとに 1 分単位で集計されます。超過すると <code>429 RATE_LIMITED</code> と <code>Retry-After</code> ヘッダー（秒）が返るので、待ってから再試行してください。',
	limIp: '<strong>IP 許可リスト。</strong>キーごとに最大 20 件の IP または CIDR に制限できます（<code>0.0.0.0/0</code> は不可）。それ以外のアドレスからのリクエストは <code>403 IP_NOT_ALLOWED</code> となり、漏えいしたキーはサーバー外では使えません。サーバーの固定 IP を使ってください。',
	limTips: '<strong>本番チェックリスト</strong><ul><li>キーとシークレットは環境変数やシークレットマネージャーに保管し、ブラウザやモバイルアプリのコードには入れない。</li><li>本番キーでは <code>hmac_required</code> と IP 許可リストを有効にする。</li><li>Webhook は生のボディで検証し、イベント ID を保存して重複を除外する。</li><li>漏えいが疑われたらすぐにキーをローテーションする。</li><li>常に HTTPS を使う。</li></ul>',

	tryH: 'ライブ実行',
	tryP: 'Swagger のように、このページから実際の API にリクエストを送れます。エンドポイントを選び、パラメーターを入力して<strong>送信</strong>を押してください。サンドボックスの <code>epk_sbx_…</code> キーを推奨します。リクエストは EraPay の Web サーバー経由で転送されるため、キーの IP 許可リストにはお客様の IP ではなくそのサーバーの IP が見えます。',
	tryKey: 'API キー',
	tryKeyPh: 'epk_sbx_…',
	tryWarn: 'キーはこのページのメモリ内にのみ保持され、リクエストごとに 1 回送信されます。ページを閉じると消えます。共有 PC で本番キーを使わないでください。',
	tryEp: 'エンドポイント',
	tryId: '決済 ID',
	tryQuery: 'クエリ（例：limit=5）',
	tryBody: 'JSON ボディ',
	tryIdem: 'Idempotency-Key（任意）',
	trySend: '送信',
	tryCurl: 'cURL をコピー',
	tryRes: 'レスポンス',
	tryTime: 'ms',
	tryEmpty: 'まだレスポンスがありません — 送信を押してください。',
	tryNet: 'API に接続できません（ネットワーク／タイムアウト）。',
	tryBtn: '実行',
	tryNoKey: '先に API キーを入力してください。',

	guides: 'ガイド',
	reference: 'API リファレンス',
	heroTitle: '安全な REST API で QRIS 決済を受け付けましょう。',
	ctaStart: 'クイックスタート',
	ctaSign: 'HMAC 署名',
	statEp: 'エンドポイント',
	statSt: '決済ステータス',
	statHm: '本番での利用を推奨',
	theme: 'テーマ切替',

	sbH: 'サンドボックス',
	sbP: '<code>epk_sbx_…</code> キーを使います。本番以外ではペイアウトは<em>ドライラン</em>のみで、実際の送金は行われません。QR をスキャンせずに決済の結果を変更するには、シミュレーターを使います：'
};

export const dev: Record<Lang, Dev> = { id, en, ja };
