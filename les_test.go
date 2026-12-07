package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tg(s string) time.Time {
	t, err := tglLokal(s)
	if err != nil {
		panic(err)
	}
	return t
}

const senJum = 1<<time.Monday | 1<<time.Tuesday | 1<<time.Wednesday | 1<<time.Thursday | 1<<time.Friday

func TestSusunMelewatiLiburDanAkhirPekan(t *testing.T) {
	besok := tg("2026-12-26")
	rs := []Rutin{
		{ID: 1, Nama: "Mat", Ulang: true, Hari: senJum, JamMulai: 15 * 60, Durasi: 90, Dari: tg("2026-12-22")},
		// acara sekali yang sengaja dibuat di hari libur tetap tampil
		{ID: 2, Nama: "Tambahan", Hari: 1 << time.Friday, JamMulai: 9 * 60, Durasi: 60, Dari: tg("2026-12-25"), Sampai: &besok},
	}
	libur := map[string]string{"2026-12-24": "Cuti bersama", "2026-12-25": "Natal"}
	batal := map[kunciBatal]bool{{1, "2026-12-23"}: true}
	// 21–27 Des 2026: Senin 21 sebelum mulai, Rabu 23 dibatalkan, 24–25 libur, 26–27 akhir pekan → Selasa 22 saja,
	// ditambah acara sekali Jumat 25.
	hari := susun(rs, libur, batal, tg("2026-12-21"), 7)
	var ada []string
	for _, ss := range hari {
		for _, s := range ss {
			ada = append(ada, s.Awal.Format("2006-01-02 15:04")+"-"+s.Akhir.Format("15:04"))
		}
	}
	if got := strings.Join(ada, ","); got != "2026-12-22 15:00-16:30,2026-12-25 09:00-10:00" {
		t.Fatal(got)
	}
}

func TestSusunBerlanjutTahunDepanDanBerhenti(t *testing.T) {
	sampai := tg("2027-01-06")
	rs := []Rutin{{ID: 1, Ulang: true, Hari: 1 << time.Tuesday, JamMulai: 600, Durasi: 60, Dari: tg("2026-01-06"), Sampai: &sampai}}
	hari := susun(rs, nil, nil, tg("2026-12-28"), 14) // Selasa 29 Des ada, Selasa 5 Jan ada, Selasa 12 Jan sudah berhenti
	n := 0
	for _, ss := range hari {
		n += len(ss)
	}
	if n != 2 || len(hari[1]) != 1 || len(hari[8]) != 1 {
		t.Fatalf("dapat %d sesi", n)
	}
}

func TestBagiLajur(t *testing.T) {
	j := func(h, m int) time.Time { return time.Date(2026, 12, 8, h, m, 0, 0, time.Local) }
	ss := []Sesi{
		{Awal: j(9, 0), Akhir: j(10, 0)},
		{Awal: j(9, 30), Akhir: j(11, 0)},
		{Awal: j(10, 0), Akhir: j(10, 30)}, // lajur 0 sudah kosong lagi
		{Awal: j(11, 0), Akhir: j(12, 0)},  // bersambung saja: grup baru, satu lajur
	}
	k := bagiLajur(ss)
	want := [][2]int{{0, 2}, {1, 2}, {0, 2}, {0, 1}}
	for i, w := range want {
		if k[i].Lajur != w[0] || k[i].Lajurs != w[1] {
			t.Fatalf("kartu %d: lajur %d/%d, mau %d/%d", i, k[i].Lajur, k[i].Lajurs, w[0], w[1])
		}
	}
}

func TestRentangDanJudul(t *testing.T) {
	cases := []struct {
		lihat, tgl, awal string
		n                int
		judul            string
	}{
		{lHari, "2026-12-08", "2026-12-08", 1, "Selasa, 8 Desember 2026"},
		{lMinggu, "2026-12-08", "2026-12-07", 7, "7 – 13 Desember 2026"},
		{lMinggu, "2026-12-02", "2026-11-30", 7, "30 Nov – 6 Des 2026"},
		{lMinggu, "2026-12-31", "2026-12-28", 7, "28 Des 2026 – 3 Jan 2027"},
		{lBulan, "2026-12-08", "2026-11-30", 35, "Desember 2026"}, // 1 Des Selasa, 31 Des Kamis → 5 minggu
		{lBulan, "2026-08-15", "2026-07-27", 42, "Agustus 2026"},  // 1 Agu Sabtu, 31 Agu Senin → 6 minggu
		{lBulan, "2027-02-10", "2027-02-01", 28, "Februari 2027"}, // 1 Feb 2027 Senin, 28 hari → 4 minggu
	}
	for _, c := range cases {
		awal, n, _, _ := rentang(c.lihat, tg(c.tgl))
		if awal.Format(fTgl) != c.awal || n != c.n || judul(c.lihat, awal, n) != c.judul {
			t.Errorf("%s %s: %s %d %q", c.lihat, c.tgl, awal.Format(fTgl), n, judul(c.lihat, awal, n))
		}
	}
}

func TestPolaHari(t *testing.T) {
	for mask, want := range map[int]string{
		senJum:                             "Sen–Jum",
		1<<time.Monday | 1<<time.Wednesday: "Sen, Rab",
		1<<time.Saturday | 1<<time.Sunday:  "Sab, Min",
		1<<7 - 1:                           "Setiap hari",
	} {
		if got := polaHari(mask); got != want {
			t.Errorf("%b: %q, mau %q", mask, got, want)
		}
	}
}

// jumlahPada menghitung acara yang tampil pada satu tanggal.
func jumlahPada(t *testing.T, db *DB, tgl string) []Sesi {
	t.Helper()
	rs, err := db.SemuaRutin()
	if err != nil {
		t.Fatal(err)
	}
	batal, err := db.SemuaBatal()
	if err != nil {
		t.Fatal(err)
	}
	return susun(rs, nil, batal, tg(tgl), 1)[0]
}

func TestDatabase(t *testing.T) {
	berkas := filepath.Join(t.TempDir(), "uji.db")
	db, err := Buka(berkas)
	if err != nil {
		t.Fatal(err)
	}
	ls, _ := db.SemuaLibur()
	if len(ls) != len(liburAwal) {
		t.Fatalf("libur awal %d, mau %d", len(ls), len(liburAwal))
	}
	// Libur yang dihapus tidak muncul lagi saat aplikasi dibuka ulang.
	if err := db.HapusLibur(tg("2026-12-25")); err != nil {
		t.Fatal(err)
	}
	salah := []Rutin{
		{Nama: "  ", Ulang: true, Hari: senJum, JamMulai: 900, Durasi: 90, Dari: tg("2026-12-01")},
		{Nama: "Mat", Ulang: true, Hari: 0, JamMulai: 900, Durasi: 90, Dari: tg("2026-12-01")},
		{Nama: "Mat", Ulang: true, Hari: senJum, JamMulai: 23 * 60, Durasi: 90, Dari: tg("2026-12-01")},
		{Nama: "Mat", Ulang: true, Hari: senJum, JamMulai: 900, Durasi: 0, Dari: tg("2026-12-01")},
	}
	for _, r := range salah {
		if _, err := db.TambahRutin(r); err == nil {
			t.Fatalf("isian salah diterima: %+v", r)
		}
	}
	if _, err := db.TambahRutin(Rutin{Nama: " Mat ", Tutor: "Bu Sari", Ulang: true, Hari: senJum, JamMulai: 900, Durasi: 90, Dari: tg("2026-12-01")}); err != nil {
		t.Fatal(err)
	}
	db.Close()

	db, err = Buka(berkas)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ls, _ = db.SemuaLibur()
	if len(ls) != len(liburAwal)-1 {
		t.Fatalf("libur setelah buka ulang %d", len(ls))
	}
	rs, _ := db.SemuaRutin()
	if len(rs) != 1 || rs[0].Nama != "Mat" || !rs[0].Ulang || rs[0].Sampai != nil || !rs[0].Dari.Equal(tg("2026-12-01")) {
		t.Fatalf("%+v", rs)
	}
}

func TestUbahDanHapusAcaraBerulang(t *testing.T) {
	db, err := Buka(filepath.Join(t.TempDir(), "uji.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mat := Rutin{Nama: "Mat", Ulang: true, Hari: senJum, JamMulai: 900, Durasi: 90, Dari: tg("2026-12-01")}
	id, err := db.TambahRutin(mat)
	if err != nil {
		t.Fatal(err)
	}

	// Ubah hanya acara Selasa 8 Des: jadi jam 16:00, acara lain tetap 15:00.
	ubah := mat
	ubah.ID, ubah.JamMulai, ubah.Dari = id, 960, tg("2026-12-08")
	if err := db.UbahAcara(ubah, tg("2026-12-08"), lingkupIni); err != nil {
		t.Fatal(err)
	}
	if s := jumlahPada(t, db, "2026-12-08"); len(s) != 1 || s[0].Awal.Hour() != 16 || s[0].Ulang {
		t.Fatalf("8 Des: %+v", s)
	}
	if s := jumlahPada(t, db, "2026-12-09"); len(s) != 1 || s[0].Awal.Hour() != 15 {
		t.Fatalf("9 Des: %+v", s)
	}

	// Ubah semua acara: judul baru, tanggal mulai rangkaian tetap 1 Des.
	semua := mat
	semua.ID, semua.Nama, semua.Dari = id, "Matematika", tg("2026-12-09")
	if err := db.UbahAcara(semua, tg("2026-12-09"), lingkupSemua); err != nil {
		t.Fatal(err)
	}
	if s := jumlahPada(t, db, "2026-12-02"); len(s) != 1 || s[0].Nama != "Matematika" {
		t.Fatalf("2 Des setelah ubah semua: %+v", s)
	}

	// Hapus acara Kamis 10 Des saja.
	if err := db.HapusAcara(id, tg("2026-12-10"), lingkupIni); err != nil {
		t.Fatal(err)
	}
	if s := jumlahPada(t, db, "2026-12-10"); len(s) != 0 {
		t.Fatalf("10 Des masih ada: %+v", s)
	}

	// Ubah mulai Senin 14 Des dan seterusnya: pindah ke Sabtu saja; sebelum 14 Des tetap Sen–Jum.
	lanjut := mat
	lanjut.ID, lanjut.Nama, lanjut.Hari, lanjut.Dari = id, "Mat Sabtu", 1<<time.Saturday, tg("2026-12-14")
	if err := db.UbahAcara(lanjut, tg("2026-12-14"), lingkupBerikutnya); err != nil {
		t.Fatal(err)
	}
	if s := jumlahPada(t, db, "2026-12-11"); len(s) != 1 || s[0].Nama != "Matematika" {
		t.Fatalf("11 Des: %+v", s)
	}
	if s := jumlahPada(t, db, "2026-12-14"); len(s) != 0 {
		t.Fatalf("14 Des (Senin) masih ada: %+v", s)
	}
	sabtu := jumlahPada(t, db, "2026-12-19")
	if len(sabtu) != 1 || sabtu[0].Nama != "Mat Sabtu" {
		t.Fatalf("19 Des: %+v", sabtu)
	}

	// Hapus semua acara rangkaian lama: acara 8 Des yang sudah dipisah tetap ada.
	if err := db.HapusAcara(id, tg("2026-12-02"), lingkupSemua); err != nil {
		t.Fatal(err)
	}
	if s := jumlahPada(t, db, "2026-12-02"); len(s) != 0 {
		t.Fatalf("2 Des masih ada: %+v", s)
	}
	if s := jumlahPada(t, db, "2026-12-08"); len(s) != 1 {
		t.Fatalf("acara 8 Des ikut terhapus: %+v", s)
	}
	if err := db.HapusAcara(id, tg("2026-12-02"), lingkupSemua); err == nil {
		t.Fatal("hapus acara yang sudah tidak ada diterima")
	}

	// Hapus "acara ini dan berikutnya" pada acara pertama = hapus semua.
	if err := db.HapusAcara(sabtu[0].ID, tg("2026-12-19"), lingkupBerikutnya); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Ambil(sabtu[0].ID); err == nil {
		t.Fatal("rangkaian Sabtu masih ada")
	}
}

func TestDatabaseVersiLama(t *testing.T) {
	// Database dari versi sebelumnya (tanpa kolom ulang) diperbarui otomatis; jadwalnya tetap berulang.
	berkas := filepath.Join(t.TempDir(), "lama.db")
	db, err := Buka(berkas)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE batal; ALTER TABLE rutin DROP COLUMN ulang; PRAGMA user_version = 1;
INSERT INTO rutin(nama, hari, jam_mulai, durasi, dari) VALUES ('Lama', 62, 900, 90, '2026-12-01');`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = Buka(berkas)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if s := jumlahPada(t, db, "2026-12-08"); len(s) != 1 || !s[0].Ulang {
		t.Fatalf("%+v", s)
	}
}

func TestHalamanDanFormulir(t *testing.T) {
	db, err := Buka(filepath.Join(t.TempDir(), "uji.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &aplikasi{db}

	kirim := func(h http.HandlerFunc, nilai url.Values, situs string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/", strings.NewReader(nilai.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", situs)
		w := httptest.NewRecorder()
		satuSitus(h)(w, r)
		return w
	}
	isi := url.Values{"nama": {"Bahasa Inggris"}, "tutor": {"Bu Rina"}, "ulang": {"pilih"}, "hari": {"1", "3"},
		"tanggal": {"2026-12-01"}, "mulai": {"16:00"}, "selesai": {"17:30"}, "kembali": {"/?lihat=minggu&tgl=2026-12-08"}}
	if w := kirim(a.buatAcara, isi, "cross-site"); w.Code != http.StatusForbidden {
		t.Fatalf("formulir dari situs lain: %d", w.Code)
	}
	w := kirim(a.buatAcara, isi, "same-origin")
	if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "pesan=") ||
		!strings.HasPrefix(w.Header().Get("Location"), "/?") {
		t.Fatalf("%d %s", w.Code, w.Header().Get("Location"))
	}
	isi.Set("kembali", "https://situs-lain.example/")
	isi.Set("selesai", "15:00") // selesai sebelum mulai
	if loc := kirim(a.buatAcara, isi, "same-origin").Header().Get("Location"); !strings.HasPrefix(loc, "/?") || !strings.Contains(loc, "galat=") {
		t.Fatalf("diarahkan ke luar atau tanpa galat: %s", loc)
	}
	// acara sekali yang selesai tepat tengah malam
	sekali := url.Values{"nama": {"Malam"}, "ulang": {"sekali"}, "tanggal": {"2026-12-08"}, "mulai": {"22:00"}, "selesai": {"00:00"}}
	if loc := kirim(a.buatAcara, sekali, "same-origin").Header().Get("Location"); !strings.Contains(loc, "pesan=") {
		t.Fatalf("acara sampai tengah malam ditolak: %s", loc)
	}

	for _, lihat := range []string{"hari", "minggu", "bulan", "jadwal"} {
		r := httptest.NewRequest("GET", "/?lihat="+lihat+"&tgl=2026-12-07", nil)
		w := httptest.NewRecorder()
		a.halaman(w, r)
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, "Bahasa Inggris") || !strings.Contains(body, `data-pola="Setiap minggu pada hari Senin, Rabu"`) {
			t.Fatalf("%s: %d\n%s", lihat, w.Code, body[:min(len(body), 400)])
		}
	}
}
