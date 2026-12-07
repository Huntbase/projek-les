# Jadwal Les

Aplikasi sederhana untuk mengatur jadwal les kelas kelompok dan memindah jadwal (reschedule).
Dipakai oleh admin saja, berjalan di komputer sendiri dan dibuka lewat browser.

## Fitur versi pertama

- **Kelas**: nama kelas, tutor, ruang (contoh: "Matematika SMP A", "Bu Sari", "Ruang 1").
- **Sesi les**: tanggal, jam mulai, durasi; bisa langsung diulang tiap minggu (misal 12 kali = satu semester).
- **Pindah jadwal**: klik kartu les, pilih tanggal baru, lalu pilih jam dari daftar **jam kosong** (tiap 30 menit,
  07:00 sampai les selesai paling lambat 21:00). Jam yang bentrok dengan tutor atau ruang dicoret dan tidak bisa dipilih.
  Durasi tetap sama. Jadwal awal tetap dicatat ("↻ dipindah dari …"); bila dikembalikan ke jadwal awal, tanda itu hilang.
- **Cek bentrok** otomatis saat menambah atau memindah sesi: ditolak bila **tutor yang sama** atau **ruang yang sama**
  sudah dipakai di jam itu. Pesan menyebut kelas mana yang bentrok. Sesi yang hanya bersambung
  (10:00–11:00 lalu 11:00–12:00) tidak dianggap bentrok. Penulisan huruf besar/kecil tidak berpengaruh ("bu sari" = "Bu Sari").
- Bila menambah sesi berulang dan satu minggu saja bentrok, **tidak ada** sesi yang disimpan (tidak tersimpan setengah).
- **Hapus sesi** yang salah input.
- **Jadwal rutin**: les tetap tiap minggu, misalnya **Senin–Jumat jam 15:00, 90 menit**, mulai tanggal tertentu.
  Sesinya dibuat otomatis untuk setahun ke depan dan terus bergulir sendiri tiap kali halaman dibuka
  (ganti minggu, bulan, tahun tanpa perlu diisi ulang). Bila ada satu saja yang bentrok, jadwal rutin ditolak.
  Satu sesi rutin tetap bisa dipindah atau dihapus tanpa mengubah minggu lain. Tombol **Hentikan** mengakhiri
  jadwal rutin mulai tanggal tertentu (sesi sebelumnya tetap ada).
- **Tanggal merah otomatis libur**: libur nasional dan cuti bersama Indonesia **2026 dan 2027** sudah terisi.
  Les rutin (dan sesi yang diulang beberapa minggu) di tanggal itu otomatis tidak diadakan, dan harinya ditandai
  "Libur · nama hari raya". Sesi satuan yang sengaja dibuat di hari libur tetap disimpan.
  Admin bisa menambah libur sendiri (misal libur semester) atau menghapus libur; bila libur dihapus dan les yang
  kembali ternyata bentrok, kartunya ditandai **"Bentrok · pindahkan"** agar dipindah.
- **Pilihan tampilan Hari / Minggu / Bulan** (tombol di kanan atas), seperti aplikasi kalender. Pilihan terakhir diingat.
  Tampilan bulan menampilkan sampai 3 les per tanggal ("+N lagi" bila lebih); klik tanggalnya untuk membuka tampilan hari.
  Di HP tampilan bulan cukup menunjukkan jumlah les per tanggal.
- **Tampilan menyesuaikan lebar layar** (warna per kelas, hari ini ditandai):
  - HP (di bawah 760px): deretan hari di atas, daftar les per hari, panel pindah jadwal muncul dari bawah layar.
  - Tablet (760–899px): satu baris per hari dengan kartu berjajar; panel pindah jadwal muncul dari bawah.
  - Laptop/komputer (900px ke atas): **grid jam seperti kalender**: tujuh kolom hari, baris per jam (07:00–21:00,
    melebar bila ada les di luar jam itu), kartu les setinggi durasinya, les yang jamnya bertumpuk ditaruh berdampingan,
    garis merah penanda jam sekarang, dan hari libur di baris atas. Panel pindah jadwal muncul di tengah layar.
  - Layar 1000px ke atas: **sidebar kiri** berisi kalender bulan kecil dan semua formulir. Sidebar tetap terlihat saat
    kalender digulir dan bisa digulir sendiri. Kalender kecil selalu 6 baris; hari ini berupa lingkaran muda dan tanggal
    yang dipilih lingkaran penuh. Klik tanggal mana pun untuk membukanya; panah ‹ › hanya mengganti bulan kalender kecil
    tanpa mengubah tampilan besar (tanggal merah berwarna merah).

## Database: SQLite

Rekomendasi: **SQLite**. Alasannya:

- Satu tempat les, satu admin, semua di satu komputer: SQLite sudah lebih dari cukup (kuat sampai jutaan baris).
- Tidak perlu memasang atau menjalankan server database. Seluruh data ada di **satu berkas** `les.db`.
- Cadangan cukup dengan menyalin berkas `les.db` (saat aplikasi sedang mati) ke flashdisk atau Google Drive.
- Gratis, tanpa akun, tanpa biaya.

Kapan pindah ke **PostgreSQL**: bila nanti aplikasi harus online dan dipakai banyak orang sekaligus
(tutor dan orang tua login dari HP), atau ada beberapa cabang. Karena kodenya memakai SQL biasa, pindahnya tidak berat.

## Cara menjalankan

Butuh Go 1.22 atau lebih baru (cek dengan `go version`).

```powershell
cd "E:\Web-Dasar\Projek Les"
go run .
```

Lalu buka **http://127.0.0.1:8080** di browser. Berhenti: tekan `Ctrl+C` di terminal.

Pertama kali jalan, berkas `les.db` dibuat otomatis di folder ini. Pilihan tambahan:

```powershell
go run . -alamat 127.0.0.1:9000 -db "D:\data\les.db"
```

Membuat satu berkas program `les.exe` (bisa dijalankan tanpa Go, cukup klik dua kali):

```powershell
go build -o les.exe .
```

## Menjalankan uji

```powershell
go test -v ./...
```

Uji ada di `jadwal_test.go` dan memeriksa: bentrok tutor, bentrok ruang, sesi bersambung boleh, sesi berulang
"semua atau tidak sama sekali", pindah jadwal (ditolak bila bentrok dan data tidak berubah, durasi tetap,
jadwal awal tercatat), isian tidak sah, perhitungan hari Senin, pembagian sesi per hari, daftar jam kosong, dan kembali ke jadwal awal.
`rutin_test.go` memeriksa: rutin Senin–Jumat melewati Natal, bergulir sampai tahun berikutnya, rutin bentrok ditolak,
hapus/pindah/hentikan sesi rutin, tambah/hapus libur, sesi berulang melewati libur, dan pembaruan database lama.

## Isi folder

| Berkas | Isi |
|---|---|
| `jadwal.go` | Database (tabel `kelas` dan `sesi`), tambah/pindah/hapus sesi, dan **cek bentrok**. |
| `rutin.go` | Jadwal rutin yang bergulir otomatis dan daftar hari libur (termasuk tanggal merah 2026–2027). |
| `main.go` | Server web: halaman dan formulir. |
| `halaman.html` | Tampilan halaman (ikut tertanam di program saat di-build). |
| `jadwal_test.go` | Uji logika jadwal dan bentrok. |
| `rutin_test.go` | Uji jadwal rutin dan hari libur. |
| `les.db` | Data Anda (dibuat otomatis, jangan dihapus). |

## Batasan yang perlu diketahui

- **Tanpa login.** Aman karena server hanya bisa dibuka dari komputer ini (`127.0.0.1`). Jangan jalankan dengan
  `-alamat 0.0.0.0:...` atau di-online-kan sebelum ditambah login.
- Belum ada data siswa per kelas, jadi bentrok **siswa** (satu siswa ikut dua kelas di jam sama) belum dicek.
- Data kelas belum bisa diubah atau dihapus setelah dibuat.
- Waktu memakai zona waktu komputer.
- **Tanggal merah 2028 dan seterusnya belum ada.** Tambahkan sendiri lewat kotak "Hari libur" setelah pemerintah
  mengumumkan SKB 3 Menteri (biasanya sekitar September tahun sebelumnya). Daftar 2027 diambil dari berita SKB;
  sebaiknya dicocokkan sekali dengan dokumen resminya.
- Database lama otomatis diperbarui saat aplikasi pertama kali dibuka; tetap salin `les.db` sebagai cadangan dulu.
