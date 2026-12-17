## Peringatan

Software ini gratis.

- Diperbolehkan untuk penggunaan pribadi atau instansi internal.
- Dilarang menjual software ini atau memakainya untuk tujuan komersial tanpa izin.

---

# Presensee

![Presensee Intro](screenshots/intro.jpg)

> Sistem absensi siswa offline-first, tetap dapat dipakai saat koneksi internet tidak tersedia.

Presensee adalah aplikasi absensi siswa berbasis web untuk sekolah. Absensi dapat dicatat saat offline dan disinkronkan kembali ketika perangkat terhubung ke server.

Repository ini adalah **versi Go** dari [presensee-public](https://github.com/salismazaya/presensee-public). Frontend React tetap dipakai, sedangkan backend Django diganti dengan Go Fiber dan SQLite agar aplikasi mudah dijalankan tanpa memasang server database, Redis, Python, atau wkhtmltopdf. Server berjalan dari satu binary Go.

## Fitur utama

- **Offline-first**: absensi tetap dapat diisi tanpa internet.
- **Akses berbasis peran**:
  - Sekretaris: input absensi harian.
  - Wali kelas: memantau dan mengunci absensi.
  - Kesiswaan: melihat rekap seluruh kelas.
  - Guru piket: absensi siswa melalui QR code.
  - Admin: mengelola data sekolah dari panel admin.
- **Rekap absensi**: daftar bulan, progres absensi, rekap PDF, dan unduh file rekap.
- **Administrasi sekolah**: kelola pengguna, kelas, siswa, jadwal QR, kunci absensi, impor siswa XLSX, dan ekspor absensi XLSX.
- **PWA React**: antarmuka responsif dengan data offline pada perangkat pengguna.

![Preview](screenshots/preview.jpg "Presensee Preview")

## Perbedaan dari versi Python

Versi asli memakai Django, database server PostgreSQL atau MySQL, Redis, serta wkhtmltopdf. Versi ini memakai:

- Go Fiber untuk API, SSR, dan panel admin.
- SQLite yang tersimpan sebagai satu file database.
- Penyimpanan file lokal untuk rekap PDF.
- Generator PDF Go murni.
- Satu binary server setelah proses build.

Tidak perlu memasang Redis atau server database terpisah.

## Kebutuhan

Untuk membangun aplikasi dari source:

1. [Go](https://go.dev/) 1.23 atau lebih baru.
2. [Bun](https://bun.sh/) untuk membangun frontend React.
3. Git.

Untuk menjalankan binary yang sudah dibangun, cukup siapkan file frontend hasil build dan file konfigurasi `.env`.

## Instalasi

```bash
git clone git@github.com:salismazaya/presensee-performance.git
cd presensee-performance
cp .env.example .env
```

Bangun frontend sekali:

```bash
cd frontend
bun install
bun run build
cd ..
```

Buat skema SQLite secara manual. Server tidak menjalankan migrasi otomatis saat boot:

```bash
go run ./cmd/migrate up
```

Jalankan aplikasi saat development:

```bash
go run ./cmd/server
```

Atau bangun dan jalankan satu binary:

```bash
go build -o bin/presensee ./cmd/server
./bin/presensee
```

Akses `http://127.0.0.1:8000/setup` untuk membuat admin pertama. Setelah setup, panel admin tersedia di `/admin/`.

## Migrasi database

```bash
# Jalankan seluruh migrasi pending
go run ./cmd/migrate
# atau
go run ./cmd/migrate up

# Lihat status migrasi
go run ./cmd/migrate status

# Buat pasangan file SQL kosong untuk diisi manual
go run ./cmd/migrate create add_feature

# Rollback satu atau seluruh migrasi
go run ./cmd/migrate down 1
go run ./cmd/migrate down all
```

Perintah `create` menghasilkan dua file kosong:

```text
internal/db/migrations/000N_add_feature.up.sql
internal/db/migrations/000N_add_feature.down.sql
```

Isi SQL `up` dan `down` secara manual. Build ulang binary setelah membuat file migrasi agar migrasi baru ikut ter-embed ke binary.

## Konfigurasi

| Variabel | Default | Keterangan |
|---|---|---|
| `PORT` | `8000` | Port server |
| `DATABASE_PATH` | `./presensee.db` | Lokasi file SQLite |
| `MEDIA_DIR` | `./media` | Foto, logo, dan kop sekolah |
| `FILE_STORE_DIR` | `./var/files` | Rekap PDF sementara, berlaku 24 jam |
| `FRONTEND_DIST` | `./frontend/dist` | Hasil build frontend |
| `BASE_URL` | kosong | URL publik untuk API pada halaman SSR |
| `TIME_ZONE` | `Asia/Jakarta` | Zona waktu aplikasi |

## Perintah pengembangan

```bash
make frontend-build
make migrate-up
make run
make test
make vet
make build
make release
```

## Rilis bundle

```bash
./release.sh            # build frontend + binary, buat zip
SKIP_FRONTEND=1 ./release.sh
GOARCH=arm64 ./release.sh
```

Hasil ada di `release/presensee-performance-<versi>-<os>-<arch>.zip` dengan isi:

```text
dist/            frontend hasil build
presensee        binary server
.env             konfigurasi dengan path persistance
.version         info versi
persistance/     presensee.db + media/
```

Saat update, unduh zip baru, ekstrak, lalu pindahkan folder `persistance` lama ke folder rilis baru. Hentikan server dulu sebelum memindahkan folder.

Push ke `master` menjalankan `.github/workflows/release.yml`: frontend dibangun, dua zip dibuat (`linux-amd64` dan `windows-amd64`, dengan `.env` sesuai OS), lalu keduanya diunggah ke GitHub Release dengan tag `v<versi>`.

## Kredit

Dibuat oleh [Salis Mazaya](https://mazaya.is-a.dev).
