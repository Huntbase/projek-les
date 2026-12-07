package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

//go:embed halaman.html
var halamanHTML string

var namaHari = []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
var namaBulan = []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

// Urutan kolom kalender: Senin dulu, seperti kalender Indonesia.
var urutHari = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday}

func pendek(wd time.Weekday) string { return namaHari[wd][:3] }
func bln(m time.Month) string       { return namaBulan[m][:3] }

func jamMenit(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

func tglPanjang(t time.Time) string {
	return fmt.Sprintf("%s, %d %s %d", namaHari[t.Weekday()], t.Day(), namaBulan[t.Month()], t.Year())
}

// polaHari: "Sen–Jum", "Sen, Rab, Jum", "Setiap hari".
func polaHari(mask int) string {
	if mask == 1<<7-1 {
		return "Setiap hari"
	}
	var ada []time.Weekday
	for _, wd := range urutHari {
		if mask&(1<<wd) != 0 {
			ada = append(ada, wd)
		}
	}
	berurut := len(ada) >= 3
	for i := 1; i < len(ada); i++ {
		if (ada[i]+6)%7 != (ada[i-1]+6)%7+1 {
			berurut = false
		}
	}
	if berurut {
		return pendek(ada[0]) + "–" + pendek(ada[len(ada)-1])
	}
	nama := make([]string, len(ada))
	for i, wd := range ada {
		nama[i] = pendek(wd)
	}
	return strings.Join(nama, ", ")
}

// ulangi: tulisan pola ulang di detail acara, mis. "Setiap minggu pada hari Senin, Rabu".
func ulangi(r Rutin) string {
	switch {
	case !r.Ulang:
		return ""
	case r.Hari == 1<<7-1:
		return "Setiap hari"
	case r.Hari == hariKerja:
		return "Setiap hari kerja (Senin–Jumat)"
	}
	var nama []string
	for _, wd := range urutHari {
		if r.Hari&(1<<wd) != 0 {
			nama = append(nama, namaHari[wd])
		}
	}
	return "Setiap minggu pada hari " + strings.Join(nama, ", ")
}

// zona: label zona waktu di pojok grid, mis. "GMT+07".
func zona(t time.Time) string {
	_, det := t.Zone()
	tanda := "+"
	if det < 0 {
		tanda, det = "-", -det
	}
	s := fmt.Sprintf("GMT%s%02d", tanda, det/3600)
	if m := det % 3600 / 60; m != 0 {
		s += fmt.Sprintf(":%02d", m)
	}
	return s
}

var tmpl = template.Must(template.New("halaman").Funcs(template.FuncMap{
	"tgl":        func(t time.Time) string { return t.Format(fTgl) },
	"pukul":      func(t time.Time) string { return t.Format("15:04") },
	"jam":        jamMenit,
	"tambah":     func(a, b int) int { return a + b },
	"kurang":     func(a, b int) int { return a - b },
	"pendek":     pendek,
	"tglPanjang": tglPanjang,
	"polaHari":   polaHari,
	"ulangi":     ulangi,
	"bln":        bln,
	"upper":      strings.ToUpper,
	"bagiTujuh":  func(n int) int { return n / 7 },
	"warna":      func(id int64) int64 { return id % 6 },
	"menit":      func(t time.Time) int { return t.Hour()*60 + t.Minute() },
	"lama":       func(s Sesi) int { return int(s.Akhir.Sub(s.Awal).Minutes()) },
}).Parse(halamanHTML))

const (
	lHari   = "hari"
	lMinggu = "minggu"
	lBulan  = "bulan"
	lJadwal = "jadwal" // daftar acara mulai tanggal terpilih
	nJadwal = 30
)

func lihatSah(s string) bool { return s == lHari || s == lMinggu || s == lBulan || s == lJadwal }

const hariKerja = 1<<time.Monday | 1<<time.Tuesday | 1<<time.Wednesday | 1<<time.Thursday | 1<<time.Friday

func senin(t time.Time) time.Time { return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7)) }

// rentang: hari pertama yang tampil, jumlah hari, dan tujuan tombol ‹ ›.
func rentang(lihat string, d time.Time) (awal time.Time, n int, lalu, depan time.Time) {
	switch lihat {
	case lHari:
		return d, 1, d.AddDate(0, 0, -1), d.AddDate(0, 0, 1)
	case lJadwal:
		return d, nJadwal, d.AddDate(0, 0, -nJadwal), d.AddDate(0, 0, nJadwal)
	case lBulan:
		satu := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.Local)
		berikut := satu.AddDate(0, 1, 0)
		awal = senin(satu)
		for !awal.AddDate(0, 0, n).After(berikut.AddDate(0, 0, -1)) { // minggu utuh sampai akhir bulan
			n += 7
		}
		return awal, n, satu.AddDate(0, -1, 0), berikut
	default:
		return senin(d), 7, d.AddDate(0, 0, -7), d.AddDate(0, 0, 7)
	}
}

func judul(lihat string, awal time.Time, n int) string {
	switch lihat {
	case lHari:
		return tglPanjang(awal)
	case lBulan:
		tengah := awal.AddDate(0, 0, 14)
		return namaBulan[tengah.Month()] + " " + strconv.Itoa(tengah.Year())
	}
	b := awal.AddDate(0, 0, n-1)
	switch {
	case awal.Year() != b.Year():
		return fmt.Sprintf("%d %s %d – %d %s %d", awal.Day(), bln(awal.Month()), awal.Year(), b.Day(), bln(b.Month()), b.Year())
	case awal.Month() != b.Month():
		return fmt.Sprintf("%d %s – %d %s %d", awal.Day(), bln(awal.Month()), b.Day(), bln(b.Month()), b.Year())
	}
	return fmt.Sprintf("%d – %d %s %d", awal.Day(), b.Day(), namaBulan[b.Month()], b.Year())
}

type kartu struct {
	Sesi
	Lajur, Lajurs int
}

// bagiLajur: les yang jamnya bertumpuk ditaruh berdampingan. ss harus urut menurut jam mulai.
func bagiLajur(ss []Sesi) []kartu {
	out := make([]kartu, len(ss))
	var akhirLajur []time.Time
	var akhirGrup time.Time
	grup := 0
	tutup := func(j int) {
		for k := grup; k < j; k++ {
			out[k].Lajurs = len(akhirLajur)
		}
	}
	for i, s := range ss {
		if i > 0 && !s.Awal.Before(akhirGrup) {
			tutup(i)
			grup, akhirLajur = i, akhirLajur[:0]
		}
		l := 0
		for l < len(akhirLajur) && akhirLajur[l].After(s.Awal) {
			l++
		}
		if l == len(akhirLajur) {
			akhirLajur = append(akhirLajur, s.Akhir)
		} else {
			akhirLajur[l] = s.Akhir
		}
		out[i] = kartu{Sesi: s, Lajur: l}
		if s.Akhir.After(akhirGrup) {
			akhirGrup = s.Akhir
		}
	}
	tutup(len(ss))
	return out
}

type hariTampil struct {
	Tanggal       time.Time
	HariIni, Luar bool
	Libur         string
	Kartu         []kartu
	GarisKini     int // menit dari jam pertama grid; -1 bila tidak tampil
}

type sel struct {
	Tanggal                         time.Time
	Luar, Kini, Pilih, Fokus, Merah bool
}

// kalenderKecil: selalu 6 baris supaya tingginya tidak berubah-ubah.
func kalenderKecil(bulan, awal time.Time, n int, lihat string, d, kini time.Time, libur map[string]string) []sel {
	mulai := senin(bulan)
	akhir := awal.AddDate(0, 0, n)
	out := make([]sel, 42)
	for i := range out {
		t := mulai.AddDate(0, 0, i)
		pilih := !t.Before(awal) && t.Before(akhir)
		if lihat == lBulan {
			pilih = t.Month() == d.Month() && t.Year() == d.Year()
		}
		out[i] = sel{Tanggal: t, Luar: t.Month() != bulan.Month(), Kini: t.Equal(kini), Pilih: pilih,
			Fokus: t.Equal(d), Merah: libur[t.Format(fTgl)] != "" || t.Weekday() == time.Sunday}
	}
	return out
}

type aplikasi struct{ db *DB }

func (a *aplikasi) halaman(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lihat := q.Get("lihat")
	if lihatSah(lihat) {
		http.SetCookie(w, &http.Cookie{Name: "lihat", Value: lihat, Path: "/", MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode})
	} else if c, err := r.Cookie("lihat"); err == nil && lihatSah(c.Value) {
		lihat = c.Value
	} else {
		lihat = lMinggu
	}

	sekarang := time.Now()
	kini := hariSaja(sekarang)
	d, err := tglLokal(q.Get("tgl"))
	if err != nil {
		d = kini
	}
	awal, n, lalu, depan := rentang(lihat, d)

	rs, err := a.db.SemuaRutin()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	ls, err := a.db.SemuaLibur()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	batal, err := a.db.SemuaBatal()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	libur := map[string]string{}
	for _, l := range ls {
		libur[l.Tanggal.Format(fTgl)] = l.Nama
	}

	perHari := susun(rs, libur, batal, awal, n)
	hari := make([]hariTampil, n)
	jumlah := 0
	for i := range hari {
		t := awal.AddDate(0, 0, i)
		h := hariTampil{Tanggal: t, HariIni: t.Equal(kini), Libur: libur[t.Format(fTgl)], Kartu: bagiLajur(perHari[i]),
			Luar: lihat == lBulan && t.Month() != d.Month(), GarisKini: -1}
		if h.HariIni {
			h.GarisKini = sekarang.Hour()*60 + sekarang.Minute()
		}
		if !h.Luar {
			jumlah += len(h.Kartu)
		}
		hari[i] = h
	}
	jams := make([]int, 24) // grid 24 jam penuh, digulir; saat dibuka langsung ke sekitar jam sekarang
	for j := range jams {
		jams[j] = j
	}

	bulanKecil := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.Local)
	if k, err := time.ParseInLocation("2006-01", q.Get("kecil"), time.Local); err == nil {
		bulanKecil = k
	}

	var aktif []Rutin // jadwal rutin yang masih berjalan; yang sudah berhenti tetap terlihat di kalender
	for _, r := range rs {
		if r.Ulang && (r.Sampai == nil || r.Sampai.After(kini)) {
			aktif = append(aktif, r)
		}
	}
	var liburDekat []Libur
	for _, l := range ls {
		if !l.Tanggal.Before(kini) && len(liburDekat) < 6 {
			liburDekat = append(liburDekat, l)
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	err = tmpl.Execute(w, map[string]any{
		"Lihat": lihat, "Judul": judul(lihat, awal, n), "Tanggal": d, "Lalu": lalu, "Depan": depan,
		"Hari": hari, "Jams": jams, "Zona": zona(sekarang), "Kini": sekarang.Hour()*60 + sekarang.Minute(), "Jumlah": jumlah, "UrutHari": urutHari, "NamaHari": namaHari,
		"Kecil":      kalenderKecil(bulanKecil, awal, n, lihat, d, kini, libur),
		"JudulKecil": namaBulan[bulanKecil.Month()] + " " + strconv.Itoa(bulanKecil.Year()),
		"KecilLalu":  bulanKecil.AddDate(0, -1, 0).Format("2006-01"), "KecilDepan": bulanKecil.AddDate(0, 1, 0).Format("2006-01"),
		"Rutin": aktif, "LiburDekat": liburDekat, "HariIni": kini,
		"Kembali": r.URL.RequestURI(), "Pesan": q.Get("pesan"), "Galat": q.Get("galat"),
	})
	if err != nil {
		log.Print(err)
	}
}

// kembali mengarahkan ke halaman asal (hanya alamat di situs ini) dengan pesan.
func kembali(w http.ResponseWriter, r *http.Request, err error, ok string) {
	u, e := url.Parse(r.FormValue("kembali"))
	if e != nil || u.Host != "" || u.Scheme != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		u = &url.URL{Path: "/"}
	}
	q := u.Query()
	q.Del("pesan")
	q.Del("galat")
	var isian ErrIsian
	switch {
	case errors.As(err, &isian):
		q.Set("galat", string(isian))
	case err != nil:
		log.Print(err)
		q.Set("galat", "Gagal menyimpan. Coba lagi.")
	default:
		q.Set("pesan", ok)
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusSeeOther)
}

// satuSitus menolak formulir yang dikirim dari situs lain (CSRF).
func satuSitus(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
			http.Error(w, "Ditolak", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			if u, err := url.Parse(o); err != nil || u.Host != r.Host {
				http.Error(w, "Ditolak", http.StatusForbidden)
				return
			}
		}
		h(w, r)
	}
}

func idDari(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.FormValue("id"), 10, 64)
	if err != nil {
		return 0, ErrIsian("Data tidak ditemukan.")
	}
	return id, nil
}

// bacaAcara membaca formulir acara (buat atau ubah).
func bacaAcara(r *http.Request) (Rutin, error) {
	r.ParseForm()
	rt := Rutin{Nama: r.FormValue("nama"), Tutor: r.FormValue("tutor"), Ruang: r.FormValue("ruang")}
	var err error
	if rt.Dari, err = tglLokal(r.FormValue("tanggal")); err != nil {
		return rt, ErrIsian("Isi tanggal.")
	}
	mulai, err1 := time.Parse("15:04", r.FormValue("mulai"))
	selesai, err2 := time.Parse("15:04", r.FormValue("selesai"))
	if err1 != nil || err2 != nil {
		return rt, ErrIsian("Isi jam mulai dan jam selesai, contoh 15:00.")
	}
	rt.JamMulai = mulai.Hour()*60 + mulai.Minute()
	akhir := selesai.Hour()*60 + selesai.Minute()
	if akhir == 0 {
		akhir = 24 * 60 // selesai 00:00 = tengah malam
	}
	rt.Durasi = akhir - rt.JamMulai
	switch r.FormValue("ulang") {
	case "", "sekali":
	case "harian":
		rt.Ulang, rt.Hari = true, 1<<7-1
	case "mingguan":
		rt.Ulang, rt.Hari = true, 1<<rt.Dari.Weekday()
	case "harikerja":
		rt.Ulang, rt.Hari = true, hariKerja
	case "pilih":
		rt.Ulang = true
		for _, s := range r.Form["hari"] {
			if h, err := strconv.Atoi(s); err == nil && h >= 0 && h < 7 {
				rt.Hari |= 1 << h
			}
		}
	default:
		return rt, ErrIsian("Pilihan ulangi tidak dikenal.")
	}
	return rt, nil
}

func (a *aplikasi) buatAcara(w http.ResponseWriter, r *http.Request) {
	rt, err := bacaAcara(r)
	if err == nil {
		_, err = a.db.TambahRutin(rt)
	}
	kembali(w, r, err, "Acara "+strings.TrimSpace(rt.Nama)+" disimpan.")
}

func (a *aplikasi) ubahAcara(w http.ResponseWriter, r *http.Request) {
	rt, err := bacaAcara(r)
	if err == nil {
		rt.ID, err = idDari(r)
	}
	var pada time.Time
	if err == nil {
		if pada, err = tglLokal(r.FormValue("pada")); err != nil {
			err = ErrIsian("Tanggal acara tidak sah.")
		}
	}
	if err == nil {
		err = a.db.UbahAcara(rt, pada, r.FormValue("lingkup"))
	}
	kembali(w, r, err, "Acara diubah.")
}

func (a *aplikasi) hapusAcara(w http.ResponseWriter, r *http.Request) {
	id, err := idDari(r)
	var pada time.Time
	if err == nil {
		if pada, err = tglLokal(r.FormValue("pada")); err != nil {
			err = ErrIsian("Tanggal acara tidak sah.")
		}
	}
	if err == nil {
		err = a.db.HapusAcara(id, pada, r.FormValue("lingkup"))
	}
	kembali(w, r, err, "Acara dihapus.")
}

func (a *aplikasi) tambahLibur(w http.ResponseWriter, r *http.Request) {
	t, err := tglLokal(r.FormValue("tanggal"))
	if err != nil {
		kembali(w, r, ErrIsian("Isi tanggal libur."), "")
		return
	}
	kembali(w, r, a.db.TambahLibur(t, r.FormValue("nama")), "Libur disimpan. Les pada tanggal itu otomatis tidak diadakan.")
}

func (a *aplikasi) hapusLibur(w http.ResponseWriter, r *http.Request) {
	t, err := tglLokal(r.FormValue("tanggal"))
	if err == nil {
		err = a.db.HapusLibur(t)
	} else {
		err = ErrIsian("Tanggal libur tidak sah.")
	}
	kembali(w, r, err, "Libur dihapus. Les pada tanggal itu diadakan lagi.")
}

func main() {
	alamat := flag.String("alamat", "127.0.0.1:8080", "alamat server")
	berkas := flag.String("db", "jadwal.db", "berkas database SQLite")
	flag.Parse()

	db, err := Buka(*berkas)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	a := &aplikasi{db}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.halaman)
	mux.HandleFunc("POST /acara", satuSitus(a.buatAcara))
	mux.HandleFunc("POST /acara/ubah", satuSitus(a.ubahAcara))
	mux.HandleFunc("POST /acara/hapus", satuSitus(a.hapusAcara))
	mux.HandleFunc("POST /libur", satuSitus(a.tambahLibur))
	mux.HandleFunc("POST /libur/hapus", satuSitus(a.hapusLibur))

	log.Printf("Jadwal Les berjalan di http://%s", *alamat)
	log.Fatal(http.ListenAndServe(*alamat, mux))
}
