# API [api] (PRD §5)

Baca juga: `../PRD.md`, `payment.md`, `data.md`.

**Prinsip:** base URL terpisah sandbox/prod; `/v1`; JSON UTF-8 HTTPS; ID opaque; idempotency wajib untuk create payment & operasi finansial yang bisa di-retry; format error/pagination (cursor)/timestamp/correlation ID konsisten; tanpa stack trace di respons publik. Endpoint admin/dashboard terpisah, auth user (bukan API key POS).

```
POST /v1/payments                        GET /v1/payments/{id}
GET  /v1/payments?merchant_reference=&status=&from=&to=&cursor=
POST /v1/payments/{id}/cancel   [cap]    POST /v1/payments/{id}/refund [cap]
POST /v1/payments/{id}/inquiry           # cek status manual: tanya ulang status ke gateway (DOKU), terapkan hasil (source=inquiry)
GET  /v1/refunds/{id}
POST|GET /v1/webhook-endpoints           POST /v1/webhook-endpoints/{id}/rotate-secret
GET  /v1/webhook-deliveries              GET /v1/merchant/profile
GET  /v1/reports/transactions            GET /v1/reports/settlements
POST /webhooks/{gateway}                 # inbound dari gateway (bukan API publik POS)
GET  /v1/balance                         GET /v1/payouts[/{id}]
POST /v1/payouts                         # on-demand, jika diaktifkan
```
`[cap]` = hanya jika `Capabilities()` gateway aktif mendukung.

**Gateway di API publik:** POS tidak memilih gateway; EraPay memilih dari konfigurasi merchant. Respons boleh memuat `gateway` (kode, informasional). Payload QR tetap `provider_defined`. Webhook outbound & error EraPay tidak membocorkan format gateway.

**Create payment (konseptual, bukan kontrak gateway):** header `Authorization: Bearer <key>`, `Idempotency-Key`, opsional `X-Correlation-ID`.
Body: `{merchant_reference, amount:100000, currency:"IDR", payment_method:"QRIS", description, expires_at, metadata:{outlet_code}}`.
Respons: `{id, merchant_reference, amount (=gross_amount), fee:{bearer, mdr_fee, platform_fee, merchant_net}, currency, payment_method, gateway, status:"pending", qr_code:{type:"provider_defined", value:<dari gateway>}, expires_at, created_at}`.

**Error:** `{error:{code, message, request_id, retryable}}`.
Kode: `VALIDATION_ERROR, UNAUTHORIZED, FORBIDDEN, MERCHANT_NOT_ACTIVE, PAYMENT_METHOD_UNAVAILABLE, IDEMPOTENCY_CONFLICT, PAYMENT_NOT_FOUND, GATEWAY_TIMEOUT, GATEWAY_REJECTED, PAYMENT_STATUS_UNKNOWN, RATE_LIMITED, INQUIRY_NOT_SUPPORTED, AMOUNT_MISMATCH, INQUIRY_FAILED, INTERNAL_ERROR`.

**Idempotency:** scope min. merchant + operasi; simpan key, hash request kanonik, resource ID, status proses, expiry. Key sama+request sama → hasil pertama; key sama+payload beda → `IDEMPOTENCY_CONFLICT`. Unique constraint di PostgreSQL. Crash setelah gateway terima tapi sebelum respons tersimpan → inquiry/recovery dulu sebelum ulang create.

## Pengamanan API: HMAC, allowlist IP, jalur ekosistem [api-sec]

**Status (8 Des 2026): Fase 1, 3, 4 dan allowlist IP sudah dikodekan (semua bawaan mati); Fase 2 menunggu uji rantai nyata. Tidak mengubah §0 Invarian** (khusus 7, 12: `merchant_id` dari identitas terautentikasi; secret dienkripsi at-rest, tampil sekali).

### Kondisi saat ini (diperiksa di kode, 7 Des 2026)
- `/v1/*`: hanya `Authorization: Bearer epk_…` (hash tersimpan). Tidak ada tanda tangan per request dan tidak ada allowlist IP per key.
- Webhook keluar: HMAC-SHA256 `X-EraPay-Signature: t=<unix>,v1=<hex>` atas `"<t>." + body`, toleransi 5 menit. **Format ini dipakai penerima (ARUS) dan tidak boleh diubah.**
- Listener Android: HMAC sendiri (`X-Listener-Signature`, `X-Listener-Timestamp`, `X-Listener-Delivery-Id`). Tidak memakai `/v1`.
- ARUS (satu mesin dengan EraPay lewat tunnel): memanggil `/v1/payments` dengan Bearer, dan `/v1/integrations/arus/*` dengan dua token statis (`ERAPAY_ARUS_PROVISION_TOKEN`, `ERAPAY_ARUS_KEY_TOKEN`). Jalur ini dapat membuat tenant, **menyetujui merchant, menerbitkan API key, SSO, atur Listener**, dan terpasang di router publik yang sama.
- `clientIP` memakai entri **terakhir** `X-Forwarded-For` bila peer ada di `ERAPAY_TRUSTED_PROXIES` (bawaan `127.0.0.1`). Belum diuji di belakang tunnel + proxy.

### Prinsip
1. **Klien yang sudah jalan (ARUS backend, ARUS Mobile, Listener) tidak boleh diubah atau putus.** ARUS Mobile memanggil backend ARUS, bukan EraPay.
2. Semua pengaman baru **bawaan mati**, diaktifkan per key. Aktivasi bisa dibatalkan tanpa deploy.
3. **Status ekosistem tidak boleh ditentukan oleh data yang bisa ditulis lewat database.** Kolom di DB hanya "mengajukan"; pelonggaran hanya berlaku bila request tiba lewat jalur yang ditentukan di luar DB (lihat Fase 1).

### Fase 1: tutup jalur ekosistem (prioritas tertinggi, tanpa perubahan klien)
- Pisahkan pintu: **publik** (yang di-expose tunnel/proxy) dan **internal** (`127.0.0.1` / jaringan privat, tidak pernah di-expose).
- `/v1/integrations/arus/*` hanya dilayani di pintu internal; di pintu publik dijawab `404`. Cara paling murah: blokir path itu di proxy/tunnel publik dan arahkan ARUS ke alamat internal. Opsi kode: dua listener dengan router berbeda.
- Rotasi kedua token ARUS setelah jalur ditutup (selama ini terjangkau publik).
- **Jangan** memakai "request dari localhost" sebagai bukti ekosistem: lalu lintas tunnel juga tiba dari localhost. Pembeda adalah **pintu**, bukan IP.
- Uji wajib: request ke `/v1/integrations/arus/...` lewat domain publik mendapat 404; lewat pintu internal diproses; Bearer salah tetap 401; ARUS (satu mesin) tetap bisa membuat tenant, menerbitkan key, dan menyetujui.

### Fase 2: pembacaan IP klien yang benar
- Uji rantai nyata (tunnel → proxy → EraPay): apa isi `RemoteAddr` dan `X-Forwarded-For` saat tiba. Bila entri terakhir selalu `127.0.0.1`, batas laju per IP dan allowlist runtuh menjadi satu IP.
- Bila perlu, baca IP klien dari header yang disuntik tunnel (mis. `CF-Connecting-IP`) **hanya** bila peer = tunnel/proxy sendiri; selain itu abaikan header.
- Hasil uji dicatat di dokumen ini sebelum Fase 3-4 dibangun.

### Fase 3: batas laju dan alarm per key (server saja)
- Batas laju `/v1/*` per key (dan per IP bila Fase 2 selesai); respons `429 RATE_LIMITED` (kode sudah ada).
- Catat IP terakhir tiap key; IP baru → entri audit + notifikasi ke owner. Tidak memblokir.
- Perubahan tipe/mode key atau daftar IP → audit + notifikasi admin platform.

### Fase 4: HMAC per request untuk klien di luar ekosistem (opsional per key)
- Mode key: `bearer` (bawaan) → `hmac_optional` → `hmac_required`. Mundur ke `bearer` tanpa deploy.
- Selaras ARUS `extapi` agar developer yang sudah paham ARUS langsung mengerti. Header: `X-Api-Key`, `X-Api-Timestamp`, `X-Api-Nonce`, `X-Api-Signature`. String kanonik 7 baris dipisah `\n`: `HMAC-SHA256`, METHOD, path persis, query terurut, timestamp, nonce, SHA-256 hex body.
- **Timestamp = epoch detik UTC** (bukan teks tanggal lokal). Tidak terpengaruh WIB/WITA. Toleransi 5 menit; jangan dilonggarkan. Pesan error menyebut selisih (`TIMESTAMP_SKEW`); selisih tepat 3600/7200 dtk = bug zona di klien.
- Nonce disimpan di Redis (TTL ≥ toleransi) untuk anti replay; nonce ganda → `401`. Bila Redis tidak tersedia, request ber-HMAC **ditolak** (+ alarm); jalur `bearer` tidak boleh ikut bergantung pada Redis.
- Secret HMAC **dienkripsi at-rest** (server harus bisa menghitung ulang; hash saja tidak cukup), tampil sekali, dibuat lewat rotasi. Migrasi skema + uji.
- Versi algoritma ada di string kanonik, sehingga algoritma baru bisa berjalan berdampingan dengan yang lama.
- Webhook keluar **tidak berubah**. Bila suatu hari diganti, kirim dua tanda tangan (`v1=…` + versi baru) dan tunggu semua penerima siap.

### Allowlist IP/CIDR per key (opsional, bawaan mati)
- Berguna untuk server ber-IP tetap. **Bukan syarat** HMAC. Klien ber-IP dinamis tidak dipaksa; mereka mengandalkan HMAC.
- Allowlist domain tidak dipakai (resolusi DNS lambat/cache basi/bergantung akun DDNS).
- Berlaku hanya setelah Fase 2 membuktikan IP klien terbaca benar.

### Tipe key `ecosystem` vs `external`
- `external` (bawaan): HMAC dapat diwajibkan per key.
- `ecosystem`: Bearer tanpa HMAC **hanya diterima di pintu internal** (Fase 1). Di pintu publik, key bertanda `ecosystem` diperlakukan sebagai `external`. Membalik flag lewat DB atau dashboard saja **tidak** memberi pelonggaran.
- Hanya admin platform yang dapat mengubah tipe, lewat sesi dashboard (bukan API key), maker ≠ checker, tercatat di audit. Owner merchant tidak dapat menaikkan key sendiri.
- Key ekosistem tetap dibatasi scope (`payment:create`, `payment:read`), tanpa uang keluar.

### Status implementasi (8 Des 2026)
- **Fase 1:** `ERAPAY_INTERNAL_ADDR` menyalakan listener kedua (`NewInternalRouter`). Bila terisi, `/v1/integrations/arus/*` hanya ada di sana dan 404 di pintu publik; bila kosong perilaku lama tetap (log memberi peringatan). **ARUS saat ini memanggil lewat domain publik (`ERAPAY_BASE_URL`), jadi arahkan ke alamat internal dulu.** Rotasi token ARUS adalah langkah operasional (belum dilakukan).
- **Fase 2:** `ERAPAY_CLIENT_IP_HEADER` dibaca hanya dari peer tepercaya. Uji rantai tunnel → proxy → EraPay **belum dilakukan**; allowlist IP dan batas per IP jangan diandalkan sebelum itu.
- **Fase 3:** `ERAPAY_API_RATE_PER_KEY_MIN` / `_PER_IP_MIN` (memori per proses, tidak bergantung Redis). IP terakhir key dicatat; IP baru masuk `audit_logs` (`api_key.new_ip`). Notifikasi email ke owner/admin **belum ada** (hanya audit).
- **Fase 4:** migrasi `0066`, header `X-Api-*`, nonce di Redis (SETNX, TTL 10 menit, dipesan setelah tanda tangan valid), Redis mati → `503 HMAC_UNAVAILABLE`. Rotasi key membawa tipe, allowlist, dan secret HMAC ke key baru.
- **Tenant:** dashboard → Integrasi → API Keys → Keamanan (allowlist, mode, secret). API: `PUT /v1/api-keys/{id}/ip-allowlist`, `PUT .../hmac-mode`, `POST .../hmac-secret`.
- **Platform:** `POST /v1/platform/api-keys/{id}/type-request` lalu `.../type-approve` oleh admin LAIN. Tidak ada UI panel untuk ini.
- Perilaku `ecosystem`: melonggarkan `hmac_required` hanya di pintu internal; di pintu publik ia memakai mode key biasa, jadi membalik tipe tidak pernah melonggarkan apa pun.

### Di luar jangkauan
Penyerang yang menguasai server EraPay (env, kode, DB sekaligus) menembus semua pengaman aplikasi, termasuk HMAC. Itu ditangani lewat keamanan host (akses SSH, pemisahan akun OS/DB antara ARUS dan EraPay), bukan dokumen ini.

### Uji yang wajib (AGENTS.md: idempotency + concurrency)
- Key sama + body sama lewat HMAC → hasil pertama; nonce sama dipakai dua request bersamaan → tepat satu lolos.
- Key lama (`bearer`) tetap diterima setelah fitur dideploy dengan semua mode bawaan.
- Selisih jam ±5 menit ditolak dengan pesan selisih; epoch UTC identik untuk klien WIB dan WITA.
- Redis mati: request `hmac_*` ditolak, request `bearer` tetap berjalan.

### Pertanyaan terbuka
- Alamat yang dipakai ARUS memanggil EraPay sekarang (domain publik atau lokal), dan apakah benar satu mesin.
- Isi `X-Forwarded-For` di rantai tunnel → proxy → EraPay (Fase 2).
- Apakah `/v1/payments` dan `/v1/integrations/arus/*` sudah punya batas laju (pencarian awal tidak menemukannya di luar auth/onboarding/KYC).
- Kode `lib/` ARUS Mobile belum dibaca; diasumsikan hanya memanggil backend ARUS.

### Format error (RFC 9457)
Semua error `writeError` berupa `application/problem+json` (`type` = `urn:erapay:error:<CODE>`, `title`, `status`, `detail`, `instance`, plus `code`, `request_id`, `retryable`). Objek `error` lama tetap dikirim untuk ARUS, Listener, dan dashboard; hapus setelah ketiganya membaca level atas. 429/503 membawa `Retry-After`, 201 pembayaran membawa `Location`.
