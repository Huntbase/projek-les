package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Sesi dari jadwal rutin dibuat sampai satu tahun ke depan, lalu terus bergulir setiap aplikasi dibuka.
// Dengan sesi yang benar-benar ada di database, cek bentrok, jam kosong, pindah, dan hapus bekerja seperti biasa.
const cakrawala = 365 // hari

const fTgl = "2006-01-02"

// HariKerja = Senin sampai Jumat.
const HariKerja = 1<<time.Monday | 1<<time.Tuesday | 1<<time.Wednesday | 1<<time.Thursday | 1<<time.Friday

type Rutin struct {
	ID            int64
	Kelas         Kelas
	Hari          int // bit 1<<time.Weekday
	Jam           string
	Durasi        int // menit
	Mulai, Sampai string
}

type Libur struct {
	Tanggal time.Time
	Nama    string
}

func hariSaja(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

// TambahRutin membuat jadwal rutin mingguan dan sesinya untuk satu tahun ke depan.
// Ditolak bila ada sesi (di luar hari libur) yang bentrok dengan tutor atau ruang.
func (db *DB) TambahRutin(kelasID int64, hari int, jam string, durasi time.Duration, mulai time.Time) error {
	if hari <= 0 || hari >= 1<<7 {
		return errors.New("pilih minimal satu hari")
	}
	j, err := time.Parse("15:04", jam)
	if err != nil {
		return errors.New("jam mulai tidak sah")
	}
	if durasi <= 0 || durasi > 12*time.Hour {
		return errors.New("durasi harus antara 1 menit dan 12 jam")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := ambilKelas(tx, kelasID); err != nil {
		return err
	}
	res, err := tx.Exec(`INSERT INTO rutin(kelas_id, hari, jam, durasi, mulai) VALUES (?, ?, ?, ?, ?)`,
		kelasID, hari, j.Format("15:04"), int(durasi.Minutes()), hariSaja(mulai).Format(fTgl))
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	b, err := lengkapi(tx, id, hariSaja(time.Now()).AddDate(0, 0, cakrawala), true)
	if err != nil {
		return err
	}
	if len(b) > 0 {
		if len(b) > 5 {
			b = append(b[:5], fmt.Sprintf("… dan %d bentrok lainnya", len(b)-5))
		}
		return b
	}
	return tx.Commit()
}

// Lengkapi membuat sesi semua jadwal rutin sampai tanggal itu (yang belum dibuat saja).
func (db *DB) Lengkapi(sampai time.Time) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := lengkapi(tx, 0, hariSaja(sampai), false); err != nil {
		return err
	}
	return tx.Commit()
}

// lengkapi membuat sesi jadwal rutin (semua bila id = 0) sampai tanggal target.
// Hari libur dicatat berstatus libur (tidak tampil). Sesi yang bentrok: bila ketat, dikembalikan sebagai
// ErrBentrok (pemanggil membatalkan); bila tidak, disimpan berstatus bentrok agar admin memindahkannya.
func lengkapi(tx *sql.Tx, id int64, target time.Time, ketat bool) (ErrBentrok, error) {
	t := target.Format(fTgl)
	rows, err := tx.Query(`SELECT r.id, r.hari, r.jam, r.durasi, r.mulai, r.sampai, r.dibuat_sampai, k.id, k.nama, k.tutor, k.ruang
		FROM rutin r JOIN kelas k ON k.id = r.kelas_id
		WHERE (?1 = 0 OR r.id = ?1) AND r.dibuat_sampai < ?2 AND (r.sampai = '' OR r.dibuat_sampai < r.sampai)`, id, t)
	if err != nil {
		return nil, err
	}
	type tugas struct {
		r      Rutin
		dibuat string
	}
	var daftar []tugas
	for rows.Next() {
		var g tugas
		if err := rows.Scan(&g.r.ID, &g.r.Hari, &g.r.Jam, &g.r.Durasi, &g.r.Mulai, &g.r.Sampai, &g.dibuat,
			&g.r.Kelas.ID, &g.r.Kelas.Nama, &g.r.Kelas.Tutor, &g.r.Kelas.Ruang); err != nil {
			rows.Close()
			return nil, err
		}
		daftar = append(daftar, g)
	}
	rows.Close()
	if len(daftar) == 0 {
		return nil, nil
	}
	libur, err := setLibur(tx)
	if err != nil {
		return nil, err
	}

	var semua ErrBentrok
	for _, g := range daftar {
		r := g.r
		dari, _ := time.ParseInLocation(fTgl, r.Mulai, time.Local)
		if g.dibuat != "" {
			d, _ := time.ParseInLocation(fTgl, g.dibuat, time.Local)
			dari = maxWaktu(dari, d.AddDate(0, 0, 1))
		}
		akhir := target
		if r.Sampai != "" {
			s, _ := time.ParseInLocation(fTgl, r.Sampai, time.Local)
			akhir = minWaktu(akhir, s)
		}
		j, _ := time.Parse("15:04", r.Jam)
		for d := dari; !d.After(akhir); d = d.AddDate(0, 0, 1) {
			if r.Hari&(1<<d.Weekday()) == 0 {
				continue
			}
			m := d.Add(time.Duration(j.Hour())*time.Hour + time.Duration(j.Minute())*time.Minute)
			s := m.Add(time.Duration(r.Durasi) * time.Minute)
			status := ""
			if libur[d.Format(fTgl)] {
				status = stLibur
			} else {
				b, err := cekBentrok(tx, r.Kelas, m, s, 0)
				if err != nil {
					return nil, err
				}
				if len(b) > 0 {
					semua = append(semua, b...)
					status = stBentrok
				}
			}
			if _, err := tx.Exec(`INSERT OR IGNORE INTO sesi(kelas_id, mulai, selesai, rutin_id, tanggal_rutin, status)
				VALUES (?, ?, ?, ?, ?, ?)`, r.Kelas.ID, m.Format(formatWaktu), s.Format(formatWaktu), r.ID, d.Format(fTgl), status); err != nil {
				return nil, err
			}
		}
		if !akhir.Before(dari) {
			if _, err := tx.Exec(`UPDATE rutin SET dibuat_sampai = ? WHERE id = ?`, akhir.Format(fTgl), r.ID); err != nil {
				return nil, err
			}
		}
	}
	if ketat {
		return semua, nil
	}
	return nil, nil
}

// HentikanRutin mengakhiri jadwal rutin mulai tanggal dari: sesi rutin sejak tanggal itu dihapus
// (termasuk yang sudah dipindah). Sesi sebelumnya tetap ada sebagai riwayat.
func (db *DB) HentikanRutin(id int64, dari time.Time) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var mulai string
	if err := tx.QueryRow(`SELECT mulai FROM rutin WHERE id = ?`, id).Scan(&mulai); err != nil {
		if err == sql.ErrNoRows {
			return errors.New("jadwal rutin tidak ditemukan")
		}
		return err
	}
	d := hariSaja(dari).Format(fTgl)
	if _, err := tx.Exec(`DELETE FROM sesi WHERE rutin_id = ? AND tanggal_rutin >= ?`, id, d); err != nil {
		return err
	}
	if d <= mulai { // belum pernah berjalan: hapus seluruhnya
		_, err = tx.Exec(`DELETE FROM rutin WHERE id = ?`, id)
	} else {
		_, err = tx.Exec(`UPDATE rutin SET sampai = ? WHERE id = ?`, hariSaja(dari).AddDate(0, 0, -1).Format(fTgl), id)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// RutinAktif mendaftar jadwal rutin yang masih berjalan pada atau setelah tanggal kini.
func (db *DB) RutinAktif(kini time.Time) ([]Rutin, error) {
	rows, err := db.Query(`SELECT r.id, r.hari, r.jam, r.durasi, r.mulai, r.sampai, k.id, k.nama, k.tutor, k.ruang
		FROM rutin r JOIN kelas k ON k.id = r.kelas_id
		WHERE r.sampai = '' OR r.sampai >= ? ORDER BY k.nama, r.jam`, hariSaja(kini).Format(fTgl))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Rutin
	for rows.Next() {
		var r Rutin
		if err := rows.Scan(&r.ID, &r.Hari, &r.Jam, &r.Durasi, &r.Mulai, &r.Sampai,
			&r.Kelas.ID, &r.Kelas.Nama, &r.Kelas.Tutor, &r.Kelas.Ruang); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// TambahLibur mencatat hari libur; sesi rutin yang belum dipindah pada tanggal itu ikut diliburkan.
// Sesi satuan dan sesi yang sudah dipindah ke tanggal itu tidak diubah (sengaja dibuat admin).
func (db *DB) TambahLibur(tanggal time.Time, nama string) error {
	nama = strings.TrimSpace(nama)
	if nama == "" {
		return errors.New("nama hari libur wajib diisi")
	}
	d := hariSaja(tanggal).Format(fTgl)
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO libur(tanggal, nama) VALUES (?1, ?2) ON CONFLICT(tanggal) DO UPDATE SET nama = ?2`, d, nama); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE sesi SET status = '`+stLibur+`' WHERE rutin_id IS NOT NULL AND tanggal_rutin = ? AND asal = ''
		AND status IN ('', '`+stBentrok+`')`, d); err != nil {
		return err
	}
	return tx.Commit()
}

// HapusLibur menghapus hari libur; sesi rutin yang diliburkan kembali dijadwalkan (atau ditandai bentrok).
func (db *DB) HapusLibur(tanggal time.Time) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	d := hariSaja(tanggal).Format(fTgl)
	if _, err := tx.Exec(`DELETE FROM libur WHERE tanggal = ?`, d); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT id FROM sesi WHERE status = '`+stLibur+`' AND tanggal_rutin = ?`, d)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		k, mulai, durasi, err := ambilSesi(tx, id)
		if err != nil {
			return err
		}
		m, _ := time.ParseInLocation(formatWaktu, mulai, time.Local)
		b, err := cekBentrok(tx, k, m, m.Add(durasi), id)
		if err != nil {
			return err
		}
		status := ""
		if len(b) > 0 {
			status = stBentrok
		}
		if _, err := tx.Exec(`UPDATE sesi SET status = ? WHERE id = ?`, status, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LiburAntara mendaftar hari libur di [dari, sampai), urut tanggal.
func (db *DB) LiburAntara(dari, sampai time.Time) ([]Libur, error) {
	rows, err := db.Query(`SELECT tanggal, nama FROM libur WHERE tanggal >= ? AND tanggal < ? ORDER BY tanggal`,
		hariSaja(dari).Format(fTgl), hariSaja(sampai).Format(fTgl))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Libur
	for rows.Next() {
		var l Libur
		var t string
		if err := rows.Scan(&t, &l.Nama); err != nil {
			return nil, err
		}
		l.Tanggal, _ = time.ParseInLocation(fTgl, t, time.Local)
		out = append(out, l)
	}
	return out, rows.Err()
}

func setLibur(tx *sql.Tx) (map[string]bool, error) {
	rows, err := tx.Query(`SELECT tanggal FROM libur`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out[t] = true
	}
	return out, rows.Err()
}

func minWaktu(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func maxWaktu(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// Libur nasional dan cuti bersama menurut SKB 3 Menteri. Diisikan sekali saat database dibuat/diperbarui;
// setelah itu admin bisa menambah atau menghapus di aplikasi.
// shortcut: daftar tahun berikutnya (2028 dst.) perlu ditambah admin di aplikasi atau lewat migrasi baru di sini.
var liburAwal = []struct{ tanggal, nama string }{
	// 2026 — SKB No. 1497, 2, 5 Tahun 2025
	{"2026-01-01", "Tahun Baru 2026 Masehi"},
	{"2026-01-16", "Isra Mikraj Nabi Muhammad SAW"},
	{"2026-02-16", "Cuti bersama Tahun Baru Imlek"},
	{"2026-02-17", "Tahun Baru Imlek 2577 Kongzili"},
	{"2026-03-18", "Cuti bersama Hari Suci Nyepi"},
	{"2026-03-19", "Hari Suci Nyepi (Tahun Baru Saka 1948)"},
	{"2026-03-20", "Cuti bersama Idulfitri"},
	{"2026-03-21", "Idulfitri 1447 H"},
	{"2026-03-22", "Idulfitri 1447 H"},
	{"2026-03-23", "Cuti bersama Idulfitri"},
	{"2026-03-24", "Cuti bersama Idulfitri"},
	{"2026-04-03", "Wafat Yesus Kristus"},
	{"2026-04-05", "Kebangkitan Yesus Kristus (Paskah)"},
	{"2026-05-01", "Hari Buruh Internasional"},
	{"2026-05-14", "Kenaikan Yesus Kristus"},
	{"2026-05-15", "Cuti bersama Kenaikan Yesus Kristus"},
	{"2026-05-27", "Iduladha 1447 H"},
	{"2026-05-28", "Cuti bersama Iduladha"},
	{"2026-05-31", "Hari Raya Waisak 2570 BE"},
	{"2026-06-01", "Hari Lahir Pancasila"},
	{"2026-06-16", "Tahun Baru Islam 1448 H"},
	{"2026-08-17", "Hari Kemerdekaan RI"},
	{"2026-08-25", "Maulid Nabi Muhammad SAW"},
	{"2026-12-24", "Cuti bersama Hari Raya Natal"},
	{"2026-12-25", "Hari Raya Natal"},
	// 2027 — SKB No. 1205, 3, 2 Tahun 2026 (dari pemberitaan; cocokkan dengan PDF resmi)
	{"2027-01-01", "Tahun Baru 2027 Masehi"},
	{"2027-01-05", "Isra Mikraj Nabi Muhammad SAW"},
	{"2027-02-05", "Cuti bersama Tahun Baru Imlek"},
	{"2027-02-06", "Tahun Baru Imlek 2578 Kongzili"},
	{"2027-03-08", "Hari Suci Nyepi (Tahun Baru Saka 1949)"},
	{"2027-03-09", "Cuti bersama Idulfitri"},
	{"2027-03-10", "Idulfitri 1448 H"},
	{"2027-03-11", "Idulfitri 1448 H"},
	{"2027-03-12", "Cuti bersama Idulfitri"},
	{"2027-03-15", "Cuti bersama Idulfitri"},
	{"2027-03-25", "Cuti bersama"},
	{"2027-03-26", "Wafat Yesus Kristus"},
	{"2027-03-28", "Kebangkitan Yesus Kristus (Paskah)"},
	{"2027-05-01", "Hari Buruh Internasional"},
	{"2027-05-06", "Kenaikan Yesus Kristus"},
	{"2027-05-17", "Iduladha 1448 H"},
	{"2027-05-18", "Cuti bersama Iduladha"},
	{"2027-05-19", "Cuti bersama Iduladha"},
	{"2027-05-20", "Hari Raya Waisak 2571 BE"},
	{"2027-06-01", "Hari Lahir Pancasila"},
	{"2027-06-06", "Tahun Baru Islam 1449 H"},
	{"2027-08-15", "Maulid Nabi Muhammad SAW"},
	{"2027-08-17", "Hari Kemerdekaan RI"},
	{"2027-12-24", "Cuti bersama Hari Raya Natal"},
	{"2027-12-25", "Hari Raya Natal"},
	{"2027-12-26", "Isra Mikraj Nabi Muhammad SAW"},
}

func isiLiburAwal() string {
	var b strings.Builder
	for _, l := range liburAwal {
		fmt.Fprintf(&b, "\nINSERT OR IGNORE INTO libur(tanggal, nama) VALUES ('%s', '%s');", l.tanggal, strings.ReplaceAll(l.nama, "'", "''"))
	}
	return b.String()
}
