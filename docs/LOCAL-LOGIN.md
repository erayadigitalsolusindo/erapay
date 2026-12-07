# Login lokal (development)

Hanya untuk mesin dev lokal. Jangan dipakai di staging/produksi.

| | |
|---|---|
| URL | http://localhost:5173/login |
| Email | `demo.ui@erapay.test` |
| Password | `abc12345xyz9` |

## Akun belum ada / lupa password

Akun dibuat lewat `services/api/cmd/bootstrap` (tidak ada signup publik). Dari root repo, isi `ERAPAY_DATABASE_URL` dari `.env`:

```powershell
$env:ERAPAY_DATABASE_URL = "<url db lokal>"
$env:ERAPAY_BOOTSTRAP_EMAIL = "demo.ui@erapay.test"
$env:ERAPAY_BOOTSTRAP_PASSWORD = "abc12345xyz9"
cd services/api
go run ./cmd/bootstrap dev-merchant      # merchant demo + owner (hanya mode development)
go run ./cmd/bootstrap reset-password    # akun sudah ada, ganti password saja
```

Untuk super admin pakai `platform-admin`, untuk staf Finance pakai `finance`.
