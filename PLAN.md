# whatsli: client WhatsApp untuk terminal

Satu binary (`wa`) untuk TUI dan CLI. Prioritas utama: **RAM dan CPU serendah mungkin**.

Status: M0 sampai M3 selesai, diuji dengan akun asli. Kode M4 selesai, tinggal dipakai seharian. M5 sedang jalan, menu klik kanan, media di chat, notifikasi, status, kirim file, detail grup, desain sendiri, foto profil, dan ubah profil sudah selesai.

## 1. Tujuan

- Chat harian dari terminal: baca, balas, cari.
- Bisa di-script: `wa send`, `wa search --json`.
- Enteng saat dibiarkan terbuka seharian.
- Lihat dan bikin status dari halaman khusus di TUI (M5).

**Tidak dikerjakan:** blast/bulk message, auto-reply, telepon/video call, multi-akun, channel.

### Target resource

Berdasarkan benchmark kecil tanpa login (DB kosong, history sync buatan): idle 5,5-7,2 MB, idle + TUI 7,9-8,7 MB, puncak history sync 30-31 MB dengan kode streaming asli (20 ribu pesan, termasuk tulis ke SQLite). Hasil dengan akun asli ada di `docs/bench.md`.

| Kondisi | RAM (private working set) | CPU |
|---|---|---|
| TUI idle | < 20 MB | ~0% |
| `wa sync --follow` idle | < 15 MB | ~0% |
| Puncak saat history sync pertama | < 40 MB, lalu turun lagi | bebas |
| `wa search` (tanpa koneksi) | < 20 MB | selesai < 200 ms |

## 2. Stack

| Bagian | Pilihan | Alasan |
|---|---|---|
| Bahasa | Go, versi stabil terbaru | Library WhatsApp paling matang |
| Protokol | `go.mau.fi/whatsmeow` | WebSocket langsung, tanpa browser |
| TUI | `charm.land/bubbletea/v2` | Renderer berbasis cell |
| CLI | `github.com/spf13/cobra` | Subcommand, help, completion |
| Database | `github.com/mattn/go-sqlite3` + FTS5 | SQLite C asli |

**Catatan SQLite di Windows.** Driver ini butuh CGO, jadi perlu `gcc`. Alternatifnya `modernc.org/sqlite`: tanpa `gcc`, tapi umumnya lebih lambat. Driver cuma disentuh di `internal/store`, jadi gampang ditukar kalau `gcc` merepotkan.

## 3. Arsitektur

```
 wa (TUI)      wa send       wa search / chats / read
    |             |                    |
    |      ada pemegang koneksi?       |
    |       ya /        \ tidak        |
    |   titip lewat   konek sendiri,   |
    |     socket      kirim, keluar    |
    v         v           v            v
 +----------------------------+   +-------------+
 | core: whatsmeow            |-->| messages.db |
 | (maksimal satu proses)     |   +-------------+
 +----------------------------+
              |
         session.db
```

### Aturan yang tidak boleh dilanggar

1. **Hanya satu proses yang terhubung ke WhatsApp.** Dua koneksi dengan sesi yang sama akan saling memutus. Dijaga dengan lock file.
2. **Setiap proses yang terhubung wajib menyimpan pesan masuk**, termasuk `wa send` yang cuma sebentar. Caranya: `SynchronousAck` (server baru diberi tahu setelah pesan tersimpan) dan `EnableDecryptedEventBuffer` (hasil dekripsi disimpan dulu, karena satu pesan hanya bisa didekripsi sekali). `wa send` tetap menunggu antrean selesai, dengan batas waktu.
3. **Perintah baca tidak pernah terhubung.** `search`, `chats`, dan `read` cuma membuka SQLite.
4. **Hanya `internal/wa` yang boleh import whatsmeow.** Perubahan API library berhenti di satu package.

IPC memakai Unix socket, yang didukung Windows 10 ke atas. Isinya JSON per baris.

**Perebutan koneksi:** kalau TUI dibuka saat `wa sync --follow` jalan, TUI meminta `sync` berhenti lewat socket lalu mengambil alih. `sync` tidak menyala lagi sendiri. Kalau pemegangnya TUI lain, TUI kedua ditolak.

### Struktur folder

```
cmd/wa/            entry point
internal/app/      siklus hidup, lock, pilih IPC atau koneksi langsung
internal/wa/       adapter whatsmeow
internal/store/    SQLite: migrasi, query, FTS
internal/ipc/      server dan client socket
internal/book/     nama kontak dan teks pesan yang aman ditampilkan
internal/media/    mendekode dan menyiapkan foto, video, dan suara lewat ffmpeg
internal/cli/      perintah Cobra
internal/tui/      Bubble Tea
```

### Lokasi data: `%LOCALAPPDATA%\whatsli\`

- `session.db`: kunci login. **Siapa pun yang menyalin file ini bisa memakai sesi WhatsApp-nya.** Jangan di-commit atau di-sync ke cloud.
- `messages.db`: riwayat chat. Bisa dihapus tanpa login ulang, tapi riwayat lama belum tentu bisa ditarik lagi.
- `wa.lock`, `wa.sock`, `config.json`
- `media/`: file yang dibuka atau disiapkan untuk dikirim selama TUI jalan. Dikosongkan saat TUI dibuka dan ditutup.

## 4. Skema `messages.db`

Skema lengkap ada di `internal/store/schema.sql`. Versinya dicatat di `PRAGMA user_version`.

- **Scroll** memakai posisi terakhir `(ts, rowid)`, bukan `OFFSET`, supaya riwayat panjang tetap cepat.
- **Nama kontak** diambil dari store whatsmeow, tidak disalin.
- **Dua identitas.** Satu orang bisa muncul sebagai nomor telepon dan sebagai LID. JID disamakan di `internal/wa` sebelum disimpan, supaya chat tidak terbelah dua. Bentuk bakunya nomor telepon. LID yang nomornya baru diketahui belakangan digabung lewat `MergeJID`.
- **Pesan yang ditarik** dikosongkan isinya, **pesan sementara** dihapus saat kedaluwarsa, **pesan yang diedit** menimpa versi lama. Selain itu riwayat disimpan selamanya.
- **Pesan sekali lihat** hanya jadi penanda, medianya tidak disimpan.
- **Status** disimpan sementara maksimal 24 jam, tidak masuk riwayat dan pencarian. Tiap orang punya "chat" sendiri dengan JID berawalan `status:`, jadi memakai tabel dan kode yang sama dengan chat biasa.

## 5. Perintah CLI

| Perintah | Fungsi | Terhubung? |
|---|---|---|
| `wa` | Buka TUI | ya |
| `wa login [--phone 62...]` | QR atau kode pairing | ya |
| `wa logout` | Cabut perangkat, hapus sesi dan riwayat lokal setelah konfirmasi. Chat di HP tidak tersentuh | ya |
| `wa send <tujuan> <teks>` | Kirim. Teks `-` berarti baca dari stdin | ya / titip |
| `wa sync [--follow]` | Tarik pesan baru, atau tetap tersambung | ya |
| `wa chats` | Daftar chat | tidak |
| `wa read <chat> [-n 50]` | Tampilkan pesan | tidak |
| `wa search <kata> [--chat x]` | Cari di riwayat lokal | tidak |
| `wa status` | Login, pemegang koneksi, ukuran DB, RAM | tidak |

- Perintah baca punya `--json`, satu objek per baris.
- `wa send budi` **tidak pernah menebak**. Kalau yang cocok lebih dari satu, tampilkan daftarnya dan keluar dengan error.
- Nama yang dibuat orangnya sendiri (bukan dari kontak kita) ditandai `~`. `wa send` menolak nama itu dan meminta nomornya, karena siapa pun bisa memakai nama "Mama".
- Karakter kontrol di pesan dan nama dibuang sebelum ditampilkan, supaya isi pesan orang lain tidak bisa mengendalikan terminal.

## 6. TUI

```
  (logo)  T I A N S H I  │ WhatsApp Terminal Client  ● Tersambung
          (huruf besar)  │ Versi, nomor, jumlah pesan
────────────────────────────────✦─────────────────────────────────
╭──────────────╮╭───────────────────┬──────────────────────────────╮
│ Chat     (3) ││ Chat Terbaru  ✦ 3 │ ◉ Keluarga                   │
│ Status       │├───────────────────┼──────────────────────────────┤
│ Grup         ││ ■   Arsip         │ ◉  Ani                       │
│ Kontak       ││     39 chat     2 │    @Budi ntar malem? 12:55   │
│ Setelan      ││ ◉   Budi    12:58 │         jadi, jam 8 12:58 ✓✓ │
│ Keluar       ││     jadi, jam 8   │────────────────────[+ File]──│
│              ││ ◉   Keluarga 12:40│ > ketik pesan...             │
│              ││     Ani: rapat  3 │                              │
╰──────────────╯╰───────────────────┴──────────────────────────────╯
 [ i ] tulis   [ / ] cari   [ q ] keluar
```

- `j`/`k` gerak, `Enter` buka, `i` tulis, `Esc` kembali, `/` cari, `m` menu pesan, `G` ke pesan terbaru, `q` keluar.
- Saat menulis: `Enter` kirim, `Shift+Enter` baris baru. Banyak terminal Windows membuang Shift-nya, jadi tombolnya juga ditanyakan langsung ke Windows. `Alt+Enter` ikut diterima karena VS Code sering diatur mengirim Shift+Enter dalam bentuk itu.
- Di daftar: `Tab` pindah halaman, `c` kontak, `s` setelan. Arsip adalah baris paling atas di daftar chat, `Esc` atau klik judulnya untuk kembali.
- Pesan sendiri di kanan, orang lain di kiri. Di grup, foto dan nama pengirimnya ada di pesan pertama dari tiap rentetan. Ujung gelembung dibulatkan kalau isi layarnya minimal 24 baris.
- Tag di isi pesan ditulis dengan nama orangnya: nama di kontak, kalau tidak ada nama buatannya sendiri (`~`). Yang tidak dikenal dibiarkan angkanya. `--json` tetap mengeluarkan isi aslinya.
- Detail grup, Profil, dan Privasi memakai halaman yang sama, yaitu kotak-kotak di tempat isi chat (`internal/tui/sheet.go`).
- Halaman Privasi, dari Setelan atau halaman Status: centang biru, lihat status diam-diam, dan siapa yang bisa melihat status kita.
- Foto, stiker, dan video langsung tampil di chat. Selama belum terunduh yang tampil versi buramnya, dan tempatnya sudah pas sejak awal supaya isi chat tidak meloncat.
- Status tampil satu per satu dan jalan sendiri: 5 detik untuk foto dan teks, sepanjang videonya untuk video. `←` `→` atau klik kiri/kanan untuk pindah, `Spasi` untuk jeda. Yang ditandai sudah dilihat cuma yang benar-benar tampil.
- Jumlah pesan baru ada di tiap chat, di menu kiri, dan di judul tab.
- Mouse: klik buka chat, klik foto untuk memperbesar, klik video, stiker, atau suara untuk memutar, scroll, klik kanan buka menu pesan, tarik untuk memblok teks lalu `Ctrl+Shift+C`.
- Pesan dikirim satu per satu supaya urutannya tidak tertukar. Yang gagal kembali ke kotak tulis.
- Chat ditandai dibaca hanya kalau pesan terbarunya kelihatan dan jendelanya sedang aktif.
- Ukuran layar: menu lengkap mulai 110 kolom, tinggal ikon di bawahnya. Di bawah 80 kolom satu panel saja, dan di bawah 50 kolom atau 16 baris tanpa bingkai. Judul besar muncul mulai 100 kolom dan 34 baris, logonya mulai 116 kolom.
- Ikon butuh Nerd Font. Di terminal VS Code dipakai simbol biasa.
- Ornamennya huruf braille berwarna yang dihitung sesuai ukuran layar (`internal/tui/art.go`), 48 gambar yang berulang tanpa sambungan. Tentakel dan kompasnya mengambil rujukan Lord of the Mysteries.
- Emoji gabungan (warna kulit, keluarga) disederhanakan jadi emoji dasarnya di terminal yang menghitung tiap bagiannya sendiri, misalnya VS Code. Tanpa itu garis tepinya bergeser.

## 7. Aturan hemat resource

**RAM**
- Hanya chat yang terbuka yang ada di memori, maksimal 100 pesan.
- **History sync di-streaming, tidak memakai `DownloadHistorySync`.** Fungsi bawaan itu menaruh data terkompresi, hasil dekompresi, dan hasil parse di RAM bersamaan (puncak 125-139 MB di benchmark). Gantinya:
  1. Pasang `ManualHistorySyncDownload = true`. Notifikasinya dicatat di `pending_history` sebelum server diberi tahu, jadi aman kalau proses mati di tengah jalan.
  2. Download blob ke file sementara dengan `DownloadToFile`, lalu dekompresi sambil dibaca.
  3. Baca dua kali: pertama semua data selain chat (terutama mapping nomor-LID), lalu chat satu per satu.
  4. Tiap potongan disuapkan ke `DownloadHistorySync` sebagai payload inline. Dengan begitu whatsmeow tetap menyimpan data internalnya sendiri, dan kita tidak menyalin langkah itu.
  5. Hapus file sementara dan catatan antrean, lalu `debug.FreeOSMemory()` sekali.
- SQLite: maksimal 2 koneksi per database. `cache_size` 2 MB per koneksi untuk `messages.db`, 512 KB untuk `session.db`. Dipasang lewat DSN (`_cache_size=`), karena `PRAGMA` biasa hanya kena ke satu koneksi di pool.
- TUI memanggil `debug.FreeOSMemory()` 5 detik setelah kegiatan terakhir (21 MB jadi 17 MB).
- `GOGC` dan `GOMEMLIMIT` dibiarkan default. Di benchmark, `GOGC=50` + `GOMEMLIMIT=30MiB` tidak menurunkan RAM idle, dan membuat CPU history sync bawaan naik sekitar 4x.
- Media diunduh langsung ke disk, cuma untuk pesan yang kelihatan, paling banyak dua sekaligus, dan dibatalkan waktu pindah chat. Video di atas 16 MB menunggu diklik. Meminta HP mengunggah ulang file yang sudah hilang dari server juga cuma kalau diklik.
- Gambar yang sudah lebih dari satu layar jauhnya dibuang dari memori. Cuma satu yang diputar atau diperbesar sekaligus.
- Tiap gambar dipotong satu baris huruf per potong dan warnanya diringkas jadi 256, supaya menggulir tidak menghitung ulang.
- Foto profil diambil satu per satu untuk baris yang kelihatan, lalu disimpan 7 hari di `avatars/`.
- Dekode dikerjakan `ffmpeg` di proses terpisah, yang ikut mati saat whatsli berakhir. Isinya dari orang lain, jadi jenis filenya dibatasi dan `ffmpeg` tidak boleh membuka alamat lain.
- Foto, stiker, dan video memakai Sixel kalau terminalnya mendukung, misalnya Windows Terminal. Selain itu, dan selalu di VS Code, digambar dengan blok warna.
- Video Sixel ditulis langsung ke terminal dengan palet tetap, 15 gambar per detik. Lewat `tea.Image` menghabiskan lebih dari satu inti CPU.

**CPU**
- Detak cuma jalan (8 kali per detik) selama ada ornamen atau status di layar dan jendelanya sedang aktif. Begitu pindah jendela, CPU nol. Kedip kursor diserahkan ke terminal, dan jam cuma bangun sekali semenit.
- Awan di menu kiri diam di baris yang ada emojinya, karena baris seperti itu selalu ditulis ulang utuh beserta gambar di sebelahnya.
- FPS dibatasi 30. Pesan yang datang beruntun digabung dalam jendela 50-100 ms.
- SQLite: WAL, `synchronous=NORMAL`, tulis per batch.

## 8. Tahapan

Lanjut ke tahap berikutnya hanya kalau syarat selesainya terpenuhi.

### M0: Toolchain dan kerangka
- [x] Install Go: `scoop install go`
- [x] Cek `gcc --version`. Kalau tidak ketemu, masukkan `mingw64\bin` ke PATH atau `scoop install mingw`
- [x] `git init`, `go mod init`, `.gitignore`, struktur folder

**Selesai kalau:** `wa --version` jalan, dan program kecil bisa membuat tabel FTS5.

```powershell
$env:CGO_ENABLED = "1"
go build -tags sqlite_fts5 -ldflags "-s -w" -o bin/wa.exe ./cmd/wa
```

### M1: Login dan simpan pesan
- [x] `wa login` (QR dan kode pairing), `wa logout`
- [x] Lock file, migrasi database, `wa sync --follow`
- [x] History sync streaming (bagian 7), dites dengan membandingkan hasilnya ke parse utuh untuk blob yang sama
- [x] Pesan teks, normalisasi JID

**Selesai kalau:** restart tidak perlu login ulang, pesan yang masuk saat whatsli mati muncul setelah `wa sync`, dan tidak ada pesan ganda.

### M2: CLI
- [x] Ambil teks dari pesan tombol/interaktif (bot, akun bisnis), termasuk yang sudah tersimpan sebagai `other`
- [x] `chats`, `read`, `search`, `status`, `--json`
- [x] `send` lewat koneksi langsung
- [x] IPC, lalu `send` titip ke `sync --follow`

**Selesai kalau:** `wa send` berhasil di kedua jalur, dan pesan yang masuk saat `wa send` berjalan tetap tersimpan.

### M3: Ukur resource
- [x] Catat RAM idle, puncak history sync, dan CPU selama 10 menit idle
- [x] Ukur dengan akun asli, termasuk `wa search`. Ubah `GOGC`/`GOMEMLIMIT` hanya kalau target meleset
- [x] Simpan hasilnya di `docs/bench.md`

**Selesai kalau:** target di bagian 1 tercapai, atau direvisi dengan alasan yang jelas. Kalau meleset jauh, cari penyebabnya sebelum mulai TUI.

### M4: TUI dasar
- [x] Daftar chat, isi chat, kirim, scroll ke riwayat lama
- [x] Folder arsip terpisah seperti di HP. Chat arsip tetap di arsip walau ada pesan baru, tapi jumlah yang belum dibaca kelihatan dari luar
- [x] Unread, status terkirim/dibaca, status koneksi
- [x] Pencarian
- [x] Mouse: klik, scroll, blok teks, menu klik kanan

**Selesai kalau:** bisa dipakai chat teks seharian dan target RAM/CPU masih tercapai.

### M5: Kelengkapan
Urutan disesuaikan kebutuhan:
- [x] Menu klik kanan lengkap: Info pesan, Balas, Salin, Edit, React, Teruskan, Sematkan, Bintang, Hapus. Perubahan dari HP juga diikuti.
- [x] Media di chat: klik untuk membuka foto, stiker, video, dan suara langsung di terminal. Dokumen dan media lain bisa disimpan ke Downloads.
- [x] Notifikasi Windows saat jendela whatsli tidak dilihat.
- [x] Halaman status di TUI: lihat status orang, dan pasang status teks.
- [x] Kirim file, termasuk foto/video untuk status: seret ke terminal, klik `[+ File]`, `f`, atau `Ctrl+O`. Satu file sekali kirim.
- [x] Detail grup dan chat pribadi: klik nama di atas chat, atau `d`. Dari situ bisa ganti nama grup, tambah dan keluarkan anggota, dan keluar grup.
- [x] Desain sendiri: gaya Tianshi, ungu di atas hampir hitam, dengan menu kiri dan daftar chat dua baris.
- [x] Seperti WhatsApp: gelembung kiri-kanan, media langsung tampil, foto profil, status satu per satu dengan cincin, dan arsip di dalam daftar chat.
- [x] Ubah profil dari Setelan: foto, nama, dan info.
- [x] Tag jadi nama, foto di samping nama pengirim, halaman info dan setelan berbentuk kotak, dan privasi status dari Setelan.

## 9. Risiko

| Risiko | Penanganan |
|---|---|
| **Nomor diblokir.** Client tidak resmi melanggar ToS WhatsApp | Nomor cadangan selama development, tanpa fitur massal |
| Protokol berubah, whatsmeow perlu di-update | Versi dikunci di `go.mod`, di-update berkala. Tampilkan pesan jelas kalau client dianggap usang |
| `session.db` bocor | Simpan di folder user, masuk `.gitignore`, `wa logout` mencabut sesi |
| History sync membuat RAM melonjak | Streaming per chat, diukur di M3 |
| Bikin status masih eksperimental di whatsmeow, bisa gagal kalau kontak banyak | Dikerjakan terakhir, mulai dari teks |
| CGO bermasalah di Windows | Tukar ke `modernc.org/sqlite` |

**Testing:** `store` diuji dengan database sementara, `wa` dengan contoh event, `tui` dengan model tanpa koneksi. Tidak ada tes otomatis ke server WhatsApp.

## 10. Keputusan

| Pertanyaan | Keputusan |
|---|---|
| Nomor untuk tes | Nomor cadangan sampai M4 stabil |
| Riwayat saat login pertama | Terbaru saja, bukan full sync |
| Chat yang disimpan | Pribadi dan grup. Channel dibuang |
| Centang biru saat chat dibuka | Ya, bisa dimatikan di `config.json` dengan `{"centang_biru": false}` |
| Orang tahu statusnya dilihat | Ya, bisa diganti dari halaman Privasi. Disimpan sebagai `lihat_status` di `config.json`, terpisah dari centang biru. Kalau belum pernah diganti, ikut centang biru |
| Yang bisa melihat status kita | Setelan yang sama dengan di HP, bisa diubah dari halaman Privasi. whatsmeow cuma bisa membacanya, jadi permintaan ubahnya disusun sendiri dan hasilnya dibaca ulang. Status tidak dipasang kalau daftar yang dikecualikan memakai LID, karena whatsmeow akan tetap mengirim ke orang itu |
| Tombol kirim | `Enter` kirim, `Shift+Enter` baris baru |
| Mouse di TUI | Dipakai, termasuk menu klik kanan seperti WhatsApp |
| Warna | Warna sendiri, termasuk latar, yang dikembalikan ke warna terminal saat keluar |
| Nama di layar | Tianshi. Perintahnya tetap `wa`, dan nama proyek serta folder datanya tetap whatsli |
| Foto profil di daftar dan di gelembung | Tampil kalau terminalnya mendukung Sixel. Selain itu, dan di VS Code, inisial |
| Mengubah profil sendiri | Selalu ditanya dulu dengan Batal yang tersorot, karena kelihatan ke semua orang |
| Siapa yang sudah melihat status kita, dan membalas status | Belum ada |
| Tampil "online" saat TUI terbuka | Tidak. Setelah konek kirim `unavailable` sekali supaya nama tetap muncul di orang lain |
| Login nomor lain saat riwayat lama masih ada | Ditolak sampai `wa logout` |
| Dipakai sendiri atau dirilis | Sendiri dulu |
| Notifikasi | Nama dan isi pesan, termasuk dari chat arsip, kecuali yang dibisukan di HP. Cuma saat jendela whatsli tidak dilihat |
| Cara mengirim foto dan video | Dipilih tiap kali: biasa (foto 1600 px, video 1280 px), kualitas asli, sekali lihat, atau dokumen. Lokasi dan data EXIF dibuang, kecuali dikirim sebagai dokumen |
| Jendela pilih file | Jalan di proses terpisah (`wa pilih-file`), karena Windows memuat sekitar 68 MB komponen Explorer yang tidak dilepas lagi |
| Mengubah grup | Selalu ditanya dulu dengan Batal yang tersorot. Pilihan yang tidak boleh kita pakai di grup itu tidak ditampilkan |
| Detail grup | Diambil dari server tiap kali dibuka, tidak disimpan |
| Foto, video, suara | Baru di-download saat diklik. Butuh `ffmpeg`, `ffplay`, dan `ffprobe` di PATH (satu paket) |

**Batas media lama:** WhatsApp menghapus file dari servernya setelah beberapa minggu. whatsli lalu meminta HP mengunggah ulang, tapi sering gagal karena HP sudah tidak punya filenya atau memakai kunci baru.
