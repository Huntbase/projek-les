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

var tmpl = template.Must(template.New("halaman").Funcs(template.FuncMap{
	"tanggal": tanggal,
	"jam":     func(t time.Time) string { return t.Format("15:04") },
	"tgl":     func(t time.Time) string { return t.Format("2006-01-02") },
	"mod6":    func(id int64) int64 { return id % 6 }, // warna kelas, sama dengan blok.Warna
	"singkat": func(t time.Time) string { return namaHari[t.Weekday()][:3] },
	"bulan":   func(t time.Time) string { return namaBulan[t.Month()] + " " + strconv.Itoa(t.Year()) },
}).Parse(halamanHTML))

type blok struct {
	Sesi
	Atas, Tinggi int     // posisi dalam piksel dari jam awal kalender; 1 menit = 1 piksel
	Kiri, Lebar  float64 // persen lebar kolom, agar sesi yang jamnya bersamaan tampil berdampingan
	Warna        int64
}

type hari struct {
	Tanggal time.Time
	HariIni bool
	Blok    []blok
}

// susunMinggu menaruh sesi ke kolom hari. Rentang jam minimal 07:00–21:00, melebar bila ada sesi di luarnya.
func susunMinggu(awal time.Time, sesi []Sesi, kini time.Time) (minggu []hari, jamAwal, jamAkhir int) {
	jamAwal, jamAkhir = 7, 21
	for _, s := range sesi {
		jamAwal = min(jamAwal, s.Mulai.Hour())
		akhir := s.Selesai.Hour()
		if s.Selesai.Minute() > 0 {
			akhir++
		}
		if s.Selesai.Day() != s.Mulai.Day() {
			akhir = 24 // lewat tengah malam: dipotong di akhir hari
		}
		jamAkhir = max(jamAkhir, akhir)
	}
	const fTgl = "2006-01-02"
	minggu = make([]hari, 7)
	for i := range minggu {
		t := awal.AddDate(0, 0, i)
		minggu[i] = hari{Tanggal: t, HariIni: t.Format(fTgl) == kini.Format(fTgl)}
		var hs []Sesi
		for _, s := range sesi {
			if s.Mulai.Format(fTgl) == t.Format(fTgl) {
				hs = append(hs, s)
			}
		}
		// Bagi ke lajur: sesi masuk lajur pertama yang sudah kosong saat ia mulai.
		// shortcut: semua sesi di hari itu selebar 1/(lajur terbanyak), walau tidak semuanya bertumpuk; cukup untuk beberapa kelas per hari.
		var ujung []time.Time
		lajur := make([]int, len(hs))
		for j, s := range hs {
			l := 0
			for l < len(ujung) && ujung[l].After(s.Mulai) {
				l++
			}
			if l == len(ujung) {
				ujung = append(ujung, s.Selesai)
			} else {
				ujung[l] = s.Selesai
			}
			lajur[j] = l
		}
		for j, s := range hs {
			atas := (s.Mulai.Hour()-jamAwal)*60 + s.Mulai.Minute()
			tinggi := min(int(s.Selesai.Sub(s.Mulai).Minutes()), (jamAkhir-jamAwal)*60-atas)
			n := float64(len(ujung))
			minggu[i].Blok = append(minggu[i].Blok, blok{Sesi: s, Atas: atas, Tinggi: tinggi,
				Kiri: float64(lajur[j]) / n * 100, Lebar: 100 / n, Warna: s.Kelas.ID % 6})
		}
	}
	return minggu, jamAwal, jamAkhir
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
			q.Set("sesi", r.FormValue("id")) // panel pindah tetap terbuka agar pesan bentrok terlihat di sesinya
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
	mingguForm := func(r *http.Request) time.Time {
		t, err := time.ParseInLocation("2006-01-02", r.FormValue("minggu"), time.Local)
		if err != nil {
			return time.Now()
		}
		return t
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		awal := senin(mingguForm(r))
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
		minggu, jamAwal, jamAkhir := susunMinggu(awal, sesi, time.Now())
		var jam []int
		for j := jamAwal; j < jamAkhir; j++ {
			jam = append(jam, j)
		}
		var pilih *Sesi
		for i := range sesi {
			if strconv.FormatInt(sesi[i].ID, 10) == r.FormValue("sesi") {
				pilih = &sesi[i]
			}
		}
		err = tmpl.Execute(w, map[string]any{
			"Awal": awal, "Akhir": awal.AddDate(0, 0, 6), "Lalu": awal.AddDate(0, 0, -7), "Depan": awal.AddDate(0, 0, 7),
			"Hari": minggu, "Jam": jam, "Tinggi": len(jam) * 60, "Jumlah": len(sesi), "Pilih": pilih,
			"Kelas": kelas, "Pesan": r.FormValue("pesan"), "OK": r.FormValue("ok") != "",
		})
		if err != nil {
			log.Print(err)
		}
	})
	mux.HandleFunc("POST /kelas", func(w http.ResponseWriter, r *http.Request) {
		kembali(w, r, mingguForm(r), db.TambahKelas(r.FormValue("nama"), r.FormValue("tutor"), r.FormValue("ruang")))
	})
	mux.HandleFunc("POST /sesi", func(w http.ResponseWriter, r *http.Request) {
		mulai, err := waktuForm(r)
		if err != nil {
			kembali(w, r, mingguForm(r), err)
			return
		}
		menit, _ := strconv.Atoi(r.FormValue("durasi"))
		ulang, _ := strconv.Atoi(r.FormValue("ulang"))
		kembali(w, r, mulai, db.TambahSesi(idForm(r, "kelas"), mulai, time.Duration(menit)*time.Minute, ulang))
	})
	mux.HandleFunc("POST /pindah", func(w http.ResponseWriter, r *http.Request) {
		mulai, err := waktuForm(r)
		if err != nil {
			kembali(w, r, mingguForm(r), err)
			return
		}
		err = db.PindahSesi(idForm(r, "id"), mulai)
		if err != nil {
			kembali(w, r, mingguForm(r), err)
			return
		}
		kembali(w, r, mulai, nil)
	})
	mux.HandleFunc("POST /hapus", func(w http.ResponseWriter, r *http.Request) {
		kembali(w, r, mingguForm(r), db.HapusSesi(idForm(r, "id")))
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
