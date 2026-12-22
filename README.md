# Hubby

Hubby (Hub Bily) adalah workspace aplikasi bily. **Hubby Finance** mengelola rencana keuangan, **Hubby Watch** mencatat film dan series, **Hubby Books** melacak pustaka dan progres membaca, dan **Hubby Maintenance** mencatat barang serta jadwal perawatannya.

## Struktur

Modul **Hubby AI** tersedia di `/ai` untuk chat dan analisis Finance dengan multi credential terenkripsi, izin sumber data, simulasi pengeluaran, serta riwayat pribadi per workspace. Jalankan migration `028_ai.sql` dan pasang `AI_ENCRYPTION_KEY` pada backend sebelum menambahkan credential melalui Settings. Panduan aktivasi dan batasannya tersedia di [Hubby AI](docs/ai.md).

```text
.
├── backend/       Go REST API + migration PostgreSQL
├── frontend/      Vue 3 single-page app
└── docker-compose.yml
```

Modul pada workbook dipetakan menjadi:

- dashboard dan financial check-up;
- budget, transaksi, serta arus kas bulanan;
- progress kekayaan dan dana darurat;
- tujuan keuangan;
- monitor dan rebalancing investasi;
- kalkulator KPR dan persiapan pensiun;
- piramida keuangan dan glosarium.

Hubby Watch menyediakan:

- pencarian katalog film dan series melalui TMDB;
- pustaka dengan poster dan status watchlist, sedang ditonton, selesai, atau dihentikan;
- watch log per tanggal beserta durasi dan catatan;
- daftar season/episode serta pencatatan rentang episode yang sudah selesai;
- impor seluruh season, seluruh series, atau film lama tanpa memasukkannya ke statistik bulan berjalan;
- ringkasan waktu menonton keseluruhan dan bulan berjalan;
- grafik aktivitas menonton tujuh hari terakhir;
- daftar lanjut menonton dan riwayat terbaru;
- halaman detail setiap judul dengan sinopsis, progres episode, dan riwayat lengkap.

Hubby Books menyediakan:

- pencarian buku gratis melalui Open Library tanpa API key;
- pustaka dengan sampul, penulis, tahun terbit, jumlah halaman, dan status membaca;
- pencatatan halaman terakhir beserta tanggal dan catatan;
- ringkasan halaman yang dibaca keseluruhan dan bulan berjalan;
- grafik aktivitas membaca tujuh hari terakhir;
- daftar buku yang sedang dibaca dan riwayat terbaru;
- halaman detail dengan persentase progres dan reading log lengkap.

Hubby Maintenance menyediakan:

- daftar barang dengan kategori bebas, informasi pembelian, mulai digunakan, umur pemakaian, dan URL gambar opsional;
- satu atau lebih aturan perawatan/penggantian per barang, berdasarkan hari, minggu, bulan, tahun, kilometer, jam, atau siklus;
- pengingat di dalam aplikasi untuk jadwal terlambat, hari ini, dan mendekati jatuh tempo;
- pencatatan servis dengan tanggal, biaya, vendor, penggunaan, dan catatan;
- riwayat tersimpan dengan nama aturan saat servis, sekalipun aturan kemudian diedit atau dinonaktifkan;
- pembaruan penggunaan sederhana melalui Edit barang, tanpa pencatatan perjalanan otomatis.

Hubby Reader tersedia di `/reader` dengan warna biru slate dan style aplikasi yang sama:

- upload PDF/EPUB maksimal 50 MB, membuat buku baru atau melampirkan file ke buku di Hubby Books;
- pustaka hanya berisi buku dengan file digital; buku fisik tetap di Books;
- posisi terakhir tersimpan otomatis, memakai halaman PDF atau posisi teks EPUB (CFI);
- timer on/off menghitung waktu ketika reader terlihat; posisi tetap disimpan saat timer off;
- highlight teks, bookmark, dan catatan, dengan kumpulan anotasi di `/reader/annotations` yang dapat dibuka kembali atau dihapus;
- progres halaman baru masuk ke reading log Books, sementara kembali ke halaman sebelumnya hanya mengubah posisi Reader;
- menghapus file digital menghapus anotasi dan waktu Reader, tetapi mempertahankan buku dan reading log di Books.

Jalankan migration `027_reader.sql` sebelum membuka modul: dari `backend`, jalankan `go run ./cmd/migrate up`. File disimpan dalam PostgreSQL sehingga ikut backup database dan tidak memerlukan volume upload terpisah. PDF scan tanpa lapisan teks mendukung bookmark dan catatan halaman, tetapi tidak highlight teks. EPUB memakai estimasi halaman yang tetap; posisi teks tetap menjadi acuan ketika tata letak berubah. Untuk buku yang dilampirkan ke entri Books, progres file dipetakan proporsional ke jumlah halaman entri tersebut. File dengan DRM atau password tidak didukung.

Tes unit: `go test ./...` dari `backend`. Untuk tes integrasi Reader, arahkan `READER_TEST_DATABASE_URL` ke database PostgreSQL sementara yang sudah dimigrasikan, lalu jalankan `go test ./internal/httpapi -run Reader -v`. Tes memeriksa upload/link, timer idempoten, progres mundur, isolasi workspace, serta penghapusan file dan buku.

Halaman `/` menampilkan landing page publik Hub.by, termasuk sebelum login. Login tersedia di `/login`; setelah masuk, pengguna menuju portal `/hub` untuk memilih modul. Hubby Finance tersedia di `/finance`, Hubby Watch di `/watch`, Hubby Books di `/books`, dan Hubby Maintenance di `/maintenance`; semuanya memakai akun dan workspace yang sama dengan navigasi produk terpisah. Daftar barang tersedia di `/maintenance/items`, detail di `/maintenance/items/:id`, dan riwayat di `/maintenance/history`.

Pemilik dapat menghapus ruang bersama selama masih memiliki ruang lain dan tidak ada anggota lain di ruang tersebut. Penghapusan bersifat permanen dan menghapus seluruh data Finance, Watch, Books, serta Maintenance dalam ruang itu.

Katalog Hubby Watch memerlukan API Read Access Token dari [TMDB](https://www.themoviedb.org/settings/api). Simpan token hanya pada `backend/.env`:

```dotenv
TMDB_API_TOKEN=your_tmdb_api_read_access_token
```

Versi awal ini sudah memiliki dashboard, transaksi, tujuan, data investasi, financial check-up, skema data untuk seluruh modul, serta halaman perencanaan. Kalkulator KPR, pensiun, rebalancing, dan formulir konfigurasi lanjutan ditandai sebagai tahap berikutnya.

## Menjalankan lokal

Prasyarat:

- Go 1.25 atau lebih baru;
- Node.js `^20.19.0` atau `>=22.12.0`;
- Docker Desktop untuk PostgreSQL.

### 1. Database

```powershell
docker compose up -d postgres
docker compose run --rm migrate up
```

Migration dikelola dengan [Goose](https://github.com/pressly/goose). Service `migrate` menjalankan migration tertunda dan mencatat versinya pada tabel `goose_db_version`.

Migration juga dapat dijalankan langsung dari folder `backend`:

```powershell
$env:DATABASE_URL="postgres://hubby:hubby@localhost:5432/hubby?sslmode=disable"
go run ./cmd/migrate up
go run ./cmd/migrate status
```

Perintah yang tersedia adalah `up`, `up-by-one`, `down`, `status`, dan `version`. Migration SQL disematkan ke binary sehingga file migration tidak perlu disalin terpisah pada deployment.

Pembayaran utang dan penerimaan piutang mendukung beberapa dompet dalam satu pembayaran (migration `026_split_obligation_payments.sql`). Isi nominal total, pilih **Tambah sumber dana**, lalu bagi nominal per dompet sampai totalnya sesuai. Pembayaran tetap dihitung sekali; **Urungkan terakhir** mengembalikan seluruh bagian ke dompet masing-masing. Transaksi yang terkait pembayaran harus dibatalkan melalui menu Utang & piutang. Riwayat pembayaran lama dipertahankan oleh migration. Rasio kewajiban dashboard mencakup cicilan dari dana darurat; pengeluaran dana darurat tetap ditampilkan terpisah dari pengeluaran rutin.

Jatuh tempo utang diatur per catatan (migration `031_obligation_due_date.sql`). **Jatuh tempo pertama** bawaannya satu bulan setelah tanggal mulai, lalu berulang di tanggal yang sama setiap bulan. **Harus dibayar bulan ini** menjumlahkan cicilan yang jatuh tempo sampai akhir bulan kalender (WIB), termasuk tunggakan, dikurangi pembayaran yang sudah dicatat. **Cicilan periode ini** menjumlahkan cicilan yang jatuh tempo dalam periode keuangan berjalan (mengikuti pengaturan awal periode), sudah atau belum dibayar, tanpa tunggakan periode sebelumnya.

Pengujian database pembayaran dapat dijalankan dengan `OBLIGATIONS_TEST_DATABASE_URL` yang menunjuk ke PostgreSQL khusus pengujian yang sudah dimigrasikan, lalu `go test ./internal/httpapi -run TestObligationDatabaseLifecycle -v` dari direktori `backend`.

Hubby Maintenance memerlukan migration `025_maintenance.sql`. Jalankan migration sebelum membuka modul; tidak ada data barang contoh yang disisipkan. Jadwal dihitung dari tanggal acuan atau servis terakhir menggunakan tanggal Asia/Jakarta; akhir bulan dibatasi ke hari terakhir bulan tujuan. Untuk aturan gabungan, waktu atau penggunaan yang tercapai lebih dulu menentukan status. Nilai penggunaan bersifat kumulatif; penggantian komponen tidak mereset odometer aset.

Pengujian Maintenance:

```powershell
cd backend
go test ./...
# Opsional: database PostgreSQL khusus pengujian yang sudah dimigrasikan.
$env:MAINTENANCE_TEST_DATABASE_URL="postgres://user:password@localhost:5432/hubby_test?sslmode=disable"
go test ./internal/httpapi -run Maintenance -v
cd ../frontend
node --test src/utils/*.test.js
npm run build
```

Pengujian integrasi membuat pengguna dan workspace pengujian sendiri lalu membersihkannya setelah selesai. Gunakan database khusus pengujian.

### 2. Backend

```powershell
cd backend
Copy-Item .env.example .env
go run ./cmd/api
```

Backend otomatis membaca konfigurasi lokal dari `backend/.env`. Environment variable dari sistem tetap memiliki prioritas sehingga konfigurasi deployment tidak akan ditimpa. API tersedia di `http://localhost:8080`; health check berada di `http://localhost:8080/health`.

### Telegram Bot

Backend dapat menjalankan Telegram bot dengan long polling, sehingga tidak membutuhkan
domain publik atau webhook. Tambahkan konfigurasi berikut ke `backend/.env`:

```dotenv
TELEGRAM_BOT_TOKEN=token_dari_botfather
TELEGRAM_PAIRING_CODE=kode_rahasia_untuk_menghubungkan_akun
TELEGRAM_LOCAL_USER_ID=1
TELEGRAM_TIMEZONE=Asia/Jakarta
```

Setelah API dijalankan, buka bot dan hubungkan akun:

```text
/start kode_rahasia_untuk_menghubungkan_akun
```

Perintah yang tersedia:

- `/ruang` memilih ruang keuangan secara dinamis;
- `/ruangaktif` menampilkan ruang yang digunakan bot;
- `/keluar 25000 makan siang` mencatat pengeluaran;
- `/masuk 5jt gaji bulanan` mencatat pemasukan;
- `/hariini` dan `/bulanini` menampilkan ringkasan;
- `/saldo` menampilkan rekening dan saldo pada ruang aktif;
- `/batal` membatalkan transaksi yang belum dikonfirmasi.

Ruang aktif bot disimpan per akun Telegram dan tidak mengubah ruang aktif di website.
Kategori dan rekening selalu diambil dari ruang yang dipilih. Transaksi baru disimpan
setelah pengguna menekan tombol konfirmasi.

### 3. Frontend

Di terminal lain:

```powershell
cd frontend
Copy-Item .env.example .env
npm install
npm run dev
```

Buka `http://localhost:5173`. Jika API belum berjalan, frontend otomatis memakai data pratinjau sehingga desain tetap dapat diperiksa.

## Endpoint utama

| Method      | Endpoint                          | Kegunaan                        |
| ----------- | --------------------------------- | ------------------------------- |
| `GET`       | `/api/v1/dashboard?month=YYYY-MM` | Ringkasan dan check-up          |
| `GET/POST`  | `/api/v1/transactions`            | Daftar dan pencatatan transaksi |
| `DELETE`    | `/api/v1/transactions/{id}`       | Menghapus transaksi             |
| `GET`       | `/api/v1/accounts`                | Rekening dan aset               |
| `GET/PATCH` | `/api/v1/goals`                   | Tujuan keuangan                 |
| `GET`       | `/api/v1/investments`             | Portofolio investasi            |
| `DELETE`    | `/api/v1/workspaces/{id}`         | Menghapus ruang bersama         |
| `GET`       | `/api/v1/watch`                   | Ringkasan dan pustaka tontonan  |
| `GET`       | `/api/v1/watch/titles/{id}`       | Detail dan progres tontonan     |
| `POST`      | `/api/v1/watch/titles`            | Menambahkan film atau series    |
| `POST`      | `/api/v1/watch/sessions`          | Mencatat sesi menonton          |
| `POST`      | `/api/v1/watch/sessions/batch`    | Menandai rentang episode        |
| `GET`       | `/api/v1/watch/catalog/search`    | Mencari katalog TMDB            |
| `GET`       | `/api/v1/books`                   | Ringkasan dan pustaka buku      |
| `GET`       | `/api/v1/books/titles/{id}`       | Detail dan progres buku         |
| `POST`      | `/api/v1/books/titles`            | Menambahkan buku                |
| `POST`      | `/api/v1/books/sessions`          | Mencatat progres membaca        |
| `GET`       | `/api/v1/books/catalog/search`    | Mencari katalog Open Library    |

Semua nominal disimpan sebagai bilangan bulat rupiah untuk menghindari masalah pembulatan.

## Pemeriksaan

Backend:

```powershell
cd backend
go test ./...
go vet ./...
```

Frontend:

```powershell
cd frontend
npm run build
```

Desktop (menggunakan frontend, Go API, dan schema PostgreSQL yang sama):

```powershell
cd desktop
npm install
npm run dev
```

Panduan build desktop tersedia di [`desktop/README.md`](desktop/README.md).
