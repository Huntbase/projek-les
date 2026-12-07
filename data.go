package main

import (
	"database/sql"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const fTgl = "2006-01-02"

// Rutin = satu acara les. Bila Ulang, acara itu berulang tiap minggu pada hari-hari di Hari; sesinya tidak
// disimpan satu per satu tapi dihitung saat halaman dibuka, jadi jadwal otomatis berlanjut tanpa batas.
// Acara sekali (Ulang = false) disimpan sebagai rutin satu hari: Hari = hari itu, Sampai = besoknya.
type Rutin struct {
	ID                 int64
	Nama, Tutor, Ruang string
	Ulang              bool
	Hari               int // bit per hari: 1<<time.Monday | 1<<time.Tuesday ...
	JamMulai           int // menit sejak 00:00
	Durasi             int // menit
	Dari               time.Time
	Sampai             *time.Time // acara terakhir sebelum tanggal ini; nil = terus berlanjut
}

type Sesi struct {
	Rutin
	Awal, Akhir time.Time
}

type DB struct{ *sql.DB }

// Perubahan database per versi (PRAGMA user_version). Jangan ubah yang sudah ada; tambahkan di belakang.
var migrasi = []string{
	`CREATE TABLE IF NOT EXISTS rutin(
  id INTEGER PRIMARY KEY,
  nama TEXT NOT NULL, tutor TEXT NOT NULL DEFAULT '', ruang TEXT NOT NULL DEFAULT '',
  hari INTEGER NOT NULL, jam_mulai INTEGER NOT NULL, durasi INTEGER NOT NULL,
  dari TEXT NOT NULL, sampai TEXT);
CREATE TABLE IF NOT EXISTS libur(tanggal TEXT PRIMARY KEY, nama TEXT NOT NULL);` + isiLibur(),
	`ALTER TABLE rutin ADD COLUMN ulang INTEGER NOT NULL DEFAULT 1;
CREATE TABLE batal(rutin_id INTEGER NOT NULL, tanggal TEXT NOT NULL, PRIMARY KEY(rutin_id, tanggal));`,
}

// isiLibur: tanggal merah diisi sekali saja (versi 1), supaya libur yang dihapus admin tidak muncul lagi.
func isiLibur() string {
	var b strings.Builder
	for _, l := range liburAwal {
		b.WriteString("\nINSERT OR IGNORE INTO libur(tanggal, nama) VALUES ('" + l.tanggal + "', '" + strings.ReplaceAll(l.nama, "'", "''") + "');")
	}
	return b.String()
}

func Buka(path string) (*DB, error) {
	sq, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	sq.SetMaxOpenConns(1)
	db := &DB{sq}
	if err := db.perbarui(); err != nil {
		sq.Close()
		return nil, err
	}
	return db, nil
}

func (db *DB) perbarui() error {
	var versi int
	if err := db.QueryRow("PRAGMA user_version").Scan(&versi); err != nil {
		return err
	}
	for ; versi < len(migrasi); versi++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrasi[versi]); err != nil {
			tx.Rollback()
			return err
		}
		if _, err := tx.Exec("PRAGMA user_version = " + strconv.Itoa(versi+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func tglLokal(s string) (time.Time, error) { return time.ParseInLocation(fTgl, s, time.Local) }

func hariSaja(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// ErrIsian = isian formulir tidak sah; pesannya ditampilkan ke admin.
type ErrIsian string

func (e ErrIsian) Error() string { return string(e) }

// rapikan memeriksa isian dan, untuk acara sekali, mengisi Hari dan Sampai dari tanggalnya.
func rapikan(r *Rutin) error {
	r.Nama, r.Tutor, r.Ruang = strings.TrimSpace(r.Nama), strings.TrimSpace(r.Tutor), strings.TrimSpace(r.Ruang)
	switch {
	case r.Nama == "":
		return ErrIsian("Judul wajib diisi.")
	case len(r.Nama) > 80 || len(r.Tutor) > 80 || len(r.Ruang) > 80:
		return ErrIsian("Judul, tutor dan ruang paling panjang 80 huruf.")
	case r.Dari.IsZero():
		return ErrIsian("Isi tanggal.")
	case r.Durasi < 15:
		return ErrIsian("Jam selesai minimal 15 menit setelah jam mulai.")
	case r.JamMulai < 0 || r.JamMulai+r.Durasi > 24*60:
		return ErrIsian("Acara harus selesai sebelum tengah malam.")
	}
	if !r.Ulang {
		r.Hari = 1 << r.Dari.Weekday()
		besok := r.Dari.AddDate(0, 0, 1)
		r.Sampai = &besok
	}
	if r.Hari <= 0 || r.Hari >= 1<<7 {
		return ErrIsian("Pilih minimal satu hari.")
	}
	return nil
}

type pelaksana interface {
	Exec(string, ...any) (sql.Result, error)
}

func sisip(ex pelaksana, r Rutin) (int64, error) {
	res, err := ex.Exec("INSERT INTO rutin(nama, tutor, ruang, ulang, hari, jam_mulai, durasi, dari, sampai) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		r.Nama, r.Tutor, r.Ruang, r.Ulang, r.Hari, r.JamMulai, r.Durasi, r.Dari.Format(fTgl), tglAtauNull(r.Sampai))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func tglAtauNull(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format(fTgl)
}

func (db *DB) TambahRutin(r Rutin) (int64, error) {
	if err := rapikan(&r); err != nil {
		return 0, err
	}
	return sisip(db, r)
}

func (db *DB) Ambil(id int64) (Rutin, error) {
	rs, err := db.cari("WHERE id = ?", id)
	if err != nil {
		return Rutin{}, err
	}
	if len(rs) == 0 {
		return Rutin{}, ErrIsian("Acara tidak ditemukan. Mungkin sudah dihapus.")
	}
	return rs[0], nil
}

func (db *DB) SemuaRutin() ([]Rutin, error) { return db.cari("ORDER BY jam_mulai, nama") }

func (db *DB) cari(sisa string, args ...any) ([]Rutin, error) {
	rows, err := db.Query("SELECT id, nama, tutor, ruang, ulang, hari, jam_mulai, durasi, dari, sampai FROM rutin "+sisa, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rs []Rutin
	for rows.Next() {
		var r Rutin
		var dari string
		var sampai sql.NullString
		if err := rows.Scan(&r.ID, &r.Nama, &r.Tutor, &r.Ruang, &r.Ulang, &r.Hari, &r.JamMulai, &r.Durasi, &dari, &sampai); err != nil {
			return nil, err
		}
		if r.Dari, err = tglLokal(dari); err != nil {
			return nil, err
		}
		if sampai.Valid {
			t, err := tglLokal(sampai.String)
			if err != nil {
				return nil, err
			}
			r.Sampai = &t
		}
		rs = append(rs, r)
	}
	return rs, rows.Err()
}

// Lingkup perubahan acara berulang, seperti di aplikasi kalender.
const (
	lingkupIni        = "ini"        // hanya acara pada tanggal itu
	lingkupBerikutnya = "berikutnya" // acara pada tanggal itu dan sesudahnya
	lingkupSemua      = "semua"
)

// pertama: tanggal acara pertama sebuah rangkaian (hari pertama sejak Dari yang cocok dengan Hari).
func pertama(r Rutin) time.Time {
	d := r.Dari
	for i := 0; i < 7 && r.Hari&(1<<d.Weekday()) == 0; i++ {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// lingkupSah: acara sekali selalu "semua"; "berikutnya" pada acara pertama sama dengan "semua".
func lingkupSah(lama Rutin, pada time.Time, lingkup string) string {
	if !lama.Ulang || (lingkup == lingkupBerikutnya && !pada.After(pertama(lama))) {
		return lingkupSemua
	}
	if lingkup == lingkupIni || lingkup == lingkupBerikutnya {
		return lingkup
	}
	return lingkupSemua
}

// UbahAcara mengganti acara baru.ID yang tampil pada tanggal `pada`.
func (db *DB) UbahAcara(baru Rutin, pada time.Time, lingkup string) error {
	lama, err := db.Ambil(baru.ID)
	if err != nil {
		return err
	}
	lingkup = lingkupSah(lama, pada, lingkup)
	if lingkup == lingkupIni {
		baru.Ulang = false // satu acara yang dipindah/diubah menjadi acara sekali
	}
	if lingkup == lingkupSemua && lama.Ulang && baru.Ulang {
		baru.Dari, baru.Sampai = lama.Dari, lama.Sampai // rangkaian tetap mulai dan berhenti di tanggal yang sama
	}
	if err := rapikan(&baru); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	switch lingkup {
	case lingkupSemua:
		_, err = tx.Exec("UPDATE rutin SET nama = ?, tutor = ?, ruang = ?, ulang = ?, hari = ?, jam_mulai = ?, durasi = ?, dari = ?, sampai = ? WHERE id = ?",
			baru.Nama, baru.Tutor, baru.Ruang, baru.Ulang, baru.Hari, baru.JamMulai, baru.Durasi, baru.Dari.Format(fTgl), tglAtauNull(baru.Sampai), lama.ID)
	case lingkupBerikutnya:
		if _, err = tx.Exec("UPDATE rutin SET sampai = ? WHERE id = ?", pada.Format(fTgl), lama.ID); err == nil {
			_, err = sisip(tx, baru)
		}
	case lingkupIni:
		if _, err = tx.Exec("INSERT OR IGNORE INTO batal(rutin_id, tanggal) VALUES (?, ?)", lama.ID, pada.Format(fTgl)); err == nil {
			_, err = sisip(tx, baru)
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// HapusAcara menghapus acara id yang tampil pada tanggal `pada`.
func (db *DB) HapusAcara(id int64, pada time.Time, lingkup string) error {
	lama, err := db.Ambil(id)
	if err != nil {
		return err
	}
	switch lingkupSah(lama, pada, lingkup) {
	case lingkupIni:
		_, err = db.Exec("INSERT OR IGNORE INTO batal(rutin_id, tanggal) VALUES (?, ?)", id, pada.Format(fTgl))
		return err
	case lingkupBerikutnya:
		_, err = db.Exec("UPDATE rutin SET sampai = ? WHERE id = ?", pada.Format(fTgl), id)
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM batal WHERE rutin_id = ?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM rutin WHERE id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

type kunciBatal struct {
	id  int64
	tgl string
}

// SemuaBatal: acara berulang yang dibatalkan satu tanggal saja. Tabelnya kecil, jadi dimuat semua.
func (db *DB) SemuaBatal() (map[kunciBatal]bool, error) {
	rows, err := db.Query("SELECT rutin_id, tanggal FROM batal")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[kunciBatal]bool{}
	for rows.Next() {
		var k kunciBatal
		if err := rows.Scan(&k.id, &k.tgl); err != nil {
			return nil, err
		}
		m[k] = true
	}
	return m, rows.Err()
}

type Libur struct {
	Tanggal time.Time
	Nama    string
}

func (db *DB) TambahLibur(t time.Time, nama string) error {
	nama = strings.TrimSpace(nama)
	if t.IsZero() || nama == "" {
		return ErrIsian("Isi tanggal dan nama libur.")
	}
	if len(nama) > 80 {
		return ErrIsian("Nama libur paling panjang 80 huruf.")
	}
	_, err := db.Exec("INSERT INTO libur(tanggal, nama) VALUES (?, ?) ON CONFLICT(tanggal) DO UPDATE SET nama = excluded.nama",
		t.Format(fTgl), nama)
	return err
}

func (db *DB) HapusLibur(t time.Time) error {
	_, err := db.Exec("DELETE FROM libur WHERE tanggal = ?", t.Format(fTgl))
	return err
}

// SemuaLibur: tabelnya kecil (puluhan baris per tahun), jadi dimuat semua.
func (db *DB) SemuaLibur() ([]Libur, error) {
	rows, err := db.Query("SELECT tanggal, nama FROM libur ORDER BY tanggal")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ls []Libur
	for rows.Next() {
		var s string
		var l Libur
		if err := rows.Scan(&s, &l.Nama); err != nil {
			return nil, err
		}
		if l.Tanggal, err = tglLokal(s); err != nil {
			return nil, err
		}
		ls = append(ls, l)
	}
	return ls, rows.Err()
}

// susun menghitung acara tiap hari dari `awal` selama n hari. Pada hari libur jadwal rutin tidak diadakan;
// acara sekali yang sengaja dibuat di hari libur tetap tampil.
func susun(rs []Rutin, libur map[string]string, batal map[kunciBatal]bool, awal time.Time, n int) [][]Sesi {
	hasil := make([][]Sesi, n)
	for i := range hasil {
		d := awal.AddDate(0, 0, i)
		tgl := d.Format(fTgl)
		for _, r := range rs {
			if r.Hari&(1<<d.Weekday()) == 0 || d.Before(r.Dari) || (r.Sampai != nil && !d.Before(*r.Sampai)) ||
				(r.Ulang && libur[tgl] != "") || batal[kunciBatal{r.ID, tgl}] {
				continue
			}
			mulai := d.Add(time.Duration(r.JamMulai) * time.Minute)
			hasil[i] = append(hasil[i], Sesi{Rutin: r, Awal: mulai, Akhir: mulai.Add(time.Duration(r.Durasi) * time.Minute)})
		}
		sort.SliceStable(hasil[i], func(a, b int) bool { return hasil[i][a].Awal.Before(hasil[i][b].Awal) })
	}
	return hasil
}
