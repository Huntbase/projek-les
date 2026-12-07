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

Butuh Go 1.22 atau lebih baru (cek dengan `go version`).

```powershell
cd "E:\Web-Dasar\Projek Les"
go run .
```

Lalu buka **http://127.0.0.1:8080** di browser. Berhenti: tekan `Ctrl+C` di terminal.

Pertama kali jalan, berkas `jadwal.db` dibuat otomatis di folder ini. Pilihan tambahan:

```powershell
go run . -alamat 127.0.0.1:9000 -db "D:\data\jadwal.db"
```

Membuat satu berkas program `les.exe` (bisa dijalankan tanpa Go, cukup klik dua kali):

```powershell
go build -o les.exe .
```

## Menjalankan uji

```powershell
go test -v ./...
```

`les_test.go` memeriksa: les rutin melewati libur, akhir pekan, dan tanggal yang dibatalkan (acara sekali di hari
libur tetap ada), berlanjut ke tahun berikutnya dan berhenti pada tanggalnya, ubah/hapus "acara ini", "ini dan
berikutnya" dan "semua acara", pembaruan database versi sebelumnya, les bertumpuk dibagi lajur, rentang dan judul tiap tampilan, tulisan pola hari ("Sen–Jum"),
isian yang ditolak, libur yang dihapus tidak muncul lagi, formulir dari situs lain ditolak, dan ketiga tampilan terbuka.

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
