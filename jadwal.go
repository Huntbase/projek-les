package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Waktu disimpan sebagai teks lebar-tetap sehingga urutan teks = urutan waktu.
const formatWaktu = "2006-01-02 15:04"

type Kelas struct {
	ID                 int64
	Nama, Tutor, Ruang string
}

type Sesi struct {
	ID             int64
	Kelas          Kelas
	Mulai, Selesai time.Time
	Asal           string // jadwal awal sebelum pertama kali dipindah; kosong bila belum pernah
	Status         string // "" aktif, "bentrok" (sesi rutin yang perlu dipindah); "libur"/"batal" tidak ditampilkan
}

// Status sesi. Sesi rutin yang dihapus atau jatuh di hari libur tidak dihapus dari database,
// supaya pembuat jadwal rutin tidak membuatnya lagi.
const (
	stBatal   = "batal"
	stLibur   = "libur"
	stBentrok = "bentrok"
)

// ErrBentrok berisi daftar alasan bentrok, satu per sesi lain yang bertabrakan.
type ErrBentrok []string

func (e ErrBentrok) Error() string { return "Jadwal bentrok:\n" + strings.Join(e, "\n") }

type DB struct{ *sql.DB }

const skema = `
PRAGMA foreign_keys = ON;
CREATE TABLE IF NOT EXISTS kelas (
	id    INTEGER PRIMARY KEY,
	nama  TEXT NOT NULL,
	tutor TEXT NOT NULL,
	ruang TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sesi (
	id       INTEGER PRIMARY KEY,
	kelas_id INTEGER NOT NULL REFERENCES kelas(id),
	mulai    TEXT NOT NULL,
	selesai  TEXT NOT NULL,
	asal     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS sesi_mulai ON sesi(mulai);`

// Perubahan skema berurutan; PRAGMA user_version mencatat yang sudah dijalankan.
// Jangan ubah isi yang lama, tambahkan di akhir.
var migrasi = []string{
	// 1: jadwal rutin, hari libur, status sesi
	`CREATE TABLE rutin (
		id            INTEGER PRIMARY KEY,
		kelas_id      INTEGER NOT NULL REFERENCES kelas(id),
		hari          INTEGER NOT NULL,          -- bit per hari: 1<<time.Weekday (Minggu=bit 0)
		jam           TEXT NOT NULL,             -- "15:00"
		durasi        INTEGER NOT NULL,          -- menit
		mulai         TEXT NOT NULL,             -- "2026-12-07"
		sampai        TEXT NOT NULL DEFAULT '',  -- '' = tanpa akhir
		dibuat_sampai TEXT NOT NULL DEFAULT ''   -- sesi sudah dibuat sampai tanggal ini
	);
	CREATE TABLE libur (tanggal TEXT PRIMARY KEY, nama TEXT NOT NULL);
	ALTER TABLE sesi ADD COLUMN rutin_id INTEGER REFERENCES rutin(id);
	ALTER TABLE sesi ADD COLUMN tanggal_rutin TEXT NOT NULL DEFAULT '';
	ALTER TABLE sesi ADD COLUMN status TEXT NOT NULL DEFAULT '';
	CREATE UNIQUE INDEX sesi_rutin ON sesi(rutin_id, tanggal_rutin) WHERE rutin_id IS NOT NULL;` + isiLiburAwal(),
}

func Buka(path string) (*DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// Satu koneksi: semua tulis berurutan, jadi cek bentrok + simpan tidak bisa disela.
	db.SetMaxOpenConns(1)
	if err := siapkan(db); err != nil {
		db.Close()
		return nil, err
	}
	return &DB{db}, nil
}

func siapkan(db *sql.DB) error {
	if _, err := db.Exec(skema); err != nil {
		return err
	}
	var versi int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&versi); err != nil {
		return err
	}
	for ; versi < len(migrasi); versi++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrasi[versi] + fmt.Sprintf(";\nPRAGMA user_version = %d;", versi+1)); err != nil {
			tx.Rollback()
			return fmt.Errorf("memperbarui database ke versi %d: %w", versi+1, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) TambahKelas(nama, tutor, ruang string) error {
	nama, tutor, ruang = strings.TrimSpace(nama), strings.TrimSpace(tutor), strings.TrimSpace(ruang)
	if nama == "" || tutor == "" || ruang == "" {
		return errors.New("nama kelas, tutor, dan ruang wajib diisi")
	}
	_, err := db.Exec(`INSERT INTO kelas(nama, tutor, ruang) VALUES (?, ?, ?)`, nama, tutor, ruang)
	return err
}

func (db *DB) SemuaKelas() ([]Kelas, error) {
	rows, err := db.Query(`SELECT id, nama, tutor, ruang FROM kelas ORDER BY nama`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Kelas
	for rows.Next() {
		var k Kelas
		if err := rows.Scan(&k.ID, &k.Nama, &k.Tutor, &k.Ruang); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// TambahSesi membuat sesi, diulang tiap minggu sebanyak `ulang` kali (1 = sekali).
// Bila diulang, minggu yang jatuh di hari libur dilewati; sesi sekali tetap dibuat walau di hari libur
// (admin sengaja memilih tanggal itu). Bila satu saja bentrok, tidak ada yang disimpan.
func (db *DB) TambahSesi(kelasID int64, mulai time.Time, durasi time.Duration, ulang int) error {
	if durasi <= 0 || durasi > 12*time.Hour {
		return errors.New("durasi harus antara 1 menit dan 12 jam")
	}
	if ulang < 1 || ulang > 52 {
		return errors.New("jumlah minggu harus 1 sampai 52")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	k, err := ambilKelas(tx, kelasID)
	if err != nil {
		return err
	}
	libur, err := setLibur(tx)
	if err != nil {
		return err
	}
	var semua ErrBentrok
	for i := 0; i < ulang; i++ {
		m := mulai.AddDate(0, 0, 7*i)
		if ulang > 1 && libur[m.Format(fTgl)] {
			continue
		}
		s := m.Add(durasi)
		b, err := cekBentrok(tx, k, m, s, 0)
		if err != nil {
			return err
		}
		semua = append(semua, b...)
		if _, err := tx.Exec(`INSERT INTO sesi(kelas_id, mulai, selesai) VALUES (?, ?, ?)`,
			k.ID, m.Format(formatWaktu), s.Format(formatWaktu)); err != nil {
			return err
		}
	}
	if len(semua) > 0 {
		return semua
	}
	return tx.Commit()
}

// PindahSesi memindah satu sesi ke waktu mulai baru dengan durasi yang sama.
func (db *DB) PindahSesi(id int64, mulaiBaru time.Time) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	k, mulai, durasi, err := ambilSesi(tx, id)
	if err != nil {
		return err
	}
	selesaiBaru := mulaiBaru.Add(durasi)
	b, err := cekBentrok(tx, k, mulaiBaru, selesaiBaru, id)
	if err != nil {
		return err
	}
	if len(b) > 0 {
		return b
	}
	// Sesi rutin yang bentrok, setelah dipindah ke jam kosong, kembali aktif (status '').
	if _, err := tx.Exec(`UPDATE sesi SET mulai = ?, selesai = ?, status = '', asal = CASE
		WHEN ?3 = coalesce(nullif(asal, ''), ?4) THEN ''  -- kembali ke (atau tetap di) jadwal awal: tidak dianggap dipindah
		WHEN asal = '' THEN ?4 ELSE asal END WHERE id = ?5`,
		mulaiBaru.Format(formatWaktu), selesaiBaru.Format(formatWaktu), mulaiBaru.Format(formatWaktu), mulai, id); err != nil {
		return err
	}
	return tx.Commit()
}

type Slot struct {
	Mulai   time.Time
	Bentrok bool
}

// JamKosong mendaftar pilihan jam mulai tiap 30 menit (07:00 sampai sesi selesai paling lambat 21:00)
// pada tanggal itu untuk memindah sesi id, dan menandai yang bentrok dengan tutor atau ruangnya.
func (db *DB) JamKosong(id int64, tanggal time.Time) ([]Slot, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	k, _, durasi, err := ambilSesi(tx, id)
	if err != nil {
		return nil, err
	}
	pagi := time.Date(tanggal.Year(), tanggal.Month(), tanggal.Day(), 7, 0, 0, 0, time.Local)
	batas := pagi.Add(14 * time.Hour)
	var out []Slot
	for m := pagi; !m.Add(durasi).After(batas); m = m.Add(30 * time.Minute) {
		b, err := cekBentrok(tx, k, m, m.Add(durasi), id)
		if err != nil {
			return nil, err
		}
		out = append(out, Slot{Mulai: m, Bentrok: len(b) > 0})
	}
	return out, nil
}

// ambilSesi mengembalikan kelas, waktu mulai (teks seperti di database), dan durasi sesi.
func ambilSesi(tx *sql.Tx, id int64) (Kelas, string, time.Duration, error) {
	var kelasID int64
	var mulai, selesai string
	err := tx.QueryRow(`SELECT kelas_id, mulai, selesai FROM sesi WHERE id = ?`, id).Scan(&kelasID, &mulai, &selesai)
	if err == sql.ErrNoRows {
		return Kelas{}, "", 0, errors.New("sesi tidak ditemukan")
	}
	if err != nil {
		return Kelas{}, "", 0, err
	}
	k, err := ambilKelas(tx, kelasID)
	m0, _ := time.ParseInLocation(formatWaktu, mulai, time.Local)
	s0, _ := time.ParseInLocation(formatWaktu, selesai, time.Local)
	return k, mulai, s0.Sub(m0), err
}

// HapusSesi menghapus sesi satuan. Sesi rutin hanya ditandai batal, supaya tidak dibuat ulang.
func (db *DB) HapusSesi(id int64) error {
	res, err := db.Exec(`UPDATE sesi SET status = '`+stBatal+`' WHERE id = ? AND rutin_id IS NOT NULL`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	_, err = db.Exec(`DELETE FROM sesi WHERE id = ?`, id)
	return err
}

// SesiAntara mengembalikan sesi yang mulai di [dari, sampai), urut waktu: yang aktif dan yang bentrok.
func (db *DB) SesiAntara(dari, sampai time.Time) ([]Sesi, error) {
	rows, err := db.Query(`SELECT s.id, s.mulai, s.selesai, s.asal, s.status, k.id, k.nama, k.tutor, k.ruang
		FROM sesi s JOIN kelas k ON k.id = s.kelas_id
		WHERE s.mulai >= ? AND s.mulai < ? AND s.status IN ('', '`+stBentrok+`') ORDER BY s.mulai, k.nama`,
		dari.Format(formatWaktu), sampai.Format(formatWaktu))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sesi
	for rows.Next() {
		var s Sesi
		var m, sl string
		if err := rows.Scan(&s.ID, &m, &sl, &s.Asal, &s.Status, &s.Kelas.ID, &s.Kelas.Nama, &s.Kelas.Tutor, &s.Kelas.Ruang); err != nil {
			return nil, err
		}
		s.Mulai, _ = time.ParseInLocation(formatWaktu, m, time.Local)
		s.Selesai, _ = time.ParseInLocation(formatWaktu, sl, time.Local)
		out = append(out, s)
	}
	return out, rows.Err()
}

func ambilKelas(tx *sql.Tx, id int64) (Kelas, error) {
	k := Kelas{ID: id}
	err := tx.QueryRow(`SELECT nama, tutor, ruang FROM kelas WHERE id = ?`, id).Scan(&k.Nama, &k.Tutor, &k.Ruang)
	if err == sql.ErrNoRows {
		return k, errors.New("kelas tidak ditemukan")
	}
	return k, err
}

// cekBentrok: sesi aktif lain yang waktunya tumpang-tindih dengan [mulai, selesai) dan
// memakai tutor atau ruang yang sama. Sesi yang hanya bersentuhan (10:00–11:00 dan 11:00–12:00) tidak bentrok.
func cekBentrok(tx *sql.Tx, k Kelas, mulai, selesai time.Time, kecuali int64) (ErrBentrok, error) {
	rows, err := tx.Query(`SELECT k.nama, k.tutor, k.ruang, s.mulai, s.selesai
		FROM sesi s JOIN kelas k ON k.id = s.kelas_id
		WHERE s.id <> ? AND s.status = '' AND s.mulai < ? AND ? < s.selesai ORDER BY s.mulai`,
		kecuali, selesai.Format(formatWaktu), mulai.Format(formatWaktu))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out ErrBentrok
	for rows.Next() {
		var nama, tutor, ruang, m, s string
		if err := rows.Scan(&nama, &tutor, &ruang, &m, &s); err != nil {
			return nil, err
		}
		var sama []string
		if strings.EqualFold(tutor, k.Tutor) {
			sama = append(sama, "tutor "+tutor)
		}
		if strings.EqualFold(ruang, k.Ruang) {
			sama = append(sama, "ruang "+ruang)
		}
		if len(sama) > 0 {
			out = append(out, fmt.Sprintf("%s pada %s: %s sudah dipakai kelas %s (%s–%s)",
				k.Nama, mulai.Format(formatWaktu), strings.Join(sama, " dan "), nama, m, s[11:]))
		}
	}
	return out, rows.Err()
}
