package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func bukaUji(t *testing.T) *DB {
	t.Helper()
	db, err := Buka(filepath.Join(t.TempDir(), "uji.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func jamUji(s string) time.Time {
	t, err := time.ParseInLocation(formatWaktu, s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

// kelasUji membuat kelas dan mengembalikan id-nya (urutan pembuatan = id 1, 2, ...).
func kelasUji(t *testing.T, db *DB, nama, tutor, ruang string) int64 {
	t.Helper()
	if err := db.TambahKelas(nama, tutor, ruang); err != nil {
		t.Fatal(err)
	}
	var id int64
	db.QueryRow(`SELECT max(id) FROM kelas`).Scan(&id)
	return id
}

func harusBentrok(t *testing.T, err error, kata string) {
	t.Helper()
	var b ErrBentrok
	if !errors.As(err, &b) {
		t.Fatalf("seharusnya bentrok (%s), dapat: %v", kata, err)
	}
	if !strings.Contains(err.Error(), kata) {
		t.Fatalf("pesan bentrok tidak menyebut %q: %v", kata, err)
	}
}

func semuaSesi(t *testing.T, db *DB) []Sesi {
	t.Helper()
	s, err := db.SesiAntara(jamUji("2000-01-01 00:00"), jamUji("2100-01-01 00:00"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBentrokTutorDanRuang(t *testing.T) {
	db := bukaUji(t)
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	ipa := kelasUji(t, db, "IPA", "bu sari", "Ruang 2") // tutor sama, beda huruf besar/kecil
	ing := kelasUji(t, db, "Inggris", "Pak Budi", "ruang 1")
	bin := kelasUji(t, db, "B. Indonesia", "Pak Andi", "Ruang 3")

	if err := db.TambahSesi(mtk, jamUji("2026-12-07 10:00"), time.Hour, 1); err != nil {
		t.Fatal(err)
	}
	harusBentrok(t, db.TambahSesi(ipa, jamUji("2026-12-07 10:30"), time.Hour, 1), "tutor")
	harusBentrok(t, db.TambahSesi(ing, jamUji("2026-12-07 09:30"), time.Hour, 1), "ruang")
	// Mengapit sesi lain sepenuhnya juga bentrok.
	harusBentrok(t, db.TambahSesi(ing, jamUji("2026-12-07 09:00"), 3*time.Hour, 1), "ruang")

	// Bersentuhan di batas (selesai 11:00, mulai 11:00) tidak bentrok.
	if err := db.TambahSesi(ipa, jamUji("2026-12-07 11:00"), time.Hour, 1); err != nil {
		t.Fatalf("sesi bersambung seharusnya boleh: %v", err)
	}
	// Tutor dan ruang berbeda boleh di jam yang sama.
	if err := db.TambahSesi(bin, jamUji("2026-12-07 10:00"), time.Hour, 1); err != nil {
		t.Fatalf("beda tutor & ruang seharusnya boleh: %v", err)
	}
	if n := len(semuaSesi(t, db)); n != 3 {
		t.Fatalf("seharusnya 3 sesi tersimpan, ada %d", n)
	}
}

func TestUlangMingguanSemuaAtauTidakSama(t *testing.T) {
	db := bukaUji(t)
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	ipa := kelasUji(t, db, "IPA", "Bu Sari", "Ruang 2")

	if err := db.TambahSesi(mtk, jamUji("2026-12-21 15:00"), 90*time.Minute, 1); err != nil {
		t.Fatal(err)
	}
	// Minggu ke-3 (21 Des) bentrok → tidak ada satu pun dari 4 sesi yang disimpan.
	harusBentrok(t, db.TambahSesi(ipa, jamUji("2026-12-07 15:00"), time.Hour, 4), "2026-12-21")
	if n := len(semuaSesi(t, db)); n != 1 {
		t.Fatalf("sesi yang bentrok tidak boleh tersimpan sebagian, ada %d sesi", n)
	}

	if err := db.TambahSesi(ipa, jamUji("2026-12-07 17:00"), time.Hour, 4); err != nil {
		t.Fatal(err)
	}
	s := semuaSesi(t, db)
	if len(s) != 5 {
		t.Fatalf("seharusnya 5 sesi, ada %d", len(s))
	}
	if got := s[len(s)-1].Mulai; !got.Equal(jamUji("2026-12-28 17:00")) {
		t.Fatalf("sesi terakhir seharusnya 28 Des 17:00, dapat %v", got)
	}
}

func TestPindahSesi(t *testing.T) {
	db := bukaUji(t)
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	ipa := kelasUji(t, db, "IPA", "Pak Budi", "Ruang 1")
	db.TambahSesi(mtk, jamUji("2026-12-07 10:00"), time.Hour, 1)
	db.TambahSesi(ipa, jamUji("2026-12-07 13:00"), 90*time.Minute, 1)
	ipaID := semuaSesi(t, db)[1].ID

	// Pindah ke jam yang ruangnya dipakai → ditolak, data tidak berubah.
	harusBentrok(t, db.PindahSesi(ipaID, jamUji("2026-12-07 10:30")), "ruang Ruang 1")
	if s := semuaSesi(t, db)[1]; !s.Mulai.Equal(jamUji("2026-12-07 13:00")) || s.Asal != "" {
		t.Fatalf("sesi yang gagal dipindah tidak boleh berubah: %+v", s)
	}

	// Geser 30 menit dari jadwalnya sendiri tidak dianggap bentrok dengan dirinya.
	if err := db.PindahSesi(ipaID, jamUji("2026-12-07 13:30")); err != nil {
		t.Fatal(err)
	}
	// Pindah lagi ke hari lain: durasi tetap 90 menit, jadwal awal tetap tercatat.
	if err := db.PindahSesi(ipaID, jamUji("2026-12-09 16:00")); err != nil {
		t.Fatal(err)
	}
	s := semuaSesi(t, db)[1]
	if !s.Mulai.Equal(jamUji("2026-12-09 16:00")) || !s.Selesai.Equal(jamUji("2026-12-09 17:30")) {
		t.Fatalf("waktu setelah pindah salah: %v–%v", s.Mulai, s.Selesai)
	}
	if s.Asal != "2026-12-07 13:00" {
		t.Fatalf("jadwal awal seharusnya 2026-12-07 13:00, dapat %q", s.Asal)
	}

	if err := db.PindahSesi(999, jamUji("2026-12-09 16:00")); err == nil {
		t.Fatal("memindah sesi yang tidak ada seharusnya gagal")
	}
}

func TestIsianTidakSah(t *testing.T) {
	db := bukaUji(t)
	if err := db.TambahKelas("  ", "Bu Sari", "Ruang 1"); err == nil {
		t.Fatal("nama kelas kosong seharusnya ditolak")
	}
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	if err := db.TambahSesi(mtk, jamUji("2026-12-07 10:00"), 0, 1); err == nil {
		t.Fatal("durasi 0 seharusnya ditolak")
	}
	if err := db.TambahSesi(mtk, jamUji("2026-12-07 10:00"), time.Hour, 0); err == nil {
		t.Fatal("ulang 0 kali seharusnya ditolak")
	}
	if err := db.TambahSesi(999, jamUji("2026-12-07 10:00"), time.Hour, 1); err == nil {
		t.Fatal("kelas yang tidak ada seharusnya ditolak")
	}
}

func TestSenin(t *testing.T) {
	for _, tgl := range []string{"2026-12-07 00:00", "2026-12-09 15:00", "2026-12-13 23:59"} {
		if got := senin(jamUji(tgl)); !got.Equal(jamUji("2026-12-07 00:00")) {
			t.Errorf("senin(%s) = %v, seharusnya 7 Des 2026", tgl, got)
		}
	}
}

func TestSusunMinggu(t *testing.T) {
	sesi := []Sesi{
		{ID: 1, Mulai: jamUji("2026-12-08 15:00"), Selesai: jamUji("2026-12-08 16:30")},
		{ID: 2, Mulai: jamUji("2026-12-08 16:00"), Selesai: jamUji("2026-12-08 17:00")},
		{ID: 3, Mulai: jamUji("2026-12-13 23:00"), Selesai: jamUji("2026-12-13 23:30")},
	}
	minggu := susunHari(jamUji("2026-12-07 00:00"), 7, sesi, jamUji("2026-12-08 09:00"))
	if len(minggu) != 7 || !minggu[1].HariIni || minggu[0].HariIni {
		t.Fatal("seharusnya 7 hari dan Selasa 8 Des ditandai hari ini")
	}
	if len(minggu[1].Sesi) != 2 || len(minggu[6].Sesi) != 1 || len(minggu[0].Sesi) != 0 {
		t.Fatalf("sesi masuk ke hari yang salah: Sen %d, Sel %d, Min %d", len(minggu[0].Sesi), len(minggu[1].Sesi), len(minggu[6].Sesi))
	}
}

func TestJamKosong(t *testing.T) {
	db := bukaUji(t)
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	ing := kelasUji(t, db, "Inggris", "Bu Rina", "Ruang 1")
	db.TambahSesi(mtk, jamUji("2026-12-10 16:00"), 90*time.Minute, 1)
	db.TambahSesi(ing, jamUji("2026-12-11 14:00"), time.Hour, 1)
	mtkID := semuaSesi(t, db)[0].ID

	slot, err := db.JamKosong(mtkID, jamUji("2026-12-11 00:00"))
	if err != nil {
		t.Fatal(err)
	}
	bentrok := map[string]bool{}
	for _, s := range slot {
		bentrok[s.Mulai.Format("15:04")] = s.Bentrok
	}
	// Sesi 90 menit vs Inggris 14:00–15:00 di Ruang 1: 12:30 bersambung (selesai 14:00), 13:00–14:30 bentrok, 15:00 boleh.
	harap := map[string]bool{"07:00": false, "12:30": false, "13:00": true, "13:30": true, "14:00": true, "14:30": true, "15:00": false, "19:30": false}
	for j, b := range harap {
		if got, ada := bentrok[j]; !ada || got != b {
			t.Errorf("jam %s: bentrok=%v ada=%v, seharusnya bentrok=%v", j, got, ada, b)
		}
	}
	if _, ada := bentrok["20:00"]; ada {
		t.Error("20:00 + 90 menit lewat jam 21:00, seharusnya tidak ditawarkan")
	}

	// Di harinya sendiri, jadwal sesi itu sendiri tidak dianggap bentrok.
	slot, _ = db.JamKosong(mtkID, jamUji("2026-12-10 00:00"))
	for _, s := range slot {
		if s.Bentrok {
			t.Errorf("tidak ada sesi lain di 10 Des, tapi %s ditandai bentrok", s.Mulai.Format("15:04"))
		}
	}
	if _, err := db.JamKosong(999, jamUji("2026-12-10 00:00")); err == nil {
		t.Error("sesi yang tidak ada seharusnya gagal")
	}
}

func TestPindahKembaliKeJadwalAwal(t *testing.T) {
	db := bukaUji(t)
	mtk := kelasUji(t, db, "Matematika", "Bu Sari", "Ruang 1")
	db.TambahSesi(mtk, jamUji("2026-12-07 10:00"), time.Hour, 1)
	id := semuaSesi(t, db)[0].ID

	if err := db.PindahSesi(id, jamUji("2026-12-07 10:00")); err != nil { // "pindah" ke jam yang sama
		t.Fatal(err)
	}
	if a := semuaSesi(t, db)[0].Asal; a != "" {
		t.Fatalf("tidak benar-benar dipindah, asal seharusnya kosong: %q", a)
	}
	db.PindahSesi(id, jamUji("2026-12-08 10:00"))
	db.PindahSesi(id, jamUji("2026-12-09 10:00"))
	if a := semuaSesi(t, db)[0].Asal; a != "2026-12-07 10:00" {
		t.Fatalf("asal seharusnya jadwal pertama, dapat %q", a)
	}
	db.PindahSesi(id, jamUji("2026-12-07 10:00"))
	if a := semuaSesi(t, db)[0].Asal; a != "" {
		t.Fatalf("kembali ke jadwal awal, asal seharusnya kosong: %q", a)
	}
}

func TestBagiLajur(t *testing.T) {
	k := func(a, b string) kartu {
		return kartu{Sesi: Sesi{Mulai: jamUji("2026-12-08 " + a), Selesai: jamUji("2026-12-08 " + b)}}
	}
	// 08–09:30 dan 08–09 bertumpuk (2 lajur); 09:00–10:00 masuk lajur kedua yang sudah kosong;
	// 11–12 berdiri sendiri (1 lajur, selebar kolom).
	ks := []kartu{k("08:00", "09:30"), k("08:00", "09:00"), k("09:00", "10:00"), k("11:00", "12:00")}
	bagiLajur(ks)
	harap := [][2]int{{0, 2}, {1, 2}, {1, 2}, {0, 1}}
	for i, h := range harap {
		if ks[i].Lajur != h[0] || ks[i].Lajurs != h[1] {
			t.Errorf("sesi %d: lajur %d dari %d, seharusnya %d dari %d", i, ks[i].Lajur, ks[i].Lajurs, h[0], h[1])
		}
	}
	if a, b := rentangJam(nil); a != 7 || b != 21 {
		t.Errorf("rentang bawaan %d–%d, seharusnya 7–21", a, b)
	}
	if a, b := rentangJam([]Sesi{ks[0].Sesi, {Mulai: jamUji("2026-12-08 06:30"), Selesai: jamUji("2026-12-08 21:15")}}); a != 6 || b != 22 {
		t.Errorf("rentang melebar %d–%d, seharusnya 6–22", a, b)
	}
}

func TestRentangTampilan(t *testing.T) {
	d := jamUji("2026-12-09 00:00") // Rabu
	cek := []struct {
		lihat       string
		awal        string
		n           int
		lalu, depan string
	}{
		{lHari, "2026-12-09", 1, "2026-12-08", "2026-12-10"},
		{lMinggu, "2026-12-07", 7, "2026-12-02", "2026-12-16"}, // tanggal yang dipilih ikut bergeser seminggu
		// Desember 2026: 1 Des hari Selasa, 31 Des hari Kamis → Senin 30 Nov s.d. Minggu 3 Jan (5 minggu).
		{lBulan, "2026-11-30", 35, "2026-11-01", "2027-01-01"},
	}
	for _, c := range cek {
		awal, n, lalu, depan := rentang(c.lihat, d)
		if awal.Format(fTgl) != c.awal || n != c.n || lalu.Format(fTgl) != c.lalu || depan.Format(fTgl) != c.depan {
			t.Errorf("%s: %s %d %s %s, seharusnya %s %d %s %s", c.lihat, awal.Format(fTgl), n, lalu.Format(fTgl), depan.Format(fTgl), c.awal, c.n, c.lalu, c.depan)
		}
	}
	// Februari 2027 mulai Senin dan selesai Minggu: tepat 4 minggu.
	if _, n, _, _ := rentang(lBulan, jamUji("2027-02-15 00:00")); n != 28 {
		t.Errorf("Februari 2027 seharusnya 28 hari, dapat %d", n)
	}
}
