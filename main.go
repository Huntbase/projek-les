package main

import (
	_ "embed"
	"flag"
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
var namaBulan = []string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
var namaBulanPanjang = []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func tanggal(t time.Time) string {
	return namaHari[t.Weekday()] + ", " + strconv.Itoa(t.Day()) + " " + namaBulan[t.Month()] + " " + strconv.Itoa(t.Year())
}

func singkat(t time.Time) string { return namaHari[t.Weekday()][:3] }

var tmpl = template.Must(template.New("halaman").Funcs(template.FuncMap{
	"tanggal": tanggal,
	"singkat": singkat,
	"jam":     func(t time.Time) string { return t.Format("15:04") },
	"tgl":     func(t time.Time) string { return t.Format("2006-01-02") },
	"bulan":   func(t time.Time) string { return namaBulan[t.Month()] + " " + strconv.Itoa(t.Year()) },
	"warna":   func(k Kelas) int64 { return k.ID % 6 },
	"menit":   func(s Sesi) int { return int(s.Selesai.Sub(s.Mulai).Minutes()) },
	// dari: menit sejak jam pertama grid, untuk letak kartu
	"dari":     func(t time.Time, jamAwal int) int { return (t.Hour()-jamAwal)*60 + t.Minute() },
	"polaHari": polaHari,
	"namaWD":   func(d time.Weekday) string { return namaHari[d][:3] },
	"bit":      func(mask int, d time.Weekday) bool { return mask&(1<<d) != 0 },
	"angka":    func(d time.Weekday) int { return int(d) },
	"tglPendek": func(t time.Time) string {
		return singkat(t) + " " + strconv.Itoa(t.Day()) + " " + namaBulan[t.Month()] + " " + strconv.Itoa(t.Year())
	},
	// tglTeks: "2026-12-07" → "7 Des 2026"
	"tglTeks": func(s string) string {
		t, err := time.ParseInLocation(fTgl, s, time.Local)
		if err != nil {
			return s
		}
		return strconv.Itoa(t.Day()) + " " + namaBulan[t.Month()] + " " + strconv.Itoa(t.Year())
	},
	// asal: "2026-12-09 15:30" → "Rab 9 Des 15:30"
	"asal": func(s string) string {
		t, err := time.ParseInLocation(formatWaktu, s, time.Local)
		if err != nil {
			return s
		}
		return singkat(t) + " " + strconv.Itoa(t.Day()) + " " + namaBulan[t.Month()] + " " + t.Format("15:04")
	},
}).Parse(halamanHTML))

type hari struct {
	Tanggal time.Time
	HariIni bool
	Libur   string // nama hari libur, kosong bila bukan
	Sesi    []kartu
}

// kartu: sesi plus letaknya di grid jam. Sesi yang bertumpuk jamnya dibagi ke beberapa lajur berdampingan.
type kartu struct {
	Sesi
	Lajur, Lajurs int
}

// bagiLajur memberi lajur pada sesi satu hari (urut jam mulai): tiap kelompok sesi yang saling tumpuk
// dibagi selebar jumlah lajur yang dipakai kelompok itu.
func bagiLajur(ks []kartu) {
	for i := 0; i < len(ks); {
		var akhir []time.Time // jam selesai terakhir per lajur
		selesai := ks[i].Selesai
		j := i
		for ; j < len(ks) && ks[j].Mulai.Before(selesai); j++ {
			l := 0
			for l < len(akhir) && akhir[l].After(ks[j].Mulai) {
				l++
			}
			if l == len(akhir) {
				akhir = append(akhir, ks[j].Selesai)
			} else {
				akhir[l] = ks[j].Selesai
			}
			ks[j].Lajur = l
			selesai = maxWaktu(selesai, ks[j].Selesai)
		}
		for ; i < j; i++ {
			ks[i].Lajurs = len(akhir)
		}
	}
}

// rentangJam: jam pertama dan terakhir grid, paling sedikit 07:00–21:00, melebar bila ada sesi di luar itu.
func rentangJam(sesi []Sesi) (awal, akhir int) {
	awal, akhir = 7, 21
	for _, s := range sesi {
		awal = min(awal, s.Mulai.Hour())
		h := s.Selesai.Hour()
		if s.Selesai.Minute() > 0 {
			h++
		}
		if s.Selesai.Day() != s.Mulai.Day() {
			h = 24
		}
		akhir = max(akhir, h)
	}
	return
}

type hariKecil struct {
	Tanggal                       time.Time
	Luar, HariIni, Dipilih, Libur bool
}

// bulanKecil menyusun kalender satu bulan (Senin dulu) untuk loncat ke minggu mana pun.
func bulanKecil(bulan, awal, kini time.Time, libur map[string]bool) [][]hariKecil {
	pertama := time.Date(bulan.Year(), bulan.Month(), 1, 0, 0, 0, 0, time.Local)
	var baris [][]hariKecil
	for m := senin(pertama); m.Month() == bulan.Month() || m.Before(pertama); m = m.AddDate(0, 0, 7) {
		var b []hariKecil
		for i := 0; i < 7; i++ {
			t := m.AddDate(0, 0, i)
			b = append(b, hariKecil{t, t.Month() != bulan.Month(), t.Equal(kini), senin(t).Equal(awal), libur[t.Format(fTgl)]})
		}
		baris = append(baris, b)
	}
	return baris
}

// urutanHari: Senin dulu, seperti kalender Indonesia.
var urutanHari = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday}

// polaHari: bit hari → "Sen–Jum", "Setiap hari", atau "Sen, Rab, Jum".
func polaHari(mask int) string {
	switch mask {
	case HariKerja:
		return "Sen–Jum"
	case HariKerja | 1<<time.Saturday:
		return "Sen–Sab"
	case 1<<7 - 1:
		return "Setiap hari"
	}
	var nama []string
	for _, h := range urutanHari {
		if mask&(1<<h) != 0 {
			nama = append(nama, namaHari[h][:3])
		}
	}
	return strings.Join(nama, ", ")
}

// susunMinggu membagi sesi (sudah urut waktu) ke tujuh hari mulai dari awal.
func susunMinggu(awal time.Time, sesi []Sesi, kini time.Time) []hari {
	const fTgl = "2006-01-02"
	minggu := make([]hari, 7)
	for i := range minggu {
		t := awal.AddDate(0, 0, i)
		minggu[i] = hari{Tanggal: t, HariIni: t.Format(fTgl) == kini.Format(fTgl)}
		for _, s := range sesi {
			if s.Mulai.Format(fTgl) == t.Format(fTgl) {
				minggu[i].Sesi = append(minggu[i].Sesi, kartu{Sesi: s})
			}
		}
		bagiLajur(minggu[i].Sesi)
	}
	return minggu
}

// senin mengembalikan Senin 00:00 dari minggu yang berisi t.
func senin(t time.Time) time.Time {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	return t.AddDate(0, 0, -(int(t.Weekday())+6)%7)
}

func waktuForm(r *http.Request) (time.Time, error) {
	return time.ParseInLocation(formatWaktu, r.FormValue("tanggal")+" "+r.FormValue("jam"), time.Local)
}

func main() {
	alamat := flag.String("alamat", "127.0.0.1:8080", "alamat server")
	berkas := flag.String("db", "les.db", "berkas database SQLite")
	flag.Parse()

	db, err := Buka(*berkas)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	kembali := func(w http.ResponseWriter, r *http.Request, minggu time.Time, err error) {
		q := url.Values{"minggu": {senin(minggu).Format("2006-01-02")}}
		if err != nil && r.URL.Path == "/pindah" {
			// panel pindah tetap terbuka di tanggal yang dicoba, agar pesan bentrok dan jam kosongnya terlihat
			q.Set("sesi", r.FormValue("id"))
			q.Set("tgl", r.FormValue("tanggal"))
		}
		if err != nil {
			q.Set("pesan", err.Error())
		} else {
			q.Set("ok", "1")
		}
		http.Redirect(w, r, "/?"+q.Encode(), http.StatusSeeOther)
	}
	idForm := func(r *http.Request, nama string) int64 {
		n, _ := strconv.ParseInt(r.FormValue(nama), 10, 64)
		return n
	}
	tglForm := func(r *http.Request, nama string, bawaan time.Time) time.Time {
		t, err := time.ParseInLocation("2006-01-02", r.FormValue(nama), time.Local)
		if err != nil {
			return bawaan
		}
		return t
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		awal := senin(tglForm(r, "minggu", time.Now()))
		kini := hariSaja(time.Now())
		// Sesi jadwal rutin dibuat bergulir: selalu ada sampai setahun ke depan (atau sampai minggu yang dilihat).
		if err := db.Lengkapi(maxWaktu(kini.AddDate(0, 0, cakrawala), awal.AddDate(0, 0, 6))); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		sesi, err := db.SesiAntara(awal, awal.AddDate(0, 0, 7))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		kelas, err := db.SemuaKelas()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		rutin, err := db.RutinAktif(kini)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		liburMinggu, err := db.LiburAntara(awal, awal.AddDate(0, 0, 7))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		liburDepan, err := db.LiburAntara(kini, kini.AddDate(1, 0, 0))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		minggu := susunMinggu(awal, sesi, time.Now())
		for _, l := range liburMinggu {
			minggu[int(l.Tanggal.Sub(awal).Hours()/24+0.5)].Libur = l.Nama
		}
		// Kalender bulan kecil: bulan dari hari Kamis minggu ini (bagian terbesar minggu itu).
		tengah := awal.AddDate(0, 0, 3)
		pertama := time.Date(tengah.Year(), tengah.Month(), 1, 0, 0, 0, 0, time.Local)
		liburBulan, err := db.LiburAntara(senin(pertama), senin(pertama).AddDate(0, 0, 42))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		merah := map[string]bool{}
		for _, l := range liburBulan {
			merah[l.Tanggal.Format(fTgl)] = true
		}
		jamAwal, jamAkhir := rentangJam(sesi)
		var jams []int
		for h := jamAwal; h < jamAkhir; h++ {
			jams = append(jams, h)
		}
		sekarang := time.Now()
		garisKini := -1 // posisi garis "sekarang" dalam menit dari awal grid
		if m := (sekarang.Hour()-jamAwal)*60 + sekarang.Minute(); m >= 0 && sekarang.Hour() < jamAkhir {
			garisKini = m
		}
		data := map[string]any{
			"Awal": awal, "Akhir": awal.AddDate(0, 0, 6), "Lalu": awal.AddDate(0, 0, -7), "Depan": awal.AddDate(0, 0, 7),
			"Hari": minggu, "Jumlah": len(sesi), "Kini": kini,
			"JamAwal": jamAwal, "Jams": jams, "GarisKini": garisKini,
			"Bulan": bulanKecil(tengah, awal, kini, merah), "JudulBulan": namaBulanPanjang[tengah.Month()] + " " + strconv.Itoa(tengah.Year()),
			"BulanLalu": pertama.AddDate(0, -1, 0), "BulanDepan": pertama.AddDate(0, 1, 0),
			"Kelas": kelas, "Rutin": rutin, "Libur": liburDepan, "UrutanHari": urutanHari, "HariKerja": HariKerja,
			"Pesan": r.FormValue("pesan"), "OK": r.FormValue("ok") != "",
		}
		for i := range sesi {
			if strconv.FormatInt(sesi[i].ID, 10) == r.FormValue("sesi") {
				p := &sesi[i]
				tujuan := tglForm(r, "tgl", p.Mulai)
				slot, err := db.JamKosong(p.ID, tujuan)
				if err != nil {
					http.Error(w, err.Error(), 500)
					return
				}
				data["Pilih"], data["Tujuan"], data["Slot"] = p, tujuan, slot
			}
		}
		if err := tmpl.Execute(w, data); err != nil {
			log.Print(err)
		}
	})
	mux.HandleFunc("POST /kelas", func(w http.ResponseWriter, r *http.Request) {
		kembali(w, r, tglForm(r, "minggu", time.Now()), db.TambahKelas(r.FormValue("nama"), r.FormValue("tutor"), r.FormValue("ruang")))
	})
	mux.HandleFunc("POST /sesi", func(w http.ResponseWriter, r *http.Request) {
		mulai, err := waktuForm(r)
		if err != nil {
			kembali(w, r, tglForm(r, "minggu", time.Now()), err)
			return
		}
		menit, _ := strconv.Atoi(r.FormValue("durasi"))
		ulang, _ := strconv.Atoi(r.FormValue("ulang"))
		kembali(w, r, mulai, db.TambahSesi(idForm(r, "kelas"), mulai, time.Duration(menit)*time.Minute, ulang))
	})
	mux.HandleFunc("POST /pindah", func(w http.ResponseWriter, r *http.Request) {
		mulai, err := waktuForm(r)
		if err == nil {
			err = db.PindahSesi(idForm(r, "id"), mulai)
		}
		if err != nil {
			kembali(w, r, tglForm(r, "minggu", time.Now()), err)
			return
		}
		kembali(w, r, mulai, nil)
	})
	mux.HandleFunc("POST /hapus", func(w http.ResponseWriter, r *http.Request) {
		kembali(w, r, tglForm(r, "minggu", time.Now()), db.HapusSesi(idForm(r, "id")))
	})
	mux.HandleFunc("POST /rutin", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		hari := 0
		for _, h := range r.Form["hari"] {
			if n, err := strconv.Atoi(h); err == nil && n >= 0 && n < 7 {
				hari |= 1 << n
			}
		}
		menit, _ := strconv.Atoi(r.FormValue("durasi"))
		mulai := tglForm(r, "mulai", time.Now())
		err := db.TambahRutin(idForm(r, "kelas"), hari, r.FormValue("jam"), time.Duration(menit)*time.Minute, mulai)
		kembali(w, r, mulai, err)
	})
	mux.HandleFunc("POST /rutin/hentikan", func(w http.ResponseWriter, r *http.Request) {
		kembali(w, r, tglForm(r, "minggu", time.Now()), db.HentikanRutin(idForm(r, "id"), tglForm(r, "dari", time.Now())))
	})
	mux.HandleFunc("POST /libur", func(w http.ResponseWriter, r *http.Request) {
		t, err := time.ParseInLocation(fTgl, r.FormValue("tanggal"), time.Local)
		if err == nil {
			err = db.TambahLibur(t, r.FormValue("nama"))
		}
		kembali(w, r, t, err)
	})
	mux.HandleFunc("POST /libur/hapus", func(w http.ResponseWriter, r *http.Request) {
		t, err := time.ParseInLocation(fTgl, r.FormValue("tanggal"), time.Local)
		if err == nil {
			err = db.HapusLibur(t)
		}
		kembali(w, r, tglForm(r, "minggu", time.Now()), err)
	})

	log.Printf("Aplikasi jadwal les berjalan di http://%s (tekan Ctrl+C untuk berhenti)", *alamat)
	log.Fatal(http.ListenAndServe(*alamat, tolakSitusLain(mux)))
}

// tolakSitusLain menolak formulir yang dikirim dari situs lain (pengaman CSRF sederhana).
func tolakSitusLain(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
				http.Error(w, "ditolak", http.StatusForbidden)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}
