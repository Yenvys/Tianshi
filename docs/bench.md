# Hasil Pengukuran RAM dan CPU

Dokumen ini memisahkan **pengujian akun asli** dari **pengujian data buatan** agar pembaca tidak membandingkan skenario yang berbeda seolah-olah setara.

> **Catatan nama binary:** seluruh angka di bawah diambil pada build terdahulu saat executable masih bernama `wa` / `wa.exe` (sebelum rename ke `tianshi` / `tianshi.exe`). Perubahan rename tidak mengubah arsitektur runtime.

## Metodologi Pengujian

- **Metrik RAM:** *private working set* (setara kolom Memory di Task Manager), diambil di Windows melalui `Win32_PerfRawData_PerfProc_Process`.
- **Metrik CPU:** delta `TotalProcessorTime`. Angka seperti `38 ms per detik` berarti **~3,8% dari satu logical CPU**, bukan persentase total kapasitas semua inti CPU komputer.
- **Konfigurasi build:** binary rilis `-tags sqlite_fts5 -ldflags "-s -w"`.
- **Penting:** seluruh angka merupakan sampel pada lingkungan dan kondisi di bawah, **bukan jaminan pemakaian RAM di semua skenario**. Hasil nyata bergantung pada jumlah chat/pesan, media yang dimuat, kondisi koneksi, terminal, konfigurasi sistem, serta durasi aplikasi berjalan.

## Lingkungan Pengujian

- **OS:** Windows 11
- **Terminal:** Windows Terminal (`wt.exe`) untuk uji berdampingan, dan PowerShell klasik (`conhost.exe`) pada sampel awal PID `148` (dicatat terpisah)
- **Dataset akun asli:**
  - Uji 31 Desember 2026: 12 chat berisi pesan, ±20 ribu pesan, 298 nama
  - Uji 1 Januari 2027: ±20 ribu–34,7 ribu pesan (berjalan dengan akun asli)

---

## Pengujian Akun Asli

Kondisi penggunaan nyata — sulit direproduksi secara identik di mesin lain.

### Sync

| Kondisi | Private WS | CPU | Target |
|---|---|---|---|
| `wa sync --follow`, 10 menit (31 Des 2026) | 10,4 MB tertinggi | 61 ms dalam 585 detik (~0%) | < 15 MB, ~0% |

### TUI FULL

| Kondisi | Private WS | CPU | Catatan |
|---|---|---|---|
| Baru dibuka lalu diam (31 Des 2026) | 14,0 MB | — | sebelum redesign/pangkas |
| Usai cari, buka chat, kirim, lalu diam 30 dtk (31 Des 2026) | 17,0 MB | 0 ms, 0 byte ditulis | — |
| Dukungan gambar & notifikasi, diam 20 dtk (31 Des 2026) | 14,7 MB | 0 ms | — |
| Desain baru, diam 65 dtk (31 Des 2026) | 15,2–19,2 MB | 16 ms | versi sebelumnya hari yang sama 16,5–16,8 MB |
| Uji berdampingan di `wt.exe`, fresh idle `t+5s` (`PID 668`, 1 Jan 2027) | 14,39 MB | 0,266 s total | belum membuka chat |
| Uji berdampingan di `wt.exe`, fresh idle `t+12s..23s` (`PID 668`, 1 Jan 2027) | 13,36 MB | 0,266 s total (delta 0 ms / 3 dtk) | `WS 32,50 MB`, `PrivBytes 59,05 MB` |
| Sampel dipakai aktif (`PID 148`, build `16:20:28`, 1 Jan 2027) | 20,21–21,15 MB | 1,422–1,766 s total (delta 0 ms / 3 dtk) | dijalankan lewat `conhost.exe` |

### TUI LITE

| Kondisi | Private WS | CPU | Catatan |
|---|---|---|---|
| Uji awal di `wt.exe`, settled ±25 dtk+ (`PID 5084`, 1 Jan 2027) | 12,34 MB | 0,234 s total (delta 0 ms / 3 dtk) | `WS 31,24 MB`, `PrivBytes 58,39 MB` |
| Uji berdampingan di `wt.exe`, fresh idle `t+5s..12s` (`PID 7520`, 1 Jan 2027) | 12,58 MB | 0,125 s total | belum membuka chat |
| Uji berdampingan di `wt.exe`, fresh idle `t+20s..23s` (`PID 7520`, 1 Jan 2027) | 12,48 MB | 0,125 s total (delta 0 ms / 3 dtk) | `WS 31,43 MB`, `PrivBytes 58,42 MB` |
| Sampel dipakai aktif (`PID 11200`, `16:41`, 1 Jan 2027) | 17,29 MB | 0,609 s total (delta 0 ms / 3 dtk) | `WS 36,99 MB`, `PrivBytes 62,82 MB` |
| Sampel dipakai aktif (`PID 11200`, `16:42`, 1 Jan 2027) | 18,35 MB | 1,547 s total (delta 0 ms / 3 dtk) | `WS 39,19 MB`, `PrivBytes 63,88 MB` |

---

## Pengujian Data Buatan

Pengujian terkontrol dengan jumlah pesan dan kondisi tetap.

### History Sync

| Kondisi | Puncak RAM | Durasi | Target |
|---|---|---|---|
| History sync 20 ribu pesan (data buatan) | 30 MB | 1,8 detik | < 40 MB |

### Chat Rendering

*(CPU dinyatakan per satu logical CPU.)*

| Kondisi | Private WS | CPU | Output ke Terminal |
|---|---|---|---|
| Ornamen bergerak, belum ada chat, 150×45, 12 dtk | 15,1 MB | 38 ms/dtk (~3,8%) | 30 KB/dtk |
| Chat terbuka, 150×45, 12 dtk | 15,3 MB | 30 ms/dtk (~3,0%) | 3 KB/dtk |
| Chat berisi foto, video, dan stiker inline | 17,6 MB | 38 ms/dtk (~3,8%) | 3 KB/dtk |
| Dua keadaan di atas saat jendela tidak aktif | 11,2–13,8 MB | 0 ms | — |
| Logo & judul baru, belum ada chat, 150×45, 12 dtk | 16,1 MB | 57 ms/dtk (~5,7%) | 39 KB/dtk |
| Chat grup dengan foto pengirim | 16,0 MB | 25 ms/dtk (~2,5%) | 5 KB/dtk |
| Chat berisi media dengan gelembung baru | 18,3 MB | 43 ms/dtk (~4,3%) | 5 KB/dtk |
| Halaman Setelan | 16,0 MB | 35 ms/dtk (~3,5%) | 5 KB/dtk |

### Media Rendering

| Kondisi | Private WS | CPU | Keterangan |
|---|---|---|---|
| Foto terbuka lalu diam | 10,3 MB | 0 ms | — |
| Video 480×848, blok warna, 10 fps, 8 dtk | 11,5 MB | 0,53 s | `ffmpeg` terpisah: ~44 MB, ~0,2 s CPU/dtk (~20% satu logical CPU) |
| Video 480×848, Sixel, 15 fps, 8 dtk (gambar uji ramai) | 16,4 MB | 1,17 s | sekitar 2 MB/dtk ke terminal |

### Terminal Output

- Sekali muat ulang layar saat ada pesan baru: ~3,4 ms, digabung paling sering tiap 100 ms.
- Baris dengan emoji ditulis ulang penuh oleh renderer saat berubah; memisahkan ornamen bergerak dari baris media menurunkan output dari `49 KB/dtk` menjadi `3 KB/dtk`.

---

## Pengujian CLI

| Perintah | Private WS | Waktu selesai |
|---|---|---|
| `wa search` satu kata | 9,9 MB | 49 ms |
| `wa search a -n 100000` (sengaja ekstrem) | 25,8 MB | 213 ms |
| `wa chats` | 4,3 MB | 39 ms |
| `wa read` | 5,0 MB | 36 ms |

---

## Pemantauan Jangka Panjang

*(Akun asli, 1 Januari 2027, build terdahulu `wa.exe`.)*

### `--lite` — ±26 menit (`PID 7520`)

| Waktu | Cek | Private WS | Working Set | Private Bytes | CPU Total | Delta CPU (3 dtk) |
|---|---|---|---|---|---|---|
| `16:45` | `t+23s` | 12,48 MB | 31,43 MB | 58,42 MB | 0,125 s | 0 ms |
| `16:46` | #5 | 12,74 MB | 31,74 MB | 58,66 MB | 0,234 s | 0 ms |
| `16:51` | #6 | 12,88 MB | 31,95 MB | 58,79 MB | 0,266 s | 0 ms |
| `16:56` | #7 | 14,25 MB | 34,05 MB | 60,29 MB | 0,484 s | 0 ms |
| `16:58` | manual | 14,51 MB | 34,32 MB | 60,54 MB | 0,547 s | 0 ms |
| `17:01` | #8 | 14,67 MB | 34,48 MB | 60,68 MB | 0,594 s | 0 ms |
| `17:06` | #9 | 15,64 MB | 38,03 MB | 61,66 MB | 0,938 s | 0 ms |
| `17:11` | #10 | 16,05 MB | 38,48 MB | 62,15 MB | 1,203 s | 0 ms |

### FULL — 1 jam (build `dab6b18`, 12 putaran tiap 5 menit)

| Waktu | Cek | PID | Private WS | Working Set | Private Bytes | CPU Total | Delta CPU (3 dtk) | Catatan |
|---|---|---|---|---|---|---|---|---|
| `19:31` | #0 | `10908` | 23,87 MB | 45,86 MB | 69,21 MB | 4,609 s | 0 ms | idle |
| `19:31` | #1 | `10908` | 23,87 MB | 45,86 MB | 69,21 MB | 4,609 s | 0 ms | idle |
| `19:36` | #2 | `10908` | 37,94 MB | 62,50 MB | 83,14 MB | 10,328 s | 312,5 ms | aktif |
| `19:41` | #3 | `14728` | 21,68 MB | 43,19 MB | 66,82 MB | 1,734 s | 0 ms | idle (sesi baru) |
| `19:46` | #4 | `14728` | 30,75 MB | 52,73 MB | 76,24 MB | 11,734 s | 0 ms | idle usai aktif |
| `19:51` | #5 | `14728` | 31,25 MB | 53,36 MB | 76,73 MB | 14,250 s | 31,2 ms | aktivitas ringan |
| `19:56` | #6 | `14728` | 31,46 MB | 53,61 MB | 76,92 MB | 16,984 s | 0 ms | idle |
| `20:01` | #7 | `14728` | 31,16 MB | 53,32 MB | 76,43 MB | 18,156 s | 46,9 ms | aktivitas ringan |
| `20:06` | #8 | `14728` | 30,51 MB | 52,68 MB | 75,80 MB | 18,953 s | 0 ms | idle |
| `20:11` | #9 | `14728` | 30,07 MB | 52,25 MB | 75,26 MB | 20,359 s | 0 ms | idle |
| `20:16` | #10 | `14728` | 30,26 MB | 52,44 MB | 75,48 MB | 20,516 s | 0 ms | idle |
| `20:21` | #11 | `14728` | 43,47 MB | 68,05 MB | 88,72 MB | 23,438 s | 937,5 ms | aktif berat |
| `20:26` | #12 | `14728` | 43,13 MB | 68,00 MB | 88,37 MB | 32,094 s | 109,4 ms | aktif |

Pada seluruh sampel di atas, tidak ada proses `ffmpeg` atau `ffplay` yang tertinggal aktif setelah pemutaran/pengolahan selesai.

---

## Temuan dan Optimasi

- Tanpa pelepasan memori, TUI diam di 21–23 MB setelah mengirim pesan karena runtime Go menahan memori bebas. `debug.FreeOSMemory()` setelah jeda idle (5 detik di FULL, 2 detik di `--lite`) atau saat kehilangan fokus (`BlurMsg`) menurunkannya kembali ke ~17 MB pada dataset 31 Des 2026.
- `GOGC=50` hanya menurunkan 21,2 MB ke 18,7 MB namun memicu GC hampir tiga kali lebih sering, sehingga tetap memakai nilai bawaan.
- Ornamen bergerak pada baris berisi emoji menyebabkan baris ditulis ulang 8 kali per detik (`49 KB/dtk`); menghentikan gerak pada baris tersebut menurunkannya menjadi `3 KB/dtk`.
- `palettegen` tanpa `trim=end_frame=1` membaca seluruh video (2,3 dtk untuk video 14 dtk); dengan `trim=end_frame=1` turun menjadi 0,16 dtk.
- Video Sixel lewat `tea.Image` menghabiskan 8,5 dtk CPU untuk video 8 dtk dan 39 MB RAM (10 fps). Penulis Sixel palet tetap membutuhkan 2–4 ms per frame dibanding 36–74 ms di library. Foto tetap memakai `tea.Image` (~0,4 dtk CPU sekali gambar).

---

## Pengukuran Ulang Build Terbaru (`tianshi.exe`)

Diukur pada **1–2 Januari 2027** dengan binary `bin\tianshi.exe` (`-tags sqlite_fts5 -ldflags "-s -w"`), Windows 11, dataset akun asli ±34.812–34.814 pesan.

### TUI FULL vs `--lite` (berurutan di `wt.exe`, commit `30eb6c5`, `21.199.360` byte)

| Mode | Checkpoint | PID | Private WS | Working Set | Private Bytes | CPU Total | Delta CPU (3 dtk) |
|---|---|---:|---:|---:|---:|---:|---:|
| FULL | `t+5s` | `7880` | 21,43 MB | 42,13 MB | 67,29 MB | 0,797 s | — |
| FULL | `t+12s` | `7880` | 19,93 MB | 40,79 MB | 65,88 MB | 1,000 s | — |
| FULL | `t+20s` | `7880` | 23,75 MB | 44,61 MB | 69,62 MB | 1,328 s | — |
| FULL | `t+23s` | `7880` | 24,09 MB | 44,95 MB | 69,96 MB | 1,469 s | 140,7 ms (~4,7% 1 logical CPU) |
| `--lite` | `t+5s` | `7020` | 14,79 MB | 33,78 MB | 60,65 MB | 0,156 s | — |
| `--lite` | `t+12s` | `7020` | 12,93 MB | 31,93 MB | 58,59 MB | 0,156 s | — |
| `--lite` | `t+20s` | `7020` | 12,93 MB | 31,93 MB | 58,59 MB | 0,156 s | — |
| `--lite` | `t+23s` | `7020` | 12,93 MB | 31,93 MB | 58,59 MB | 0,156 s | 0 ms |

### Pemantauan 12 Sesi (`tianshi.exe` `30eb6c5`, mode FULL idle di `wt.exe`)

| Cek | Waktu | PID | Private WS | Working Set | Private Bytes | CPU Total | Delta CPU (3 dtk) | `ffmpeg`/`ffplay` |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| `#0` *(sebelum restart)* | `23:15:33` | `2548` | 17,63 MB | 37,39 MB | 63,73 MB | 0,797 s | 171,9 ms | 0 |
| `#1` | `23:19:32` | `11276` | 16,11 MB | 36,22 MB | 61,73 MB | 0,797 s | 0 ms | 0 |
| `#2` | `23:24:28` | `11276` | 16,36 MB | 36,60 MB | 61,98 MB | 0,984 s | 0 ms | 0 |
| `#3` | `23:29:29` | `11276` | 16,59 MB | 36,87 MB | 62,58 MB | 1,141 s | 0 ms | 0 |
| `#4` | `23:34:25` | `11276` | 16,46 MB | 36,79 MB | 62,46 MB | 1,406 s | 0 ms | 0 |
| `#5` | `23:39:36` | `11276` | 16,30 MB | 36,64 MB | 62,29 MB | 1,594 s | 31,2 ms | 0 |
| `#6` | `23:44:26` | `11276` | 16,52 MB | 36,88 MB | 62,63 MB | 1,781 s | 0 ms | 0 |
| `#7` | `23:49:26` | `11276` | 16,91 MB | 37,27 MB | 63,04 MB | 1,891 s | 0 ms | 0 |
| `#8` | `23:54:26` | `11276` | 16,89 MB | 37,26 MB | 62,94 MB | 1,969 s | 0 ms | 0 |
| `#9` | `23:59:33` | `11276` | 17,14 MB | 37,59 MB | 63,24 MB | 2,219 s | 0 ms | 0 |
| `#10` | `00:04:27` | `11276` | 16,79 MB | 37,23 MB | 62,76 MB | 2,453 s | 0 ms | 0 |
| `#11` | `00:09:27` | `11276` | 17,28 MB | 37,73 MB | 63,25 MB | 2,609 s | 0 ms | 0 |
| `#12` | `00:14:26` | `11276` | 17,06 MB | 37,51 MB | 63,00 MB | 2,797 s | 0 ms | 0 |

Ringkasan `PID 11276` (`#1`–`#12`, ±55 menit idle tanpa membuka media berat): Private WS `16,11–17,28 MB` (`+0,95 MB`), CPU total `+2,000 s` (~0,06% dari satu logical CPU), delta 3 dtk `0 ms` pada 11 dari 12 sesi, tidak ada proses `ffmpeg`/`ffplay` tertinggal.

### CLI (`tianshi.exe`, commit `7843bda`, `21.176.832` byte)

| Perintah | Private WS puncak (sampel) | Working Set puncak | Waktu hangat | Catatan |
|---|---|---|---|---|
| `tianshi chats` | tidak tersampel | tidak tersampel | 63 ms | selesai lebih cepat dari interval sampel CIM 10 ms |
| `tianshi search yang` | 3,88 MB | 14,10 MB | 77 ms | exit `0` |
| `tianshi read -n 50` | 4,10 MB | 14,74 MB | 63 ms | exit `0` |
| `tianshi search a -n 100000` | 25,14 MB | 36,92 MB | 412 ms | ekstrem, exit `0` |

### Uji Skala Data Buatan (`go test -tags sqlite_fts5`)

| Test | Dataset | Durasi | Memori |
|---|---|---|---|
| `TestHistorySyncBesarStore` (`internal/store`) | 20.000 pesan (`100 × 200`) | 1,85 dtk | — |
| `TestHistoryBesarStreaming` (`internal/wa`) | 19.800 pesan non-status (`99 × 200`, protobuf terkompresi) | 2,38 dtk | `HeapAlloc` 3,77 MB → 3,51 MB |

## Cakupan Uji Keandalan

| Skenario | Status | Test / bukti |
|---|---|---|
| Reconnect setelah internet terputus | Teruji parsial | Penanganan event `Disconnected`, `StreamReplaced`, dan `LoggedOut` teruji di `TestEventKoneksiTerputusDanDiganti` (`internal/wa`); putus-nyambung internet live belum diuji otomatis |
| Pemulihan setelah aplikasi crash | Teruji otomatis (simulasi) | Antrean `pending_history` + sisa `history-*.tmp` bertahan dan diputar ulang setelah reopen (`TestCrashRecoveryAntreanDanTmp`, `internal/wa`); pembersihan socket basi (`TestIPC`, `internal/ipc`); kunci OS Windows dilepas otomatis saat proses mati (`internal/app/lock_windows.go`) |
| History sync dengan dataset besar | Teruji otomatis (data buatan) | 20.000 pesan di `TestHistorySyncBesarStore` (`internal/store`) dan 19.800 pesan streaming di `TestHistoryBesarStreaming` (`internal/wa`); akun asli berskala sangat besar belum diukur ulang |
| Database rusak atau gagal ditulis | Teruji otomatis | File korup gagal bersih saat `Open`, `PRAGMA query_only = ON` menolak `Save`/`SaveHistory`/`AddPending`/`MarkRead` tanpa panic (`TestDatabaseRusakDanGagalTulis`, `internal/store`), dan gagal simpan tidak di-ack (`TestGagalSimpanTidakDiAck`, `internal/wa`) |
| Pengiriman pesan saat koneksi dipegang proses lain | Teruji otomatis | `contendIn` mendelegasikan `send` lewat IPC, meneruskan error dari pemegang koneksi, menolak `stop` saat TUI aktif, dan mengembalikan `ErrLocked` bila socket mati (`TestContendDelegasiSaatTerkunci`, `internal/cli`) |
| Pengujian penggunaan berjam-jam (24 jam+) | Belum diuji | Sampel live terpanjang baru ±55 menit idle pada `tianshi.exe` FULL (`30eb6c5`), 1 jam interaktif pada `wa.exe` FULL (`dab6b18`), dan ±26 menit idle pada `wa.exe` `--lite` |

## Keterbatasan Pengujian

- TUI belum diuji berjalan seharian penuh (24 jam+).
- Pemantauan 12 sesi pada `tianshi.exe` (`30eb6c5`) berlangsung dalam kondisi idle (layar awal tanpa pemutaran media berat); sampel aktif berat masih berasal dari build lama (`wa.exe` `dab6b18`).
- Skenario putus-nyambung koneksi internet nyata dan history sync akun asli berskala sangat besar belum diuji otomatis.
- Pemantauan 1 jam pada `wa.exe` dilakukan selama penggunaan interaktif biasa, bukan skenario otomatis yang bisa diulang identik.
- Pengujian baru dilakukan di Windows 11.
