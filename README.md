# Jadwal Les

Aplikasi sederhana untuk melihat dan mengatur jadwal les rutin, tampilannya mirip Google Calendar (tema gelap).
Dipakai oleh admin saja, berjalan di komputer sendiri dan dibuka lewat browser.

## Fitur

Tata letak dan cara pakainya mengikuti aplikasi kalender pada umumnya (Google Calendar), dengan nama dan ikon sendiri.

- **Buat acara**: tombol **Buat**, klik jam kosong di grid (langsung terisi tanggal dan jamnya), atau klik ruang
  kosong di tampilan bulan. Isi judul, tanggal, jam mulai–selesai, tutor, dan ruang.
- **Ulangi** (jadwal rutin): Tidak berulang / Setiap hari / Setiap minggu pada hari … / Setiap hari kerja
  (Senin–Jumat) / Pilih hari sendiri. Jadwal rutin otomatis berlanjut ke minggu, bulan, dan tahun berikutnya.
- **Klik acara** untuk melihat detail (waktu, pola ulang, tutor, ruang), lalu **ubah** (ikon pensil) atau **hapus**
  (ikon tempat sampah). Untuk acara berulang ada pilihan seperti di kalender:
  **Acara ini** saja, **Acara ini dan berikutnya**, atau **Semua acara**. Acara yang sudah lewat tidak ikut berubah
  bila memilih "ini dan berikutnya".
- **Tanggal merah otomatis libur**: libur nasional dan cuti bersama Indonesia **2026 dan 2027** sudah terisi dan
  tampil di baris atas tiap hari. Jadwal rutin tidak diadakan di tanggal itu; acara sekali yang sengaja dibuat di hari
  libur tetap ada. Libur sendiri (misal libur semester) bisa ditambah atau dihapus di sidebar.
- **Tampilan Hari / Minggu / Bulan / Jadwal** (menu kanan atas). Pilihan terakhir diingat.
  - Hari dan Minggu: grid 24 jam yang bisa digulir (langsung ke sekitar jam sekarang), acara bertumpuk ditaruh
    berdampingan, garis penanda jam sekarang, zona waktu di pojok.
  - Bulan: sampai 3 acara per tanggal ("N lainnya" bila lebih).
  - Jadwal: daftar acara 30 hari mulai tanggal terpilih.
- **Sidebar**: tombol menu (☰) membuka/menutup sidebar. Isinya kalender kecil (rentang yang tampil diberi latar),
  daftar **Jadwal rutin** yang bisa dicentang untuk menampilkan/menyembunyikan di kalender, dan daftar hari libur.
- **Pintasan keyboard**: `T` hari ini, `J`/`N` berikutnya, `K`/`P` sebelumnya, `D` hari, `W` minggu, `M` bulan,
  `A` jadwal, `C` buat acara.
- **HP**: sidebar menjadi laci dari kiri, Hari/Minggu tampil sebagai daftar per hari, bulan menampilkan jumlah les
  per tanggal, dan tombol **+** di kanan bawah untuk membuat acara.

## Cara menjalankan

Aplikasi ini berjalan di komputer sendiri (Windows, macOS, atau Linux) dan dibuka lewat browser.
Tidak perlu internet, akun, atau database terpisah.

### 1. Pasang yang dibutuhkan (sekali saja)

- **Go 1.23 atau lebih baru**: unduh dari https://go.dev/dl/ lalu pasang seperti biasa.
  Cek dengan membuka terminal (Windows: PowerShell) dan mengetik `go version`.
- **Git** (opsional, untuk mengambil proyek): https://git-scm.com/downloads.
  Tanpa Git, unduh ZIP dari halaman GitHub proyek ini (tombol **Code → Download ZIP**) lalu ekstrak.

### 2. Ambil proyeknya

```powershell
git clone https://github.com/Huntbase/projek-les.git
cd projek-les
```

(Bila memakai ZIP: buka terminal di folder hasil ekstrak, mis. `cd Downloads\projek-les-main`.)

### 3. Jalankan

```powershell
go run .
```

Pertama kali, Go mengunduh pustaka SQLite (butuh internet sekali saja, sekitar satu menit).
Bila muncul tulisan `Jadwal Les berjalan di http://127.0.0.1:8080`, buka alamat itu di browser.

- Data tersimpan di berkas `jadwal.db` di folder proyek (dibuat otomatis).
- Berhenti: tekan `Ctrl+C` di terminal. Data tetap tersimpan.
- Menjalankan lagi besok: buka terminal di folder proyek, ketik `go run .` lagi.

### Pilihan tambahan

Ganti port atau letak berkas data:

```powershell
go run . -alamat 127.0.0.1:9000 -db "D:\data\jadwal.db"
```

Bila muncul pesan `address already in use` / `Only one usage of each socket address`, port 8080 sedang dipakai
program lain: pakai `-alamat 127.0.0.1:9000` lalu buka http://127.0.0.1:9000.

### Membuat program siap pakai (tanpa Go)

```powershell
go build -o les.exe .
```

Hasilnya satu berkas `les.exe` (di macOS/Linux: `go build -o les .` lalu jalankan `./les`). Berkas itu bisa disalin ke
komputer lain dan dijalankan dengan klik dua kali, tanpa memasang Go. Data tersimpan di `jadwal.db` di folder tempat
program dijalankan.

## Menjalankan uji

```powershell
go test -v ./...
```

`les_test.go` memeriksa: les rutin melewati libur, akhir pekan, dan tanggal yang dibatalkan (acara sekali di hari
libur tetap ada), berlanjut ke tahun berikutnya dan berhenti pada tanggalnya, ubah/hapus "acara ini", "ini dan
berikutnya" dan "semua acara", pembaruan database versi sebelumnya, les bertumpuk dibagi lajur, rentang dan judul tiap tampilan, tulisan pola hari ("Sen–Jum"),
isian yang ditolak, libur yang dihapus tidak muncul lagi, formulir dari situs lain ditolak, dan keempat tampilan terbuka.

## Isi folder

| Berkas | Isi |
|---|---|
| `data.go` | Database SQLite (tabel `rutin`, `batal`, `libur`), ubah/hapus acara, dan perhitungan acara per hari. |
| `libur.go` | Daftar tanggal merah 2026–2027. |
| `main.go` | Server web: tampilan Hari/Minggu/Bulan, kalender kecil, dan formulir. |
| `halaman.html` | Tampilan halaman dan sedikit JavaScript untuk dialog (ikut tertanam di program saat di-build). |
| `les_test.go` | Uji. |
| `jadwal.db` | Data Anda (dibuat otomatis, jangan dihapus). |

## Database: SQLite

Satu tempat les, satu admin, satu komputer: SQLite sudah lebih dari cukup. Tidak perlu memasang server database,
seluruh data ada di satu berkas `jadwal.db`. Cadangan cukup dengan menyalin berkas itu (saat aplikasi mati).
Gratis, tanpa akun.

Les rutin **tidak** disimpan satu per satu; yang disimpan hanya aturannya (hari, jam, mulai, berhenti) dan tanggal
yang dibatalkan. Les per tanggal dihitung saat halaman dibuka, jadi jadwal tidak pernah "habis".

## Batasan yang perlu diketahui

- Belum ada **cek bentrok** tutor/ruang: acara yang bertumpuk tetap disimpan dan tampil berdampingan.
- Belum bisa geser (drag) acara dengan mouse, acara seharian, pengingat, atau warna pilihan sendiri.
- Saat ubah "Semua acara", tanggal mulai rangkaian tetap; untuk memindah mulai tanggal tertentu pakai
  "Acara ini dan berikutnya".
- Data versi lama (`les.db`) tidak dipakai dan tidak diubah; versi baru memakai `jadwal.db`.
- **Tanpa login.** Aman karena server hanya bisa dibuka dari komputer ini (`127.0.0.1`). Jangan jalankan dengan
  `-alamat 0.0.0.0:...` atau di-online-kan sebelum ditambah login.
- Waktu memakai zona waktu komputer.
- **Tanggal merah 2028 dan seterusnya belum ada.** Tambahkan sendiri lewat "Hari libur" setelah pemerintah
  mengumumkan SKB 3 Menteri. Daftar 2027 diambil dari berita SKB; sebaiknya dicocokkan sekali dengan dokumen resminya.
