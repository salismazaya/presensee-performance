# Presensee

Sistem absensi siswa offline-first. Frontend tetap React 19/Vite/PWA; backend memakai Go Fiber dan SQLite.

## Stack

- Go Fiber v2
- SQLite (`modernc.org/sqlite`, tanpa CGO)
- React 19/Vite/Tailwind/DaisyUI (frontend tidak diubah)
- Admin panel SSR Go
- PDF rekap Go murni (`fpdf`)

Tidak memakai Redis, cache server, PostgreSQL, MySQL, Python, Django, atau wkhtmltopdf.

## Menjalankan lokal

```bash
cp .env.example .env
cd frontend && bun install && bun run build && cd ..
go run ./cmd/migrate up
go run ./cmd/server
```

Akses `http://127.0.0.1:8000/setup` untuk membuat admin pertama. Setelah itu admin ada di `/admin/`.

## Migrasi database

Migrasi **tidak pernah otomatis** berjalan ketika server boot.

```bash
# setara Django migrate
go run ./cmd/migrate
# atau
go run ./cmd/migrate up

# status migrasi
go run ./cmd/migrate status

# membuat pasangan SQL kosong; isi SQL sendiri
go run ./cmd/migrate create add_feature

# rollback satu migrasi / seluruh migrasi
go run ./cmd/migrate down 1
go run ./cmd/migrate down all
```

`create` menghasilkan:

```text
internal/db/migrations/000N_add_feature.up.sql
internal/db/migrations/000N_add_feature.down.sql
```

File itu kosong. Isi SQL up/down secara manual, lalu rebuild binary agar migration baru ikut ter-embed.

## Perintah pengembangan

```bash
make frontend-build
make migrate-up
make run
make test
make vet
make build
```

## Konfigurasi

| Variabel | Default | Keterangan |
|---|---|---|
| `PORT` | `8000` | Port server |
| `DATABASE_PATH` | `./presensee.db` | Lokasi SQLite |
| `MEDIA_DIR` | `./media` | Foto/logo/kop sekolah |
| `FILE_STORE_DIR` | `./var/files` | File rekap PDF sementara (TTL 24 jam) |
| `FRONTEND_DIST` | `./frontend/dist` | Hasil build frontend |
| `BASE_URL` | kosong | URL publik, untuk injeksi API SSR |
| `TIME_ZONE` | `Asia/Jakarta` | Zona waktu |

## Lisensi

Gratis untuk penggunaan pribadi atau internal instansi. Dilarang menjual atau memakai untuk komersial tanpa izin.
