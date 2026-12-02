# Test Case UAT QRIS MPM: EraPay × DANA

Untuk: Tim IT DANA. Dari: EraPay. Disusun 2 Des 2026.

Acuan: standar SNAP QR MPM di SNAP Developer Site ASPI (Transfer Kredit → MPM → Aplikasi Pengujian, 8 API) dan sheet `Skenario Functional Test - QRIS MPM (New)` (nomor 18.x). Hasil diambil dari sandbox DANA (`api.sandbox.dana.id`, jalur QRIS core) pada 2 Des 2026.

Peran EraPay: **acquirer-side aggregator** (merchant menampilkan QR, pembeli memindai). EraPay memanggil Generate, Query, Cancel, Refund, dan menerima Payment Notification. Decode, Apply OTT, dan Payment Host to Host adalah API sisi issuer; EraPay tidak memanggilnya.

## Ringkasan

| # | API (ASPI) | Path DANA | Kode service ASPI / DANA | Positif | Negatif |
|---|---|---|---|---|---|
| 1 | Generate QR MPM | `POST /v1.0/qr/qr-mpm-generate.htm` | 47 / 47 | LULUS | LULUS |
| 2 | Decode QR MPM | `/v1.0/qr/qr-mpm-decode.htm` (sisi issuer) | 48 | N/A terbukti | N/A terbukti |
| 3 | Payment Redirect (Apply OTT) | `/v1.0/qr/apply-ott.htm` (sisi issuer) | 49 | N/A terbukti | N/A terbukti |
| 4 | Payment Host to Host | `/v1.0/qr/qr-mpm-payment.htm` (sisi issuer) | 50 | N/A terbukti | N/A terbukti |
| 5 | Query Payment | `POST /rest/v1.1/debit/status` | 51 / 55 | LULUS | LULUS |
| 6 | Payment Notification | `POST /v1.0/debit/notify` (DANA → EraPay) | 52 / 56 | LULUS (lunas lewat Query; bukti callback menunggu) | LULUS (verifikator EraPay) |
| 7 | Cancel Payment | `POST /v1.0/debit/cancel.htm` | 77 / 57 | LULUS | **Tidak sesuai** (sandbox menjawab sukses) |
| 8 | Refund Payment | `POST /v1.0/debit/refund.htm` | 78 / 58 | LULUS | LULUS (kode DANA `4035802`) |

Format `responseCode` = HTTP (3) + kode service (2) + case (2). Kode di bawah memakai kode service DANA.

Header semua request EraPay → DANA: `Content-Type: application/json`, `X-TIMESTAMP` (`YYYY-MM-DDTHH:mm:ss+07:00`), `X-SIGNATURE` (SHA256withRSA atas `POST:<path>:<hex sha256 body minified>:<X-TIMESTAMP>`), `X-PARTNER-ID`, `X-EXTERNAL-ID` (unik per hari), `CHANNEL-ID`. Nilai `merchantId`, `storeId`, dan ID partner di bawah disamarkan.

---

## 1. Generate QR MPM (47)

### TC-47-P: Generate QR berhasil (sheet 18.6)

Request:

```json
{
  "merchantId": "<merchantId>",
  "storeId": "<storeId>",
  "partnerReferenceNo": "<25 karakter, unik>",
  "amount": { "value": "1000.00", "currency": "IDR" },
  "additionalInfo": {
    "terminalSource": "MER",
    "envInfo": { "terminalType": "SYSTEM", "orderTerminalType": "APP" }
  }
}
```

Diharapkan: HTTP 200, `responseCode` `2004700`, `qrContent` berisi string EMVCo (diawali `000201`), `referenceNo` terisi.
Hasil: **LULUS** (`2004700`).

### TC-47-N: Invalid Merchant (sheet 18.7)

Request sama dengan TC-47-P, tetapi `storeId` diisi nilai yang tidak terdaftar.

Diharapkan: HTTP 404, `responseCode` `4044708` "Invalid Merchant". Tidak ada QR yang dibuat.
Hasil: **LULUS** (`4044708`).

Catatan untuk DANA: `merchantId` yang salah justru dijawab `4004701` "Merchant Not Valid", dan `merchantId` yang terlalu pendek dijawab `5004701`. Mohon konfirmasi pemicu yang benar untuk 18.7.

---

## 2. Decode QR MPM (48), sisi issuer

### TC-48-P: Decode QR valid (sheet 18.8)

Request: `qrContent` hasil TC-47-P, `scanTime` (ISO 8601), `amount` opsional.
Diharapkan: `2004800`, `merchantName`, `merchantInfos[]` (`merchantPAN`, `acquirerName`) terisi.

### TC-48-N: Decode QR rusak (sheet 18.9)

Request: `qrContent` dengan CRC (tag 63) diubah.
Diharapkan: `4004800` (Parsing Error).

Status: **N/A terbukti** (2 Des 2026). Kedua request dikirim ke `https://api.sandbox.dana.id/v1.0/qr/qr-mpm-decode.htm` dengan kredensial merchant; DANA menjawab HTTP 400 `4004802` "Invalid Mandatory Field Authorization-Customer". API ini butuh token konsumen (issuer), yang tidak dimiliki merchant acquirer.

## 3. Payment Redirect: Apply OTT (49), sisi issuer

### TC-49-P: Ambil OTT (sheet 18.10)

Request: `{"userResources": ["OTT"]}` dengan token konsumen valid.
Diharapkan: `2004900`, `userResources[0].resourceType = "OTT"`, `value` terisi.

### TC-49-N: Exceed Limit (sheet 18.11)

Diharapkan: `4034902` (Exceeds Transaction Amount Limit).

Status: **N/A terbukti**. `/v1.0/qr/apply-ott.htm` menjawab HTTP 400 `4004902` "Invalid Mandatory Field Authorization-Customer" untuk kedua request.

## 4. Payment Host to Host (50), sisi issuer

### TC-50-P: Pembayaran berhasil (sheet 18.13)

Request: `partnerReferenceNo`, `amount`, `merchantId`, opsional `otp`/`verificationId`.
Diharapkan: `2005000`, `referenceNo` dan `transactionDate` terisi.

### TC-50-N: Exceed Limit (sheet 18.14)

Diharapkan: `4035002`.

Status: **N/A terbukti**. `/v1.0/qr/qr-mpm-payment.htm` menjawab HTTP 200 tanpa isi (bukan respons SNAP) untuk kedua request: path ini tidak dilayani untuk merchant.

---

## 5. Query Payment (ASPI 51, DANA 55)

### TC-55-P: Transaksi pending (sheet 18.15)

Langkah: buat QR (TC-47-P), pindai QR dengan aplikasi DANA sandbox **tanpa membayar**, lalu Query.

```json
{
  "originalPartnerReferenceNo": "<ref dari TC-47-P>",
  "serviceCode": "47",
  "merchantId": "<merchantId>"
}
```

Diharapkan: `2005500`, `latestTransactionStatus` `01` (Initiated).
Hasil: **LULUS** (`2005500`, status `01`).

Catatan: Query untuk QR yang **belum dipindai** dijawab `4045501`. Order di DANA baru tercipta saat QR dipindai.

Varian lunas (sheet 18.17, setelah QR dibayar): `2005500`, status `00`, `paidTime` terisi. Hasil: **LULUS**.

### TC-55-N: Transaction Not Found (sheet 18.16)

Request sama, `originalPartnerReferenceNo` berformat valid tetapi tidak pernah dibuat.

Diharapkan: HTTP 404, `4045501` "Transaction Not Found".
Hasil: **LULUS** (`4045501`).

---

## 6. Payment Notification (ASPI 52, DANA 56), DANA → EraPay

Endpoint EraPay: URL callback yang terdaftar di dasbor DANA (path `/webhooks/dana`). EraPay memverifikasi `X-SIGNATURE` dengan public key DANA, lalu selalu mengonfirmasi status lewat Query sebelum mengubah status pembayaran.

### TC-56-P: Notifikasi sukses (sheet 18.17)

Request dari DANA (contoh):

```json
{
  "originalPartnerReferenceNo": "<ref>",
  "originalReferenceNo": "<referenceNo DANA>",
  "merchantId": "<merchantId>",
  "latestTransactionStatus": "00",
  "amount": { "value": "1000.00", "currency": "IDR" }
}
```

Diharapkan (balasan EraPay): HTTP 200,

```json
{"responseCode":"2005600","responseMessage":"Successful"}
```

Pembayaran berubah menjadi lunas, dan notifikasi ulang dengan status sama tidak diproses dua kali.
Hasil: pembayaran lunas sudah terbukti lewat Query (TC-55-P varian lunas). **Bukti request notifikasi dari DANA belum kami ambil.** Mohon DANA mengirim ulang notifikasi transaksi uji, atau mengonfirmasi URL callback yang terdaftar.

Varian gagal/kedaluwarsa (sheet 18.18): status `05`, EraPay tetap membalas `2005600` dan menandai pembayaran kedaluwarsa. Belum dijalankan.

### TC-56-N: Signature tidak valid

Request sama dengan TC-56-P, `X-SIGNATURE` diubah.

Diharapkan: notifikasi ditolak dan status pembayaran tidak berubah.
Perilaku EraPay saat ini: HTTP 400 dengan body error EraPay, **bukan** format SNAP `4015600` "Unauthorized. Signature".
Hasil (2 Des 2026): **LULUS** pada verifikator EraPay. Karena private key DANA tidak ada pada kami, uji memakai pasangan kunci EraPay sendiri dengan kode verifikasi yang sama: notifikasi bertanda tangan benar (kontrol) diterima, salinan dengan `X-SIGNATURE` diubah ditolak (`signature_mismatch`), dan endpoint menjawab HTTP 400.

Pertanyaan untuk DANA: apakah endpoint callback merchant diuji dengan kasus negatif? Bila ya, kami akan menyesuaikan balasan ke format SNAP (`4015600`, `4005601`, `4005602`, `4095600`).

---

## 7. Cancel Payment (ASPI 77, DANA 57)

### TC-57-P: Batalkan QR yang belum dibayar (sheet 18.19)

```json
{
  "originalPartnerReferenceNo": "<ref QR yang belum dibayar>",
  "merchantId": "<merchantId>",
  "reason": "UAT cancel"
}
```

Diharapkan: `2005700`, `cancelTime` terisi.
Hasil: **LULUS** (`2005700`).

Varian Cancel In Progress (sheet 18.20): `originalPartnerReferenceNo` = `2025700` → `2025700`. Hasil: **LULUS**.

### TC-57-N: Batalkan transaksi yang tidak ada

Request sama, `originalPartnerReferenceNo` tidak pernah dibuat.

Diharapkan: HTTP 404, `4045701` "Transaction Not Found".
Hasil (2 Des 2026, 15.41 WIB): **tidak sesuai**. Sandbox menjawab HTTP 200:

```json
{"originalPartnerReferenceNo":"3yub40929ryzeithftmy3qnj7","cancelTime":"2026-12-02T15:41:50+07:00","responseCode":"2005700","responseMessage":"Successful"}
```

Referensi `3yub40929ryzeithftmy3qnj7` tidak pernah dibuat. Pertanyaan untuk DANA: apakah sandbox memang selalu menjawab sukses untuk cancel, dan bagaimana perilaku di produksi?

---

## 8. Refund Payment (ASPI 78, DANA 58)

### TC-58-P: Refund penuh (sheet 18.21)

Pada transaksi yang sudah dibayar (Rp1.000):

```json
{
  "merchantId": "<merchantId>",
  "originalPartnerReferenceNo": "<ref yang sudah dibayar>",
  "partnerRefundNo": "<unik per refund>",
  "refundAmount": { "value": "1000.00", "currency": "IDR" },
  "reason": "UAT refund"
}
```

Diharapkan: `2005800`, `refundNo` dan `refundTime` terisi.
Hasil: **LULUS** (`2005800`).

Varian Refund In Progress (sheet 18.22): `refundAmount` `225800.00` → `2025800`. Hasil: **LULUS**. Sheet menulis `2027800`; kami anggap salah ketik untuk `2025800`. Mohon konfirmasi.

### TC-58-N: Refund melebihi nominal transaksi

Request sama, `refundAmount` `2000.00` (lebih besar dari nominal Rp1.000).

Diharapkan (standar ASPI): HTTP 404, `4045813` "Invalid Amount". Tidak ada dana yang dikembalikan.
Hasil (2 Des 2026, 15.43 WIB, transaksi Rp1.000 yang sudah dibayar): **LULUS** secara perilaku, refund ditolak. Kode dari DANA berbeda dari tabel ASPI:

```json
{"originalPartnerReferenceNo":"32eqy2l8fpfmeqpg7y6mca6z1","partnerRefundNo":"3abnx8rfud9xdypz8u6a1z9er","refundAmount":{"value":"2000.00","currency":"IDR"},"responseCode":"4035802","responseMessage":"Exceeds Transaction Amount Limit"}
```

HTTP 403. Refund penuh Rp1.000 sesudahnya tetap berhasil (`2005800`).

---

## Skenario umum ("Any Service")

Dijalankan terhadap Generate (47):

| Sheet | Skenario | Pemicu | Diharapkan | Hasil |
|---|---|---|---|---|
| 18.1 | Access Token Invalid | — | `4014701` | Tidak bisa dipicu: jalur QRIS core memakai signature asimetris tanpa access token. Usul N/A. |
| 18.2 | Unauthorized Signature | `X-SIGNATURE` diubah | `4014700` | LULUS |
| 18.3 | Missing Mandatory Field | `X-TIMESTAMP` kosong | `4004702` | LULUS |
| 18.4 | Invalid Field Format | `amount.value` `"1000"` (tanpa desimal) | `4004701` | LULUS |
| 18.5 | Conflict | `X-EXTERNAL-ID` sama dua kali di hari yang sama | `4094700` | **Tidak sesuai**: sandbox menjawab `2004700` untuk request kedua. |

## Pertanyaan untuk Tim IT DANA

Hanya untuk baris yang diisi di sheet (wajib) dan kasus tambahan EraPay. Baris abu-abu (18.1, 18.5, 18.8 s.d. 18.14, 18.18, 18.20, 18.22) tidak diisi di sheet, jadi tidak ditanyakan (keputusan Seira, 2 Des 2026).

1. Baris 18.17 (Payment Notification, wajib): URL callback mana yang terdaftar untuk sandbox QRIS core? Bukti notifikasi dari DANA ke callback EraPay belum diterima; status lunas saat ini dibuktikan lewat Query. Apakah callback merchant juga diuji dengan kasus negatif?
2. Baris 18.7 (Invalid Merchant, wajib, sudah lulus): `4044708` muncul bila `storeId` tidak terdaftar, sedangkan `merchantId` salah dijawab `4004701`. Apakah `storeId` pemicu yang dimaksud?
3. TC-57-N: cancel untuk referensi yang tidak pernah ada dijawab `2005700`. Apakah ini perilaku sandbox saja?
4. TC-58-N: refund melebihi nominal dijawab `4035802`, bukan `4045813` (ASPI). Apakah `4035802` kode resmi DANA untuk kasus ini?
