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
	"kurang":  func(a, b int) int { return a - b },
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
	Luar    bool   // tampilan bulan: tanggal dari bulan sebelum/sesudahnya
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

// Pilihan tampilan kalender, seperti tombol Hari/Minggu/Bulan di aplikasi kalender.
const (
	lHari   = "hari"
	lMinggu = "minggu"
	lBulan  = "bulan"
)

// rentang: hari pertama dan jumlah hari yang tampil untuk tanggal d, juga tanggal tujuan tombol ← dan →.
// Tampilan bulan memakai minggu utuh (Senin–Minggu) dari minggu tanggal 1 sampai minggu tanggal terakhir.
func rentang(lihat string, d time.Time) (awal time.Time, n int, lalu, depan time.Time) {
	switch lihat {
	case lHari:
		return d, 1, d.AddDate(0, 0, -1), d.AddDate(0, 0, 1)
	case lBulan:
		p := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.Local)
		awal = senin(p)
		akhir := senin(p.AddDate(0, 1, -1)).AddDate(0, 0, 7)
		return awal, int(akhir.Sub(awal).Hours()/24 + 0.5), p.AddDate(0, -1, 0), p.AddDate(0, 1, 0)
	}
	awal = senin(d)
	return awal, 7, d.AddDate(0, 0, -7), d.AddDate(0, 0, 7)
}

type hariKecil struct {
	Tanggal                              time.Time
	Luar, HariIni, Dipilih, Fokus, Libur bool
}

// bulanKecil menyusun kalender satu bulan (Senin dulu), selalu 6 baris seperti kalender pada umumnya.
// Hari dalam [dari, sampai) disorot sebagai yang sedang dilihat; fokus = tanggal yang sedang dipilih.
func bulanKecil(bulan, dari, sampai, fokus, kini time.Time, libur map[string]bool) [][]hariKecil {
	pertama := time.Date(bulan.Year(), bulan.Month(), 1, 0, 0, 0, 0, time.Local)
	var baris [][]hariKecil
	for m := senin(pertama); len(baris) < 6; m = m.AddDate(0, 0, 7) {
		var b []hariKecil
		for i := 0; i < 7; i++ {
			t := m.AddDate(0, 0, i)
			b = append(b, hariKecil{t, t.Month() != bulan.Month(), t.Equal(kini), !t.Before(dari) && t.Before(sampai), t.Equal(fokus), libur[t.Format(fTgl)]})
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

// susunHari membagi sesi (sudah urut waktu) ke n hari mulai dari awal.
func susunHari(awal time.Time, n int, sesi []Sesi, kini time.Time) []hari {
	minggu := make([]hari, n)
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
		q := url.Values{"minggu": {minggu.Format(fTgl)}} // tanggal yang dilihat; minggu/bulannya dihitung saat tampil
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
		kini := hariSaja(time.Now())
		d := hariSaja(tglForm(r, "minggu", kini)) // tanggal yang sedang dilihat
		// Pilihan tampilan diingat lewat cookie, jadi formulir dan tautan lain cukup membawa tanggal.
		lihat := r.FormValue("lihat")
		if lihat == lHari || lihat == lMinggu || lihat == lBulan {
			http.SetCookie(w, &http.Cookie{Name: "lihat", Value: lihat, Path: "/", MaxAge: 365 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		} else if c, err := r.Cookie("lihat"); err == nil {
			lihat = c.Value
		}
		if lihat != lHari && lihat != lBulan {
			lihat = lMinggu
		}
		awal, n, lalu, depan := rentang(lihat, d)
		akhir := awal.AddDate(0, 0, n)
		// Sesi jadwal rutin dibuat bergulir: selalu ada sampai setahun ke depan (atau sampai tanggal yang dilihat).
		if err := db.Lengkapi(maxWaktu(kini.AddDate(0, 0, cakrawala), akhir)); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		sesi, err := db.SesiAntara(awal, akhir)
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
		liburTampil, err := db.LiburAntara(awal, akhir)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		liburDepan, err := db.LiburAntara(kini, kini.AddDate(1, 0, 0))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		semua := susunHari(awal, n, sesi, time.Now())
		for _, l := range liburTampil {
			semua[int(l.Tanggal.Sub(awal).Hours()/24+0.5)].Libur = l.Nama
		}
		pertama := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.Local) // bulan tanggal yang dilihat
		// Kalender bulan kecil: bulan tanggal yang dilihat. Panah ‹ › kalender kecil hanya mengganti bulannya
		// (parameter "kecil"), tampilan besar tetap.
		kecil := pertama
		if k, err := time.ParseInLocation("2006-01", r.FormValue("kecil"), time.Local); err == nil {
			kecil = k
		}
		liburBulan, err := db.LiburAntara(senin(kecil), senin(kecil).AddDate(0, 0, 42))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		merah := map[string]bool{}
		for _, l := range liburBulan {
			merah[l.Tanggal.Format(fTgl)] = true
		}
		dari, sampai := awal, akhir // yang disorot di kalender kecil: 1 tanggal, 1 baris, atau 1 bulan
		judul := strconv.Itoa(awal.Day()) + " – " + strconv.Itoa(akhir.AddDate(0, 0, -1).Day()) + " " + namaBulan[akhir.AddDate(0, 0, -1).Month()] + " " + strconv.Itoa(akhir.AddDate(0, 0, -1).Year())
		var baris [][]hari
		switch lihat {
		case lHari:
			dari, sampai = d, d // cukup lingkaran tanggal yang dipilih
			judul = tanggal(d)
		case lBulan:
			dari, sampai = pertama, pertama.AddDate(0, 1, 0)
			judul = namaBulanPanjang[d.Month()] + " " + strconv.Itoa(d.Year())
			for i := range semua {
				semua[i].Luar = semua[i].Tanggal.Month() != d.Month()
			}
			for i := 0; i < n; i += 7 {
				baris = append(baris, semua[i:i+7])
			}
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
			"Lihat": lihat, "Judul": judul, "Awal": d, "Tanggal": d, "Lalu": lalu, "Depan": depan, // Awal: tanggal yang dibawa formulir dan tautan agar kembali ke sini
			"Hari": semua, "Baris": baris, "Jumlah": len(sesi), "Kini": kini,
			"JamAwal": jamAwal, "Jams": jams, "GarisKini": garisKini,
			"Bulan": bulanKecil(kecil, dari, sampai, d, kini, merah), "JudulBulan": namaBulanPanjang[kecil.Month()] + " " + strconv.Itoa(kecil.Year()),
			"BulanLalu": kecil.AddDate(0, -1, 0), "BulanDepan": kecil.AddDate(0, 1, 0),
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
