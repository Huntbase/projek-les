package main

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func tglUji(s string) time.Time {
	t, err := time.ParseInLocation(fTgl, s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

// sesiTgl mengembalikan status sesi rutin per tanggal ("" aktif, "libur", ...).
func sesiRutin(t *testing.T, db *DB) map[string]string {
	t.Helper()
	rows, err := db.Query(`SELECT tanggal_rutin, status FROM sesi WHERE rutin_id IS NOT NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var d, s string
		rows.Scan(&d, &s)
		out[d] = s
	}
	return out
}

func TestRutinSeninJumatDanLibur(t *testing.T) {
	db := bukaUji(t)
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	// Minggu Natal 2026: Kamis 24 (cuti bersama) dan Jumat 25 Des (Natal) sudah terisi sebagai libur.
	if err := db.TambahRutin(mtk, HariKerja, "15:00", 90*time.Minute, tglUji("2026-12-21")); err != nil {
		t.Fatal(err)
	}
	s := sesiRutin(t, db)
	harap := map[string]string{"2026-12-21": "", "2026-12-22": "", "2026-12-23": "", "2026-12-24": stLibur, "2026-12-25": stLibur, "2026-12-28": ""}
	for d, st := range harap {
		if got, ada := s[d]; !ada || got != st {
			t.Errorf("%s: status %q ada=%v, seharusnya %q", d, got, ada, st)
		}
	}
	for _, d := range []string{"2026-12-26", "2026-12-27", "2026-12-20"} { // Sabtu, Minggu, sebelum mulai
		if _, ada := s[d]; ada {
			t.Errorf("%s seharusnya tidak ada les", d)
		}
	}

	// Yang tampil di kalender: Sen–Rab saja, jam 15:00–16:30.
	tampil, _ := db.SesiAntara(tglUji("2026-12-21"), tglUji("2026-12-28"))
	if len(tampil) != 3 || !tampil[0].Selesai.Equal(jamUji("2026-12-21 16:30")) {
		t.Fatalf("seharusnya 3 sesi tampil (Sen–Rab), dapat %d", len(tampil))
	}

	// Bergulir terus: melihat jauh ke depan (2028) membuat sesinya juga.
	if err := db.Lengkapi(tglUji("2028-03-10")); err != nil {
		t.Fatal(err)
	}
	if st, ada := sesiRutin(t, db)["2028-03-06"]; !ada || st != "" { // Senin
		t.Fatalf("sesi Senin 6 Mar 2028 seharusnya dibuat, ada=%v status=%q", ada, st)
	}
	// Libur 2027 dari daftar awal: Idulfitri 10 Mar 2027.
	if st := sesiRutin(t, db)["2027-03-10"]; st != stLibur {
		t.Fatalf("10 Mar 2027 (Idulfitri) seharusnya libur, dapat %q", st)
	}
}

func TestSesiBerulangMelewatiLibur(t *testing.T) {
	db := bukaUji(t)
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	// Kamis 10, 17, 24 (cuti bersama Natal), 31 Des 2026: yang 24 dilewati.
	if err := db.TambahSesi(mtk, jamUji("2026-12-10 15:00"), time.Hour, 4); err != nil {
		t.Fatal(err)
	}
	if n := len(semuaSesi(t, db)); n != 3 {
		t.Fatalf("seharusnya 3 sesi (24 Des libur), ada %d", n)
	}
	// Sesi sekali di hari libur tetap boleh (sengaja).
	if err := db.TambahSesi(mtk, jamUji("2026-12-25 09:00"), time.Hour, 1); err != nil {
		t.Fatal(err)
	}
	if n := len(semuaSesi(t, db)); n != 4 {
		t.Fatalf("sesi sekali di hari libur seharusnya tersimpan, ada %d", n)
	}
}

func TestRutinDitolakBilaBentrok(t *testing.T) {
	db := bukaUji(t)
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	ipa := kelasUji(t, db, "IPA", "Bu Sari", "Ruang 2")
	if err := db.TambahRutin(mtk, HariKerja, "15:00", 90*time.Minute, tglUji("2027-01-04")); err != nil {
		t.Fatal(err)
	}
	harusBentrok(t, db.TambahRutin(ipa, 1<<time.Wednesday, "16:00", time.Hour, tglUji("2027-01-04")), "tutor")
	var n int
	db.QueryRow(`SELECT count(*) FROM rutin`).Scan(&n)
	if n != 1 {
		t.Fatalf("jadwal rutin yang bentrok tidak boleh tersimpan, ada %d", n)
	}
	// Sabtu tidak bentrok dengan Sen–Jum.
	if err := db.TambahRutin(ipa, 1<<time.Saturday, "15:00", time.Hour, tglUji("2027-01-04")); err != nil {
		t.Fatal(err)
	}
}

func TestRutinHapusPindahHentikan(t *testing.T) {
	db := bukaUji(t)
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	db.TambahRutin(mtk, HariKerja, "15:00", time.Hour, tglUji("2027-01-04"))
	sesiPada := func(d string) Sesi {
		s, _ := db.SesiAntara(tglUji(d), tglUji(d).AddDate(0, 0, 1))
		if len(s) != 1 {
			t.Fatalf("%s: seharusnya 1 sesi tampil, ada %d", d, len(s))
		}
		return s[0]
	}

	// Hapus satu sesi rutin: hilang dari kalender dan tidak dibuat lagi.
	if err := db.HapusSesi(sesiPada("2027-01-06").ID); err != nil {
		t.Fatal(err)
	}
	db.Exec(`UPDATE rutin SET dibuat_sampai = '2027-01-01'`) // paksa dibuat ulang
	db.Lengkapi(tglUji("2027-02-01"))
	if s, _ := db.SesiAntara(tglUji("2027-01-06"), tglUji("2027-01-07")); len(s) != 0 {
		t.Fatal("sesi rutin yang dihapus muncul lagi")
	}

	// Pindah satu sesi rutin ke Sabtu: tetap satu sesi untuk Kamis itu, tidak dobel.
	if err := db.PindahSesi(sesiPada("2027-01-07").ID, jamUji("2027-01-09 10:00")); err != nil {
		t.Fatal(err)
	}
	db.Exec(`UPDATE rutin SET dibuat_sampai = '2027-01-01'`)
	db.Lengkapi(tglUji("2027-02-01"))
	if s, _ := db.SesiAntara(tglUji("2027-01-07"), tglUji("2027-01-08")); len(s) != 0 {
		t.Fatal("sesi yang dipindah dibuat ulang di tanggal asalnya")
	}
	sesiPada("2027-01-09")

	// Hentikan mulai 18 Jan: sesi 18 Jan dst. hilang, sebelumnya tetap.
	var id int64
	db.QueryRow(`SELECT id FROM rutin`).Scan(&id)
	if err := db.HentikanRutin(id, tglUji("2027-01-18")); err != nil {
		t.Fatal(err)
	}
	db.Lengkapi(tglUji("2027-06-01"))
	if s, _ := db.SesiAntara(tglUji("2027-01-18"), tglUji("2027-06-01")); len(s) != 0 {
		t.Fatalf("setelah dihentikan masih ada %d sesi", len(s))
	}
	sesiPada("2027-01-15")
}

func TestTambahHapusLibur(t *testing.T) {
	db := bukaUji(t)
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	ing := kelasUji(t, db, "Inggris", "Bu Rina", "Ruang 1")
	db.TambahRutin(mtk, HariKerja, "15:00", time.Hour, tglUji("2027-01-04"))

	if err := db.TambahLibur(tglUji("2027-01-13"), "Libur semester"); err != nil {
		t.Fatal(err)
	}
	if st := sesiRutin(t, db)["2027-01-13"]; st != stLibur {
		t.Fatalf("les di hari libur baru seharusnya diliburkan, status %q", st)
	}
	// Selama libur, Ruang 1 jam itu kosong; kelas lain memakainya.
	if err := db.TambahSesi(ing, jamUji("2027-01-13 15:00"), time.Hour, 1); err != nil {
		t.Fatalf("hari libur seharusnya tidak dianggap bentrok: %v", err)
	}
	// Libur dibatalkan: les rutin kembali, tapi bentrok dengan les Inggris → ditandai bentrok.
	if err := db.HapusLibur(tglUji("2027-01-13")); err != nil {
		t.Fatal(err)
	}
	if st := sesiRutin(t, db)["2027-01-13"]; st != stBentrok {
		t.Fatalf("seharusnya bentrok setelah libur dihapus, status %q", st)
	}
	s, _ := db.SesiAntara(tglUji("2027-01-13"), tglUji("2027-01-14"))
	if len(s) != 2 {
		t.Fatalf("sesi bentrok tetap tampil agar bisa dipindah, ada %d", len(s))
	}
	// Dipindah ke jam kosong → aktif lagi.
	for _, x := range s {
		if x.Status == stBentrok {
			if err := db.PindahSesi(x.ID, jamUji("2027-01-13 17:00")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if st := sesiRutin(t, db)["2027-01-13"]; st != "" {
		t.Fatalf("setelah dipindah seharusnya aktif, status %q", st)
	}
	if err := db.TambahLibur(tglUji("2027-01-14"), "  "); err == nil {
		t.Fatal("keterangan libur kosong seharusnya ditolak")
	}
}

// Database lama (sebelum ada jadwal rutin) diperbarui otomatis tanpa kehilangan data.
func TestMigrasiDatabaseLama(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lama.db")
	lama, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lama.Exec(skema + `
		INSERT INTO kelas(nama, tutor, ruang) VALUES ('Matematika', 'Bu Sari', 'Ruang 1');
		INSERT INTO sesi(kelas_id, mulai, selesai) VALUES (1, '2026-12-08 15:00', '2026-12-08 16:00');`); err != nil {
		t.Fatal(err)
	}
	lama.Close()

	db, err := Buka(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if s, _ := db.SesiAntara(tglUji("2026-12-08"), tglUji("2026-12-09")); len(s) != 1 {
		t.Fatal("sesi lama hilang setelah migrasi")
	}
	var n int
	db.QueryRow(`SELECT count(*) FROM libur`).Scan(&n)
	if n != len(liburAwal) {
		t.Fatalf("seharusnya %d hari libur terisi, ada %d", len(liburAwal), n)
	}
	db.Close()
	lagi, err := Buka(path) // dibuka lagi: migrasi tidak dijalankan dua kali
	if err != nil {
		t.Fatal(err)
	}
	lagi.Close()
}

func TestPolaHari(t *testing.T) {
	cek := map[int]string{
		HariKerja: "Sen–Jum",
		1<<time.Monday | 1<<time.Wednesday | 1<<time.Friday: "Sen, Rab, Jum",
		1<<time.Sunday | 1<<time.Saturday:                   "Sab, Min",
	}
	for m, harap := range cek {
		if got := polaHari(m); got != harap {
			t.Errorf("polaHari(%b) = %q, seharusnya %q", m, got, harap)
		}
	}
}
