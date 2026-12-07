package main

import (
	_ "embed"
	"flag"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

//go:embed halaman.html
var halamanHTML string

var namaHari = []string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
var namaBulan = []string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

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
	Sesi    []Sesi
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
				minggu[i].Sesi = append(minggu[i].Sesi, s)
			}
		}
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
		data := map[string]any{
			"Awal": awal, "Akhir": awal.AddDate(0, 0, 6), "Lalu": awal.AddDate(0, 0, -7), "Depan": awal.AddDate(0, 0, 7),
			"Hari": susunMinggu(awal, sesi, time.Now()), "Jumlah": len(sesi),
			"Kelas": kelas, "Pesan": r.FormValue("pesan"), "OK": r.FormValue("ok") != "",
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
