# DANA (calon adapter `dana`), QRIS Acquirer MPM

Sumber: dokumentasi resmi DANA Merchant Portal (`https://dashboard.dana.id/api-docs-v2/llms/...`, disalin Seira dan dibaca 20 Nov 2026): `guide/authentication/authentication-asymmetric`, `api/overview`, `api/qris-acquirer/{overview,generate-qris,finish-notify}`, `.../optional-api/{query-payment,cancel-order,refund-order}`, `guide/settlement-file/payment-services`. Kode: `services/api/internal/gateway/dana` (signing, create QRIS, inquiry, uji koneksi, verifikasi Finish Notify; tes dengan server palsu dan key RSA buatan sendiri). **Belum diuji ke sandbox DANA.** Terdaftar di `cmd/api/gateways.go` (hanya bila kredensial disimpan di panel, tanpa fallback env), `gwcred` (form kredensial), `routing`, `onboarding`, akun clearing `cash_dana_clearing` (migrasi `0056`) dan label panel. Tanpa kredensial di panel adapter tidak ada, jadi efektif OFF. Belum untuk uang nyata. Gate aktivasi: `docs/prd/gateway-new.md`.

SDK resmi: `https://github.com/dana-id/dana-go` (v2, dibaca 20 Nov 2026). SDK itu mencakup Gapura, Widget, Disbursement, dan Merchant Management, **tidak** QRIS Acquirer; endpoint QRIS di bawah hanya bersumber dari dokumentasi, belum ada contoh kode resmi. Dari SDK dipastikan: `CHANNEL-ID`, public key sandbox, cara verifikasi webhook, dan header debug sandbox. DANA juga meminta menjalankan skrip UAT resmi (`https://github.com/dana-id/uat-script`) sebelum integrasi; belum dijalankan.

Lingkup: hanya **QRIS MPM** (EraPay menampilkan QR, pembeli memindai). Tidak dibaca dan tidak dicakup: QRIS CPM, Gapura, DANA Widget, Disbursement, Merchant Management.

Item bertanda **BELUM JELAS** tidak ada atau bertentangan di dokumentasi. Jangan ditebak di kode; uji di sandbox atau tanyakan ke DANA (Discord developer, tertaut di docs mereka).

## Kredensial

Per environment, dari dasbor DANA (sandbox: `https://dashboard.dana.id/sandbox/`).

| Kunci | Isi |
|---|---|
| `merchant_id` | `merchantId` di body |
| `client_id` | Header `X-PARTNER-ID` (juga disebut clientId) |
| `private_key` | RSA-2048 (PKCS#8 atau PKCS#1), PEM atau base64 polos seperti disalin dari dasbor DANA. Secret. Penanda tangan request. |
| `store_id` | `storeId` di Generate QRIS (**wajib**). Dari mana nilainya: **BELUM JELAS** (kemungkinan externalShopId dari Create Shop). |
| `sub_merchant_id` | Opsional, harus terdaftar lewat Create Division. |
| `channel_id` | Header `CHANNEL-ID`, maks 5 karakter. **Opsional, bawaan `95221`**: SDK resmi DANA mengirim nilai tetap itu di semua request. |
| `dana_public_key` | Memverifikasi webhook. Key di docs (`authentication-asymmetric`) terkonfirmasi sebagai **key sandbox** (konstanta `sandboxWebhookPublicKey` di SDK). Key produksi diminta ke tim DANA. Bukan Public Key di dasbor kredensial (itu pasangan private key Anda). |
| `callback_url` | Alamat Finish Notify, didaftarkan di dasbor developer. Host API, bukan host web. |

`Client Secret` dikeluarkan DANA tapi jalur asymmetric tidak memakainya. Jangan taruh nilai asli di repo, docs, atau `.env` yang di-commit.

## Host

| Environment | Base URL |
|---|---|
| Sandbox | `https://api.sandbox.dana.id` |
| Produksi | `https://api.saas.dana.id` |

Host mengikuti environment. `api/overview` menyebut body "form-encoded", tetapi semua endpoint QRIS menyatakan `application/json`. Ikuti halaman endpoint.

## Tanda tangan keluar (X-SIGNATURE)

Tanpa access token untuk API transaksional.

```
stringToSign = METHOD + ":" + relativePath + ":" + lowercase(hex(sha256(minify(body)))) + ":" + X-TIMESTAMP
X-SIGNATURE  = base64(RSA-SHA256-PKCS1v15(privateKey, stringToSign))
```

- `X-TIMESTAMP`: `YYYY-MM-DDTHH:mm:ss+07:00`, WIB.
- Body harus persis byte yang dihash: minify (tanpa spasi), lalu kirim byte yang sama.
- Header lain: `Content-Type: application/json`, `X-PARTNER-ID`, `X-EXTERNAL-ID` (unik per hari, maks 36), `CHANNEL-ID`, `ORIGIN` (opsional).
- Timeout yang diharapkan DANA: 8 detik.
- SDK resmi memakai path saja (tanpa query) dan SHA-256 atas body persis yang dikirim. Adapter menandatangani byte yang sama dengan yang dikirim (JSON tanpa spasi, urutan field mengikuti struct/map terurut, tanpa escape HTML).
- Di **sandbox** adapter mengirim `X-Debug-Mode: true` (seperti SDK untuk Gapura): kegagalan membawa alasan di `additionalInfo.debugMessage`, yang ditampilkan ke operator (disaring). Belum dikonfirmasi bahwa QRIS mendukungnya; header ini tidak pernah dikirim ke produksi.

## Panggilan keluar

| Panggilan | Path | SNAP code |
|---|---|---|
| Generate QRIS | `POST /v1.0/qr/qr-mpm-generate.htm` | 47 |
| Query Payment | `POST /rest/v1.1/debit/status` | 55 (body `serviceCode: "47"`) |
| Cancel Order | `POST /v1.0/debit/cancel.htm` | 57 |
| Refund Order | `POST /v1.0/debit/refund.htm` | 58 |

**Consult Pay (Gapura Custom Checkout).** `POST /v1.0/payment-gateway/consult-pay.htm` (SNAP code 00, sumber: halaman docs DANA, disimpan Seira 21 Nov 2026). Hanya-baca: mengembalikan daftar `paymentInfos[]{payMethod,payOption,promoInfos}` yang tersedia untuk `merchantId`+`amount` (+`externalStoreId`, wajib bila QRIS/toko). Tanda tangan dan header sama dengan Generate QRIS. Sukses `2000000`; semua 4xx dan `5000000` = gagal. Kode: `Adapter.ConsultPay` (`consult.go`), **di luar** `gateway.Adapter` dan belum dipanggil domain, karena langkah berikutnya (Gapura Create Order) belum ditulis. `promoInfos` diabaikan. Belum diuji ke sandbox.

**Jalur Gapura khusus QRIS (`mode = gapura`).** Pilihan platform di kredensial DANA: `core` (bawaan, Generate QRIS di atas) atau `gapura`. Sumber: halaman docs Gapura (Create Order, Query Payment, Finish Notify; disimpan Seira 21 Nov 2026). Create Order `POST /payment-gateway/v1.0/debit/payment-host-to-host.htm` (SNAP 54) dengan `payOptionDetails[{payMethod:"NETWORK_PAY", payOption:"NETWORK_PAY_PG_QRIS", transAmount}]`, `scenario:"API"` (UI milik EraPay, tanpa redirect), `externalStoreId` (= `store_id`), `validUpTo` (sandbox maks 30 menit), `urlParams` NOTIFICATION dan PAY_RETURN (wajib, diisi dari kredensial `callback_url` dan `return_url`), `additionalInfo.mcc` (kredensial `mcc`). Sukses `2005400`. QR diambil dari `additionalInfo.paymentCode`. Query Payment `POST /payment-gateway/v1.0/debit/status.htm` dengan `serviceCode "54"`, bentuk respons dan kode sama dengan jalur core. Finish Notify sama (`/v1.0/debit/notify`, status `00`/`05`), jadi verifikasi webhook dipakai ulang. Kode: `gapura.go`. Idempotensi: kunci `merchantId + partnerReferenceNo`, `4045418` bila tidak konsisten (ditolak); `partnerReferenceNo` memakai `shortRef` 25 karakter.

**BELUM JELAS (Gapura):** apakah `paymentCode` untuk QRIS adalah string EMVCo penuh. Adapter hanya menampilkannya bila berawalan `000201`, selain itu hasil create dianggap ambigu (tidak ada QR yang ditampilkan). Docs Create Order menyebut `4295400` = pending, adapter memperlakukan 429 sebagai ditolak-boleh-ulang seperti jalur core. Belum diuji ke sandbox. Cancel/Refund Gapura belum dibaca dan tidak diiklankan.

**Generate QRIS.** Body wajib: `merchantId`, `storeId`, `partnerReferenceNo`, `amount{value,currency}`, `additionalInfo.envInfo{sourcePlatform="IPG", orderTerminalType, terminalType}` (kedua terakhir salah satu `APP|WEB|WAP|SYSTEM`; server-ke-server memakai `SYSTEM`). Opsional: `validityPeriod` (waktu kedaluwarsa absolut WIB, **bukan** durasi), `feeAmount`, `terminalId`, `subMerchantId`. Respons sukses: `responseCode "2004700"`, `qrContent` (string EMVCo MPM, maks 512), `referenceNo` (id di DANA, opsional), `qrUrl`, `qrImage` (opsional, mungkin kosong).

**Dua jebakan uang dan id:**
1. `amount.value` = string rupiah dengan 2 desimal, mis. `"10000.00"`. EraPay menyimpan rupiah utuh (integer, seperti adapter lain). Adapter mengirim `<rupiah>.00` dan hanya menerima `10000` atau `10000.00`; pecahan sungguhan ditolak, tidak dibulatkan, tanpa float. Laporan settlement memakai **sen** (`TXN_AMOUNT` Long), beda satuan.
2. `partnerReferenceNo` **maks 25 karakter untuk QRIS**. UUID payment EraPay (36) tidak muat. Keputusan: 128 bit UUID ditulis base36 selalu tepat 25 karakter (36^25 > 2^128), huruf kecil, diisi nol di depan. Bisa dibalik (`dana.LongRef`), jadi tanpa tabel pemetaan, dan webhook langsung kembali ke payment id. Hanya payment id berupa UUID kanonik huruf kecil yang diterima; selain itu ditolak sebelum memanggil DANA. **BELUM JELAS**: apakah DANA menerima huruf di `partnerReferenceNo`.

**Idempotensi.** Retry timeout/respons aneh memakai `partnerReferenceNo` yang sama. Parameter berbeda dengan referensi sama dijawab `4044718 Inconsistent Request`. Create ulang dengan referensi sama dan parameter sama: sandbox menjawab `2004700` lagi (teramati 2 Des 2026 lewat runner UAT). Apakah `qrContent`-nya sama belum dibandingkan.

## Kode respons

Format `HTTP-status(3) + service(2) + case(2)`, mis. `2004700`. Pemetaan ke tindakan, dari tabel DANA:

Generate: `2004700` sukses; `4004700/01/02`, `4014700`, `4034702` (limit), `4034705`, `4034715`, `4044708` (merchant tak valid), `4044718` → gagal; `4294700` → gagal, coba lagi berkala; `5004700` → gagal; **`5004701` → pending** (create tidak pasti, selesaikan dengan Query, jangan buat ulang dengan id baru); timeout → ulang maks 3x lalu gagal. Awalan respons `202`/`5xx` atau field kosong → gagal.

Catatan: untuk Generate, DANA menyuruh menandai **timeout 3x sebagai gagal**, sedangkan untuk uang lebih aman memastikan dulu dengan Query (404/`4045501`/status `07` → baru gagal). Ikuti kebijakan EraPay `gateway.IsAmbiguous` (tidak ada failover setelah create ambigu).

Query: `2005500` sukses (lihat status); `4045501` tidak ditemukan; `4295500`, `5005501`, timeout → pending; `400550x`, `4015500`, `5005500` → query gagal, payment tetap pending.

Cancel: `2005700`; `2025700` Request In Progress (pending, kirim ulang payload sama); `4035700` Transaction Expired (tidak bisa dibatalkan); `4045700` status tidak valid; `4045701` tidak ditemukan; `4035714` saldo merchant kurang.

Refund: `2005800`; `2025800` pending; `4035802` melebihi limit; `4035814` saldo kurang; `4045800` status tidak valid; `4045813` amount tidak cocok; `4045818` Inconsistent Request (pending, selidiki).

## Status

Query Payment `latestTransactionStatus`:

| Kode | Arti DANA | Pemetaan adapter |
|---|---|---|
| `00` | Sukses, final, sudah dibayar | succeeded |
| `01` | Initiated, belum dibayar | pending |
| `02` | Paying, belum final, **pembayaran sukses** | pending (lihat catatan) |
| `05` | Cancelled / order ditutup (Finish Notify: "closed because it is expired") | expired |
| `07` | Tidak ditemukan | failed |

Docs DANA menyuruh `02` dianggap sukses. Karena belum final, usulan EraPay: tetap pending sampai `00` atau Finish Notify; **BELUM JELAS** apakah `02` bisa berbalik. Putuskan setelah uji sandbox.

`additionalInfo.statusDetail.acquirementStatus`: `INIT`, `SUCCESS`, `CLOSED`, `PAYING`, `MERCHANT_ACCEPT`, `CANCELLED`. Dipakai hanya sebagai info tambahan.

Hanya `01`/`00` yang jelas teramati dari contoh docs; belum satu pun teramati di sandbox.

## Callback masuk (Finish Notify)

`POST /v1.0/debit/notify` ke `callback_url`. Header sama seperti request biasa (`X-SIGNATURE`, `X-TIMESTAMP`, `X-PARTNER-ID`, `X-EXTERNAL-ID`, `CHANNEL-ID`).

- Body penting: `originalPartnerReferenceNo`, `originalReferenceNo`, `merchantId`, `amount{value,currency}`, `latestTransactionStatus` (**hanya `00` sukses atau `05` ditutup/kedaluwarsa**), `createdTime`, `finishedTime`, `additionalInfo.paymentInfo{paidTime, payOptionInfos[]{payMethod,payOption,payAmount,chargeAmount}}`, `additionalInfo.extendInfo.closedReason` (bila ditutup).
- Verifikasi: string `POST:<path>:lowercase(hex(sha256(body))):X-TIMESTAMP`, diverifikasi dengan **public key DANA** (kebalikan dari signing keluar). Gagal berarti tolak. Menurut SDK resmi, `<path>` adalah path request yang DANA kirim (URL yang didaftarkan), dan body yang di-hash bisa **byte persis yang diterima** atau versi tanpa spasi; adapter mencoba keduanya, dan juga `/v1.0/debit/notify`. Perbaikan artefak proxy milik SDK (escape kutip, spasi di nama key) tidak ditiru.
- **BELUM JELAS**: toleransi `X-TIMESTAMP` untuk anti-replay (tidak ada di docs maupun SDK). Tanpa jendela replay, keamanan bertumpu pada konfirmasi inquiry. Cocokkan dengan satu callback sandbox nyata sebelum go-live.
- Callback tidak boleh mengubah status sendirian: cocokkan dengan Query Payment dulu (pola sama dengan IDS dan finpay).
- Balasan: JSON `{"responseCode":"2005600","responseMessage":"Successful"}` (handler webhook memakainya lewat `gateway.WebhookAcker`; gateway lain tetap menerima `{"status":"ok"}`). Signature salah dijawab 400 dengan body umum EraPay, bukan format DANA. Jawab `5005601` bila gagal diproses; DANA mengulang berkala sampai **7 hari**, maka handler harus idempoten dan menangani urutan terbalik atau duplikat.
- `payOption` mencakup `NETWORK_PAY_PG_QRIS` dan dompet lain (acquirer QRIS menerima e-wallet lain), jadi `payMethod` bukan hanya DANA.

## Cancel dan Refund

- Cancel memakai `originalPartnerReferenceNo` dan `merchantId` wajib, `amount` opsional. Docs menaruh Cancel **setelah pembayaran** pada alur MPM ("merchant error, void transaksi"). Cancel QR yang belum dibayar: sandbox menjawab `2005700` (runner UAT 18.19, 2 Des 2026). Apakah QR itu benar-benar tidak bisa dibayar lagi belum dicoba. Kode `4035700` menunjukkan ada batas waktu cancel. Jangan iklankan cancel sebelum diuji.
- Refund: `partnerRefundNo` wajib (kunci idempotensi refund), `refundAmount` (parsial didukung secara tersirat), `additionalInfo.asyncRefund` (`true`/`false`). Respons sukses memuat `refundNo`, `refundTime`. Refund mengurangi **saldo merchant di DANA** (`4035814` saldo kurang): model dana dan siapa yang menanggung: **BELUM JELAS**.
- Jangan tampil sebagai supported di UI sebelum flag ON dan terkonfirmasi.

## Settlement

File CSV harian, delimiter `;`, nama `MERCHANT_SETTLEMENT_<MID>_<UNIT>_<UNITNAME>_<YYYYMMDD>.csv`, cut-off 00:00, payout T+X (X >= 1, dipilih merchant), unit `MERCHANT`/`DIVISION`/`SHOP`. Kolom tabel: `SETTLEMENT_TXN_ID, TXN_ID, TXN_TYPE (ACQUIRING_ORDER|VOUCHER_DEDUCTION|CAPTURE|REFUND|CANCEL), ACQUIREMENT_ID (= referenceNo), MID, SETTLE_DATE, MERCHANT_NAME, TXN_AMOUNT (sen), TXN_CURRENCY, TXN_DATE, ORIGINAL_TXN_ID, ORIGINAL_TXN_DATE, MERCHANT_COMMISSION_EDIK, SERVICE_TAX_EDIK, WITHHOLDING_TAX_EDIK, MERCHANT_COMMISSION_ASR, SERVICE_TAX_ASR, WITHHOLDING_TAX_ASR`. Contoh CSV memuat kolom tambahan di luar tabel (`SETTLE_AMOUNT, MERCHANT_TRANS_ID, MERCHANT_REQUEST_ID, PAY_METHOD, ..., PRODUCT_TYPE` termasuk `MPM (Kode QR Penjual)`); `MERCHANT_TRANS_ID` kemungkinan = `partnerReferenceNo`.

**BELUM JELAS**: cara pengiriman file (SFTP, email, unduh), apakah dokumen ini berlaku untuk QRIS Acquirer (halaman "Related Solution" hanya menyebut Gapura dan Widget, tetapi overview QRIS menautkannya), arti dua set kolom fee `EDIK` vs `ASR`, dan model fee/MDR QRIS (tarif, siapa yang menanggung). Parser settlement harus terpisah (gate poin 5).

## Gate aktivasi (`gateway-new.md`)

| # | Syarat | Status |
|---|---|---|
| 3 | Docs ini | Ditulis; banyak BELUM JELAS |
| 4 | Contract test | Sebagian: success, failure, ambiguous/timeout, 5xx, signature salah/hilang/dirusak, webhook duplikat (dedup key), inquiry. Belum: webhook out-of-order terhadap domain (itu di lapisan webhook) dan uji ke sandbox nyata |
| 6 | Feature flag per gateway dan merchant, default OFF | Per gateway: OFF sampai kredensial disimpan di panel. Per merchant: lewat routing DEWA dan `merchant_gateway_accounts` (platform account, seperti finpay) |
| 1, 2, 5 | Pilot DOKU, kontrak dan due diligence DANA, fee/ledger/rekonsiliasi | Belum, wajib sebelum uang nyata |

## Yang harus dijawab sebelum kode (urut prioritas)

1. ~~Skema referensi pendek~~ dan ~~`CHANNEL-ID`~~ (selesai: base36 25 karakter; `95221`).
2. Asal `storeId`.
3. Tangkap callback sandbox nyata untuk mencocokkan verifikasi (path, byte body) dan melihat toleransi timestamp.
4. Perilaku create ulang dengan referensi sama, dan status `02`.
5. Pengiriman dan format settlement QRIS, model fee.
6. Jalankan skrip UAT resmi DANA (`dana-id/uat-script`) dengan kredensial sandbox.

## UAT: Skenario Functional Test QRIS MPM

Sumber: `Skenario Functional Test - QRIS MPM (New).xlsx` (template SNAP BI, diterima Seira 2 Des 2026). Template asli disimpan di `apps/web/src/lib/server/dana/skenario-qris-mpm.xlsx` dan bisa diunduh DEWA dari halaman UAT DANA (tombol "Unduh Excel dari DANA"); versi terisi bertanda tangan tidak disimpan di repo. Satu sheet `QRIS MPM`, 22 baris (18.1 s.d. 18.22). Kolom yang harus diisi per baris: `URL Request`, `Request`, `Response`, `Result`, `Signature (use JPG/PNG format)`, `Notes`. Header: "Nama Penyedia Layanan" (= DANA) dan "Nama Layanan API: API QR MPM". Kolom `Signature` = **tanda tangan penguji** (dikonfirmasi Seira, 2 Des 2026), bukan screenshot.

**Baris abu-abu di sheet tidak wajib** (kata Seira, 2 Des 2026): 18.1, 18.5, 18.8–18.14, 18.18, 18.20, 18.22. Yang wajib: 18.2–18.4, 18.6, 18.7, 18.15–18.17, 18.19, 18.21. Sheet terisi dibuat dari bukti runner (`Downloads/Skenario Functional Test - QRIS MPM (New) - EraPay terisi.xlsx` milik Seira, tidak di repo). Kolom E (URL), F (header + body request), G (HTTP + body respons), H (Sesuai/Tidak sesuai), J (catatan). Kolom I (Signature) diisi gambar tanda tangan Seira (kecil, ±360 px, kolom I lebar 24) dengan mode "Place in Cell" Excel (richData). openpyxl merusak gambar mode ini, jadi gambar disisipkan dengan mengedit XML langsung. File: `... - EraPay terisi + gambar.xlsx` (semua baris wajib ada tanda tangannya, 2 Des 2026; screenshot bukti tetap di `Downloads/Dana UAT`). Tersisa di baris wajib: bukti Finish Notify 18.17 (saat ini berisi bukti Query lunas).

Kode `xx` di baris "Any Service" = kode service SNAP: Generate `47`, Query `55`, Notify `56`, Cancel `57`, Refund `58`. Contoh: 18.2 untuk Generate = `4014700`.

| No | Service | Skenario | Diharapkan | Untuk EraPay | Status / cara memicu |
|---|---|---|---|---|---|
| 18.1 | Any | Access Token Invalid | `401xx01` | **BELUM JELAS** | Jalur asymmetric tanpa access token, jadi tidak bisa dipicu. Tanyakan DANA: diisi N/A atau wajib B2B token. |
| 18.2 | Any | Unauthorized Signature | `401xx00` | Ya | Kirim Generate dengan `X-SIGNATURE` dirusak. Adapter selalu menandatangani benar, perlu runner UAT. |
| 18.3 | Any | Missing Mandatory Field | `400xx02` | Ya | Generate tanpa `storeId`. Perlu runner. |
| 18.4 | Any | Invalid Field Format | `400xx01` | Ya | Mis. `amount.value` `"10000"` tanpa desimal atau `partnerReferenceNo` > 25. Perlu runner. |
| 18.5 | Any | Same X-EXTERNAL-ID | `409xx00` Conflict | Ya | Dua request di hari yang sama dengan `X-EXTERNAL-ID` sama. Adapter selalu acak, perlu runner. |
| 18.6 | Generate QR | Show QR Code | `2004700` | Ya | Sudah: `CreatePayment` (mode core), dicoba di sandbox (commit `7a52c0f`). |
| 18.7 | Generate QR | Invalid Merchant | `4044708` | Ya | `merchantId` salah. Adapter memetakan ke Rejected. Perlu runner atau kredensial salah sementara. |
| 18.8, 18.9 | Decode QR (48) | Parsing / Parsing Error | `2004800` / `4004800` | Usul N/A | Sisi issuer (aplikasi pembayar). EraPay acquirer MPM. Konfirmasi ke DANA. |
| 18.10, 18.11 | Payment Redirect (49) | Success / Exceed Limit | `2004900` / `4034902` | Usul N/A | Sama, sisi issuer. |
| 18.12 | Apply OTT (10) | Get Auth Code | `2001000` | Usul N/A | Sama, sisi issuer. |
| 18.13, 18.14 | Payment Host to Host (50) | Success / Exceed Limit | `2005000` / `4035002` | Usul N/A | Sama, sisi issuer. Bukan Gapura Create Order (itu SNAP 54). |
| 18.15 | Query Payment | Pending Transaction | `2005500` | Ya | `GetPayment` sudah. **Masalah**: sandbox menjawab `4045501` untuk QR yang belum dipindai (commit `afe7033`), jadi `2005500` + status `01` mungkin baru muncul setelah QR dipindai tapi belum dibayar. **BELUM JELAS**. |
| 18.16 | Query Payment | Transaction Not Found | `4045501` | Ya | Query `partnerReferenceNo` valid yang tidak pernah dibuat. `GetPayment` sudah menangani. |
| 18.17 | Payment Notify | Notify Success | kita balas `2005600` | Ya | Sudah: `VerifyWebhook` + `AckBody`. Butuh pembayaran sandbox nyata; cara membayar QR di sandbox (simulator/aplikasi DANA sandbox): **BELUM JELAS**. |
| 18.18 | Payment Notify | Notify Failed | kita balas `2005600` | Ya | Sudah: status `05` diverifikasi, diterapkan sebagai expired, dibalas `2005600`. Butuh QR sandbox yang kedaluwarsa. |
| 18.19 | Cancel Payment | Cancel Success | `2005700` | Ya | **Belum ada**: `CancelPayment` mengembalikan `ErrNotSupported`, path `/v1.0/debit/cancel.htm` belum ditulis. |
| 18.20 | Cancel Payment | Cancel In Progress | `2025700` | Ya | Belum ada. Cara memicu di sandbox: **BELUM JELAS**. |
| 18.21 | Refund Payment | Refund Success | `2005800` | Ya | **Belum ada** refund di adapter (`/v1.0/debit/refund.htm`). |
| 18.22 | Refund Payment | Refund In Progress | tertulis `2027800` | Ya | Kemungkinan salah ketik untuk `2025800` (docs DANA, service 58). Belum ada; cara memicu **BELUM JELAS**. |

**Celah di sisi endpoint Finish Notify kita**, bila DANA juga menguji baris "Any Service" terhadap callback EraPay (**BELUM JELAS** apakah diuji):
- Signature salah dijawab HTTP 400 dengan body umum EraPay (`httpapi/webhooks.go`), bukan `4015600` "Unauthorized. Signature".
- Body terverifikasi tapi field wajib hilang/format salah dijawab 200 + `2005600` ("authentic but unusable"), bukan `4005602`/`4005601`.
- `X-EXTERNAL-ID` ganda tidak dicek (dedup per referensi + status), dijawab `2005600`, bukan `4095600`.

**Keputusan (Seira, 2 Des 2026): UAT memakai jalur `core` di lingkungan lokal**, yang sudah terbukti jalan ke sandbox DANA (commit `7a52c0f`, `afe7033`, 1 Des). Kredensial DANA sandbox di DB lokal (`gateway_credentials`, v1, 1 Des) sudah `mode = core` dan berisi `merchant_id`, `client_id`, `store_id`, `private_key`. Tidak ada `dana_public_key`, `callback_url`, atau `mcc`.
- Dari lokal bisa diuji tanpa kendala: 18.2–18.7, 18.15, 18.16, 18.19–18.22 (semua panggilan keluar).
- 18.17/18.18 (Finish Notify) butuh callback yang bisa dijangkau DANA dan `dana_public_key` terisi. Lokal tidak bisa dijangkau tanpa tunnel. Di mode `core` URL notify yang berlaku adalah yang didaftarkan di dasbor DANA sandbox, dan nilainya **BELUM DICEK**.
- Kredensial sandbox di panel produksi (v3, 21 Nov) memakai jalur `gapura` dengan Callback URL `/webhooks/dana`. Menurut Seira konfigurasi itu sudah dicoba dan berhasil. Tidak diubah. Jalur gapura memakai Create Order (SNAP 54), jadi tidak dipakai untuk sheet QR MPM (47) ini.

### Skrip UAT resmi `dana-id/uat-script` (dibaca 2 Des 2026, commit terakhir 1 Sep 2026)

**Tidak mencakup QRIS Acquirer MPM** (Generate QRIS, SNAP 47). Modulnya hanya `payment_gateway` (Gapura: Create Order 54, Query, Cancel, Refund, Consult Pay), `widget`, dan `disbursement`. Progres dipantau di Merchant Portal → Mandatory API Testing. Mandatory Payment Gateway = 5 Create Order (Redirect, InvalidFieldFormat, InconsistentRequest, InvalidMandatoryField, Unauthorized) + 3 Finish Notify (Success, InternalServerError, Expired). Jadi untuk jalur `core`, sheet xlsx ini dikerjakan manual (runner sendiri). Skrip ini hanya berguna sebagai contoh cara memicu, dan berlaku langsung bila suatu saat jalur `gapura` yang diajukan.

Cara memicu yang dipakai skrip (endpoint Gapura). Untuk QRIS core **belum terbukti** sama, coba dulu:
- **Unauthorized** (18.2): kirim `X-SIGNATURE` tidak valid → `4015400 "Unauthorized. Invalid Signature"` (Query: `4015500`).
- **Missing Mandatory Field** (18.3): header `X-TIMESTAMP` kosong → `4005402 "Invalid Mandatory Field X-TIMESTAMP"`. Lebih mudah dari menghapus field body.
- **Invalid Field Format** (18.4): `amount.value` tanpa desimal (`"1500"`) → `4005401`.
- **Cancel In Progress** (18.20): `originalPartnerReferenceNo = "2025700"` (nilai ajaib) → `2025700`.
- **Refund In Progress** (18.22): `refundAmount 225800.00` → `2025800`. Ini memastikan `2027800` di sheet salah ketik.
- **Query pending** (18.15): skrip memakai order yang baru dibuat → `2005500` + `01`. Di Generate QRIS core, sandbox menjawab `4045501`, jadi tetap **BELUM JELAS**.
- **Finish Notify**: skrip membuat order dengan URL NOTIFICATION milik DANA (n8n), nominal ajaib `11011.00` (sukses) dan `11012.00` (internal server error), dan untuk expired `validUpTo` = sekarang + 2m15s. Pembayarannya disimulasikan lewat Sandbox Tools: `POST https://dashboard-sandbox.dana.id/merchant-portal-app/api/sandbox-tools/execute` dengan `{"urlEndpoint":"/v1.0/transfer-va/payment.htm","requestBody":{"virtualAccountNo":...}}`. Simulasi bayar **QRIS** lewat Sandbox Tools: **BELUM JELAS**. **Keputusan (Seira, 2 Des 2026):** pembayaran QR dilakukan manual oleh Seira. Runner cukup mencetak `qrContent` (string EMVCo) dan `partnerReferenceNo`, lalu menunggu (polling Query) sampai Seira membayar. Runner tidak perlu mengotomatiskan pembayaran.
- Tidak ada contoh untuk `X-EXTERNAL-ID` ganda (18.5) maupun Access Token Invalid (18.1).

Test case positif/negatif per API (format ASPI, untuk diserahkan ke Tim IT DANA): `dana-uat-qris-mpm-testcases.md`.

Langkah berikutnya dari DANA (2 Des 2026): uji QRIS MPM di portal ASPI (`apidevportal.aspi-indonesia.or.id`, Transfer Kredit → MPM → Aplikasi Pengujian). Akun dan aplikasi uji EraPay sudah aktif; alur token/signature dan isi portal ada di `aspi-snap-qris-mpm.md`.

### GUI UAT di panel platform

Panel platform → Gateway → kartu DANA → **Uji UAT QRIS MPM (sandbox)** (`/platform/gateways/dana-uat`, DEWA saja). Langkahnya:
1. **Jalankan**: skenario otomatis 18.2–18.7, 18.16, 18.19, 18.20.
2. **Buat QR**: menampilkan gambar QR, teks QR, dan `partnerReferenceNo`.
3. Dengan QR itu: **Cek pending** (18.15, pindai tanpa bayar), **Cek lunas** (18.17, setelah bayar), **Refund** (18.22 lalu 18.21).

Hasil dan QR terakhir disimpan di `localStorage` browser (tahan refresh, tombol "Kosongkan hasil"). Tiap baris hasil bisa dibuka untuk melihat URL, request, dan respons (bukti untuk kolom E–G). Baris abu-abu sheet ditandai "tidak wajib". Diverifikasi lokal 2 Des 2026: wajib lulus 7/7 untuk langkah otomatis.

Kode: `gateway.UATRunner` (interface opsional, seperti `ConnectionTester`). Implementasinya `dana.Adapter.RunUAT` (`uat.go`), yang menolak jalan selain di host sandbox dengan jalur core. `gwcred.Service.UAT` membangun adapter dari kredensial **sandbox** tersimpan untuk satu panggilan (adapter live tidak disentuh) dan mencatat audit `gateway_credentials.uat`. Endpoint: `POST /v1/platform/gateway-credentials/{gateway}/sandbox/uat` dengan body `{action, ref}`, action `auto|qr|pending|paid|refund`. Server memakai kredensial DANA sandbox milik DB-nya sendiri, jadi untuk uji jalur core jalankan di lokal (server produksi saat ini `gapura`, dan akan ditolak).

### Runner UAT baris perintah (`internal/gateway/dana/uat_test.go`)

Tes dengan build tag `danauat`, tidak ikut `go test ./...`. Memanggil `RunUAT` yang sama dengan GUI. Memakai kredensial `dana`/`sandbox` dari **DB lokal** (`ERAPAY_DATABASE_URL` + `ERAPAY_ENCRYPTION_KEY` dari `.env` root) dan wajib mode `core`. Signing memakai `Adapter.do` yang sama dengan produksi. Header dirusak lewat `http.RoundTripper` setelah ditandatangani, dan body Generate memakai `generatePayload` yang sama dengan `CreatePayment`. Dari `services/api`:

```bash
go test -tags danauat -run 'TestUAT$' -v -count=1 -timeout 30m ./internal/gateway/dana/
```

`DANA_UAT_PAY=1` menambah 18.17, 18.22, 18.21. Runner mencetak `qrContent` + `partnerReferenceNo`, menunggu maks 10 menit sampai dibayar manual (Query `00`), lalu refund `225800.00` (in progress) dan refund penuh. `DANA_UAT_OUT` = folder bukti (bawaan: folder temp baru). Isinya satu file `.md` per run dengan URL, header, body, dan respons per skenario untuk kolom E–H. Private key tidak pernah ditulis.

**Hasil run 2 Des 2026** (run berbayar 12.35 WIB, QR dibayar manual oleh Seira dari saldo DANA sandbox):

| No | Hasil | Catatan |
|---|---|---|
| 18.2 | PASS `4014700` | X-SIGNATURE dirusak |
| 18.3 | PASS `4004702` | `X-TIMESTAMP` kosong |
| 18.4 | PASS `4004701` | amount `"1000"` tanpa desimal |
| 18.5 | **FAIL** `2004700` | Sandbox tidak menolak `X-EXTERNAL-ID` ganda, bahkan untuk request identik. Tanyakan DANA cara memicunya. |
| 18.6 | PASS `2004700` | |
| 18.7 | PASS `4044708` | Dipicu `storeId` tak dikenal. `merchantId` salah justru `4004701 "Merchant Not Valid"`, `merchantId` pendek `5004701`. |
| 18.15 | PASS `2005500` + status `01` (run 13.20 WIB) | Caranya: QR **dipindai tanpa dibayar**, lalu Query (GUI: Cek pending). QR yang belum dipindai dijawab `4045501`. Order DANA baru dibuat saat QR dipindai: `createdTime` = waktu pindai, bukan waktu Generate. Pada run berbayar `expiryTime` = `createdTime` + kurang lebih 7,5 menit (tanpa `validityPeriod`). |
| 18.16 | PASS `4045501` | |
| 18.19 | PASS `2005700` | Cancel QR belum dibayar |
| 18.20 | PASS `2025700` | ref ajaib `2025700` |
| 18.17 | PASS status `00` | Query setelah bayar: `2005500`, `payMethod BALANCE`, `paidTime` terisi. Bukti Finish Notify-nya sendiri **belum diambil**: di mode core notify dikirim ke URL yang terdaftar di dasbor DANA, cek capture webhook di server itu. |
| 18.22 | PASS `2025800` | refund `225800.00` (nominal ajaib) pada order yang dibayar |
| 18.21 | PASS `2005800` | refund penuh Rp1.000, respons memuat `refundNo` dan `refundTime` |
| TC-57-N | **FAIL** `2005700` (run 15.41 WIB) | Cancel referensi yang tidak pernah ada dijawab sukses oleh sandbox. Ditanyakan ke DANA. |
| TC-58-N | PASS `4035802` (run 15.43 WIB) | Refund 2× nominal ditolak "Exceeds Transaction Amount Limit", bukan `4045813` ASPI. |
| TC-48..50 | N/A terbukti | Decode/Apply OTT dijawab `4004802`/`4004902` "Invalid Mandatory Field Authorization-Customer"; `qr-mpm-payment.htm` HTTP 200 tanpa isi. |
| TC-56-N | PASS | Verifikator EraPay menolak signature salah (kontrol benar diterima), diuji dengan kunci EraPay sendiri. |
| 18.18 | belum | Notify gagal/expired. Butuh QR yang dipindai lalu dibiarkan kedaluwarsa, dan bukti notify di server. |

### Rencana session berikutnya (urut)

0. Uji dari lokal (`.env`, DB lokal, kredensial sandbox `core`). Untuk 18.17/18.18: isi `dana_public_key` lokal dan tentukan cara DANA menjangkau callback (tunnel, atau jalankan di server produksi dengan jalur `core`).
1. ~~Baca `dana-id/uat-script`~~ (selesai, lihat di atas: tidak ada modul QRIS core, runner sendiri diperlukan).
2. ~~Runner~~ (selesai, lihat "Runner UAT" di atas). Run berbayar juga selesai (18.17, 18.21, 18.22 PASS). Berikutnya: ambil bukti Finish Notify (18.17) dari capture webhook server, siapkan 18.18 (QR dipindai lalu kedaluwarsa), dan coba 18.15 dengan Query setelah QR dipindai tapi belum dibayar. Rencana semula: tes Go di paket `dana` dengan build tag, memakai `stringToSign`/`sign` internal untuk merusak signature, mengosongkan `X-TIMESTAMP`, mengirim amount tanpa desimal, dan mengulang `X-EXTERNAL-ID`. Keluaran: URL, request, response per nomor skenario untuk ditempel ke kolom E–H (tanpa private key; `X-SIGNATURE` boleh karena sekali pakai).
3. Cancel dan Refund di adapter (SNAP 57 dan 58) sesuai bagian "Cancel dan Refund" di atas, lalu coba pemicu `2025700`/`225800.00`. Tetap tidak diiklankan di `Capabilities` sampai lolos sandbox. Refund adalah perubahan finansial: wajib uji idempotency (`partnerRefundNo`) dan concurrency (AGENTS.md).
4. Tanyakan DANA: 18.1 (access token), 18.8–18.14 (N/A?), 18.15 (query pending untuk QR core), apakah callback kita diuji dengan kasus negatif, dan apakah QRIS core punya daftar Mandatory API Testing di portal.
5. Bila callback diuji negatif: balasan SNAP khusus DANA untuk signature salah/field salah/`X-EXTERNAL-ID` ganda, lewat adapter (seperti `WebhookAck`), tanpa mengubah perilaku gateway lain.
6. Isi xlsx dengan hasil sandbox.
