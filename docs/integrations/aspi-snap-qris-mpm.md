# ASPI SNAP: QR MPM (standar acuan)

Sumber: SNAP Developer Site ASPI, `https://apidevportal.aspi-indonesia.or.id/api-services/transfer-kredit/mpm#/` (tab Overview, Guides, Code Snippets, Response Code, dan 2 sequence diagram; dibaca 2 Des 2026). Tab "Aplikasi Pengujian" butuh akun; isinya di bagian Aplikasi Pengujian di bawah.

Ini **standar**, bukan adapter. Tiap PJP (DANA, BRI, DOKU) memakai path dan service code SNAP ini dengan variasinya sendiri (prefix path, sufiks `.htm`, versi `v1.1`, service code berbeda). Dokumen gateway (`dana.md`, `bri.md`, `doku.md`) tetap yang berlaku untuk masing-masing; dokumen ini dipakai untuk membandingkan dan untuk uji ASPI (developer site test).

## Peran

Dari sequence diagram, aktornya: Konsumen, PJP PIAS (aplikasi issuer pembayar), PJP AIS (penyimpan dana pembayar), PJP (GPN), PJP PIAS Acquirer, Aggregator Non-PJP, dan Non-PJP Pengguna Layanan (merchant).

EraPay = **Aggregator Non-PJP** di depan acquirer. Yang relevan untuk EraPay hanya:

| API | Arah | Service code |
|---|---|---|
| Generate QR MPM | EraPay → acquirer | 47 |
| Query Payment | EraPay → acquirer | 51 |
| Payment Notification | acquirer → EraPay | 52 |
| Cancel Payment | EraPay → acquirer | 77 |
| Refund Payment | EraPay → acquirer | 78 |

Decode QR (48), Apply OTT (49), dan Payment Host to Host (50) adalah sisi issuer (PJP PIAS ↔ PJP AIS saat konsumen memindai). EraPay tidak memanggilnya.

## Alur (ringkas dari diagram)

1. Binding (sekali): konsumen menautkan akun PJP AIS ke aplikasi PJP PIAS, menghasilkan access token konsumen.
2. Generate QR: merchant minta QR ke aggregator → aggregator membuat order → **Generate QR (47)** ke acquirer → QRIS ditampilkan ke konsumen.
3. Payment: konsumen memindai di aplikasi PJP PIAS → Decode (48) ke PJP AIS. Dua mode:
   - **Redirect**: PJP AIS mengembalikan `redirectUrl`, PIAS minta OTT (49) lalu membuka halaman PJP AIS; konsumen memilih sumber dana di sana.
   - **Host to Host**: PIAS menampilkan halaman bayar sendiri lalu memanggil Payment (50); status dipantau dengan Query (51) berkala di latar belakang.
   - QR statis: konsumen mengisi nominal sendiri.
4. PJP AIS mendebit dana → kredit lewat GPN → acquirer mengkredit akun merchant → **Payment Notification (52)** ke aggregator → aggregator menandai order lunas dan memberi tahu merchant.

## Endpoint

Semua `POST`, versi `1.0`, path `.../{version}/qr/<nama>` (prefix `...` ditentukan tiap PJP).

| SC | Nama | Path |
|---|---|---|
| 47 | Generate QR MPM | `/v1.0/qr/qr-mpm-generate` |
| 48 | Decode QR MPM | `/v1.0/qr/qr-mpm-decode` |
| 49 | Payment Redirect (Apply OTT) | `/v1.0/qr/apply-ott` |
| 50 | Payment Host to Host | `/v1.0/qr/qr-mpm-payment` |
| 51 | Query Payment | `/v1.0/qr/qr-mpm-query` |
| 52 | Payment Notification | `/v1.0/qr/qr-mpm-notify` |
| 77 | Cancel Payment | `/v1.0/qr/qr-mpm-cancel` |
| 78 | Refund Payment | `/v1.0/qr/qr-mpm-refund` |

Header di contoh: `Content-type: application/json`, `Authorization: Bearer <token B2B>`, `Authorization-Customer: Bearer <token B2B2C>` (hanya API yang butuh token konsumen), `X-TIMESTAMP` (ISO 8601 dengan offset, mis. `2020-12-23T08:27:11+07:00`), `X-SIGNATURE`, `ORIGIN`, `X-PARTNER-ID`, `X-EXTERNAL-ID`, `X-IP-ADDRESS`, `X-DEVICE-ID`, `X-LATITUDE`, `X-LONGITUDE`, `CHANNEL-ID`. Respons membawa `X-TIMESTAMP`. Cara tanda tangan tidak dijelaskan di halaman ini (ikuti spesifikasi PJP masing-masing).

## Format umum

- **Uang**: objek `{value, currency}`; `value` string dengan 2 desimal (`"10000.00"`), panjang 16,2; `currency` ISO 4217. EraPay menyimpan integer rupiah, konversi hanya di adapter.
- `M` = wajib, `O` = opsional, `C` = kondisional.
- `additionalInfo` (objek, O) ada di semua request dan respons untuk field di luar SNAP.
- Waktu: ISO 8601, maks 25 karakter.

## Parameter

### 47 Generate QR MPM

Request: `partnerReferenceNo` (O, 64; id transaksi di sisi kita), `amount` (O; nominal bersih), `feeAmount` (O), `merchantId` (O, 64), `subMerchantId` (O, 32), `storeId` (O, 64), `terminalId` (O, 16), `validityPeriod` (O, 25; batas berlaku QR).

Respons: `responseCode`, `responseMessage`, `referenceNo` (O, 64; id di sisi PJP, wajib bila sukses), `partnerReferenceNo`, `qrContent` (C, 512; string QR — bila kosong, `qrUrl` atau `qrImage` wajib diisi), `qrUrl` (O, 256), `qrImage` (O, base64 tanpa batas), `redirectUrl` (O, 512), `merchantName` (O, 25), `storeId`, `terminalId`. Sukses: `2004700`.

### 48 Decode QR MPM (sisi issuer)

Request: `partnerReferenceNo` (O), `qrContent` (M, 512), `amount` (O), `merchantId`, `subMerchantId`, `scanTime` (M, ISO 8601).
Respons: `referenceNo` (C, wajib bila redirect), `redirectUrl` (C, wajib bila H2H), `merchantName`/`merchantCategory`/`merchantLocation` (C, wajib bila H2H), `merchantInfos[]` (M: `merchantPAN` 19, `acquirerName` 50), `transactionAmount`, `feeAmount`. Sukses `2004800`.

### 49 Apply OTT (sisi issuer)

Request: `userResources` (M, array string, mis. `["OTT"]`). Respons: `userResources[]{resourceType, value}`. Sukses `2004900`.

### 50 Payment Host to Host (sisi issuer)

Request: `partnerReferenceNo` (M), `merchantId`, `subMerchantId`, `amount`, `feeAmount`, `otp` (O, 8), `verificationId` (O, 32).
Respons: `referenceNo` (C), `partnerReferenceNo`, `transactionDate`, `amount`, `feeAmount`, `verificationId`. Sukses `2005000`.

### 51 Query Payment

Request: `originalReferenceNo` (O), `originalPartnerReferenceNo` (O), `originalExternalId` (O, 32; `X-EXTERNAL-ID` request asal), `serviceCode` (M, 2; service code transaksi asal, mis. `"47"`), `merchantId`, `subMerchantId`, `externalStoreId` (O, 64).

Respons: `originalReferenceNo` (C), `originalPartnerReferenceNo`, `originalExternalId`, `serviceCode` (M), `latestTransactionStatus` (M), `transactionStatusDesc` (O, 50), `paidTime` (C, wajib bila sukses), `amount`, `feeAmount`, `terminalId`. Sukses `2005100`.

### 52 Payment Notification (masuk ke EraPay)

Request: `originalReferenceNo` (M), `originalPartnerReferenceNo` (O), `latestTransactionStatus` (M), `transactionStatusDesc`, `customerNumber` (O, 64), `accountType` (O, 25), `destinationNumber` (O, 25), `destinationAccountName` (O, 25), `amount` (O), `sessionId` (O, 25), `bankCode` (O, 11), `externalStoreId` (O).
Respons yang kita kirim: `responseCode`, `responseMessage`, `additionalInfo`. Sukses `2005200`.

### 77 Cancel Payment

Request: `originalPartnerReferenceNo` (O), `originalReferenceNo` (O), `originalExternalId` (O), `merchantId` (**M**), `subMerchantId`, `externalStoreId`, `reason` (**M**, 256), `amount` (O).
Respons: `originalPartnerReferenceNo`, `originalReferenceNo` (C), `originalExternalId`, `cancelTime` (C, wajib bila batal sukses), `transactionDate`. Sukses `2007700`.

### 78 Refund Payment

Request: `merchantId`, `subMerchantId`, `externalStoreId`, `originalPartnerReferenceNo` (**M**), `originalReferenceNo` (O), `originalExternalId` (O), `partnerRefundNo` (**M**, 64; kunci idempotensi refund dari sisi kita), `refundAmount` (O), `reason` (O, 256).
Respons: `refundNo` (M), `partnerRefundNo`, `refundAmount`, `refundTime` (M), plus `original*`. Sukses `2007800`.

## Status transaksi (`latestTransactionStatus`)

| Kode | Arti | Peta EraPay yang diusulkan |
|---|---|---|
| `00` | Success | paid |
| `01` | Initiated | pending |
| `02` | Paying | pending |
| `03` | Pending | pending |
| `04` | Refunded | refunded (jangan mundurkan status) |
| `05` | Canceled | canceled/expired |
| `06` | Failed | failed |
| `07` | Not found | tidak pasti; jangan anggap gagal sebelum TTL lewat |

## Response code

Format `responseCode` = HTTP status (3) + service code (2) + case code (2). Contoh: `4044701` = Transaction Not Found pada Generate.

| HTTP | Case | Pesan | Catatan untuk EraPay |
|---|---|---|---|
| 200 | 00 | Successful | sukses |
| 202 | 00 | Request In Progress | tidak pasti → Query |
| 400 | 00 / 01 / 02 | Bad Request / Invalid Field Format / Invalid Mandatory Field | ditolak, bug di sisi kita |
| 401 | 00–04 | Unauthorized / Invalid Token (B2B) / Invalid Customer Token / Token Not Found (B2B) / Customer Token Not Found | ambil token baru, ulangi sekali |
| 403 | 00 | Transaction Expired | |
| 403 | 01 / 06 | Feature Not Allowed / Not Allowed At This Time (cut off) | |
| 403 | 02, 04, 17, 20, 23 | Limit (nominal, frekuensi, token, merchant, akun) | |
| 403 | 03, 05, 07–09, 14–16, 18, 19 | Fraud, Do Not Honor, kartu diblokir/kedaluwarsa, dorman, dana kurang, tidak diizinkan, suspend, tidak aktif, merchant blacklist | |
| 403 | 10–13, 21, 22 | Token limit dan OTP | sisi issuer |
| 404 | 00 | Invalid Transaction Status | |
| 404 | 01 | Transaction Not Found | |
| 404 | 02, 03, 09 | Invalid Routing / Bank Not Supported / No Issuer | |
| 404 | 04 | Transaction Cancelled | |
| 404 | 08 | Invalid Merchant | |
| 404 | 13 | Invalid Amount | |
| 404 | 14 | Paid Bill | |
| 404 | 16, 17 | Partner Not Found / Invalid Terminal | |
| 404 | 18 | Inconsistent Request | `partnerReferenceNo` sama, isi beda. Untuk QR MPM tidak ada aturan khusus di tabel (yang disebut hanya transfer kredit, VA, transfer debit); perlakukan sebagai ditolak. |
| 404 | 05–07, 10–12, 15, 19 | Card registration, OTP, journey, VA/bill | tidak relevan untuk MPM |
| 405 | 00 / 01 | Function Not Supported / Operation Not Allowed (cancel/refund tidak boleh saat ini) | |
| 409 | 00 / 01 | Conflict / Duplicate partnerReferenceNo (sudah sukses sebelumnya) | `01`: anggap transaksi asal, Query untuk konfirmasi |
| 429 | 00 | Too Many Requests | backoff |
| 500 | 00 / 01 / 02 | General / Internal / External Server Error | tidak pasti → Query, jangan buat ulang dengan id baru |
| 504 | 00 | Timeout | tidak pasti → Query |

## Beda dengan PJP yang sudah didokumentasikan

- **DANA** (`dana.md`): path pakai sufiks `.htm` (`/v1.0/qr/qr-mpm-generate.htm`). Sheet UAT DANA memakai service code Query `55`, Notify `56`, Cancel `57`, Refund `58`, bukan `51`/`52`/`77`/`78` seperti standar ASPI ini. Ikuti DANA untuk adapter DANA.
- **BRI** (`bri.md`): prefix `/snap`, versi `v1.1` (`/snap/v1.1/qr/qr-mpm-generate`).
- **DOKU** (`doku.md`): go-live KD SNAP butuh developer site test via portal ASPI; tab "Aplikasi Pengujian" di portal ini kemungkinan tempatnya (kriteria lulus belum diverifikasi).

## Aplikasi Pengujian (sandbox ASPI, dibaca 2 Des 2026 dengan akun EraPay)

Diminta **DANA** sebagai langkah setelah UAT QRIS MPM sandbox DANA (2 Des 2026). Sandbox ini milik ASPI dan memakai path serta service code **standar** (47/51/52/77/78, tanpa `.htm`), bukan varian DANA (55–58). Hasil uji DANA sendiri ada di `dana.md` dan `dana-uat-qris-mpm-testcases.md`.

- Akun portal: aplikasi uji **EraPay** sudah `active`, berlaku sampai 18 Mei 2027 (menu Request Aplikasi Pengujian, ada tombol Request Extend). Client Id, Client Secret, Public Key, dan Private Key tampil di halaman itu. **Jangan salin ke repo**; kalau dipakai, simpan sebagai env.
- Bentuknya Swagger "Try it out" ke host sandbox `https://apidevportal.aspi-indonesia.or.id:44310`, path `/api/v1.0/qr/<nama>` (8 API MPM di atas). Nilai sandbox: `merchantId` = `merch00001`.
- Header transaksi: `X-PARTNER-ID` = Client Id; `Authorization` = Bearer token B2B; `X-TIMESTAMP`, `X-SIGNATURE`, `X-EXTERNAL-ID`, `CHANNEL-ID` wajib.
- Token dan tanda tangan (API Services → Keamanan → Aplikasi Pengujian):
  1. `POST /api/v1.0/utilities/signature-auth` (header `X-TIMESTAMP`, `X-CLIENT-KEY` = Client Id, `Private_Key`) → signature untuk minta token.
  2. `POST /api/v1.0/access-token/b2b` body `{"grantType":"client_credentials"}` (header `X-CLIENT-KEY`, `X-TIMESTAMP`, `X-SIGNATURE` dari langkah 1) → access token.
  3. `POST /api/v1.0/utilities/signature-service` (header `X-TIMESTAMP`, `X-CLIENT-SECRET`, `HttpMethod`, `EndpoinUrl`, `AccessToken`, body = body transaksi) → `X-SIGNATURE` untuk API transaksi.
  4. Token B2B2C (`/api/v1.0/access-token/b2b2c`) hanya untuk use case konsumen; nilai sandbox `authCode` = `a6975f82-d00a-4ddc-9633-087fefb6275e`.
- **Client Simulator** (menu akun): portal mengirim request ke URI yang kita isi (header SNAP lengkap). Dipakai untuk menguji endpoint yang *kita* layani, mis. Payment Notification (52). Riwayatnya di Client Simulator Activity; riwayat Try it out di Aktivitas Aplikasi Pengujian.

### Hasil uji (2 Des 2026, 16.47 WIB)

Runner `TestASPI` (`services/api/internal/gateway/dana/aspi_uat_test.go`, kunci `ASPI_*` dari `.env`): **16/16 lulus**. Token B2B `2007300`. Positif: 47–52, 77, 78 semua `200xx00`. Negatif (X-SIGNATURE dirusak): semua `401xx00` "Unauthorized. Invalid Signature". Sandbox ini mock: respons tidak konsisten antar API (mis. Query menjawab nominal 50000.00 untuk QR 1000.00), jadi yang diuji hanya format, header, dan tanda tangan. Semua panggilan tercatat di Aktivitas Aplikasi Pengujian (halaman View lambat, kadang tampil kosong; muat ulang). Lampiran untuk DANA: `lampiran/aspi-qris-mpm-erapay-20261202.pdf`, berisi rincian per test case plus screenshot View portal apa adanya (keputusan Seira: tanpa blur; token sandbox sudah kedaluwarsa, signature sekali pakai, client id ikut terlihat).

## Belum diketahui

- Apa yang DANA minta sebagai bukti uji portal ASPI (cukup riwayat di Aktivitas Aplikasi Pengujian, screenshot, atau laporan) dan API mana yang wajib.
- Endpoint notifikasi bergaya ASPI di EraPay untuk Client Simulator: belum ada; notify saat ini per gateway (DANA/DOKU/BRI).
