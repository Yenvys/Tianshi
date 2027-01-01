# Hasil ukur RAM dan CPU

Diukur 31 Desember 2026 di Windows 11 dengan binary rilis (`-ldflags "-s -w"`). RAM adalah *private working set*, angka yang sama dengan kolom Memory di Task Manager. Akun asli: 12 chat berisi pesan, 20 ribu pesan, 298 nama.

| Kondisi | Hasil | Target |
|---|---|---|
| `wa sync --follow`, 10 menit, akun asli | 10,4 MB tertinggi, CPU 61 ms dalam 585 detik | < 15 MB, ~0% |
| `wa` (TUI) baru dibuka lalu diam, akun asli | 14,0 MB | < 20 MB |
| `wa` (TUI) setelah cari, buka chat, dan kirim, lalu diam 30 detik, akun asli | 17,0 MB, CPU 0 ms, 0 byte ditulis ke layar | < 20 MB, ~0% |
| History sync 20 ribu pesan (data buatan) | puncak 30 MB, 1,8 detik | < 40 MB |
| `wa search` satu kata | 9,9 MB, 49 ms | < 20 MB, < 200 ms |
| `wa search a -n 100000` (sengaja ekstrem) | 25,8 MB, 213 ms | - |
| `wa chats` | 4,3 MB, 39 ms | - |
| `wa read` | 5,0 MB, 36 ms | - |
| `wa` (TUI) dengan dukungan gambar dan notifikasi, diam 20 detik, akun asli | 14,7 MB, CPU 0 ms | < 20 MB, ~0% |
| `wa` (TUI) dengan desain baru, diam 65 detik, akun asli | 15,2-19,2 MB, CPU 16 ms. Versi sebelumnya di hari yang sama 16,5-16,8 MB | < 20 MB, ~0% |
| Ornamen bergerak, belum ada chat terbuka, 150x45, 12 detik (data buatan, 1 Januari 2027) | 15,1 MB, CPU 38 ms per detik (3,8% dari satu inti), 30 KB per detik ke terminal | < 20 MB |
| Chat terbuka, 150x45, 12 detik (data buatan) | 15,3 MB, CPU 30 ms per detik, 3 KB per detik ke terminal | < 20 MB |
| Chat berisi foto, video, dan stiker yang langsung tampil (data buatan) | 17,6 MB, CPU 38 ms per detik, 3 KB per detik ke terminal | < 20 MB |
| Dua keadaan di atas waktu jendelanya tidak aktif (data buatan) | 11,2-13,8 MB, CPU 0 ms | < 20 MB, ~0% |
| Logo dan judul baru, belum ada chat terbuka, 150x45, 12 detik (data buatan, diukur bersamaan dengan tiga baris di bawah) | 16,1 MB, CPU 57 ms per detik, 39 KB per detik ke terminal | < 20 MB |
| Chat grup dengan foto pengirim (data buatan) | 16,0 MB, CPU 25 ms per detik, 5 KB per detik ke terminal | < 20 MB |
| Chat berisi media dengan gelembung baru (data buatan) | 18,3 MB, CPU 43 ms per detik, 5 KB per detik ke terminal | < 20 MB |
| Halaman Setelan (data buatan) | 16,0 MB, CPU 35 ms per detik, 5 KB per detik ke terminal | < 20 MB |
| Foto terbuka lalu diam (data buatan) | 10,3 MB, CPU 0 ms | < 20 MB, ~0% |
| Video 480x848 dengan blok warna, 10 gambar per detik, 8 detik (data buatan) | 11,5 MB, CPU 0,53 detik. `ffmpeg` terpisah: 44 MB, sekitar 0,2 detik CPU per detik | - |
| Video 480x848 dengan Sixel, 15 gambar per detik, 8 detik (gambar uji yang ramai) | 16,4 MB, CPU 1,17 detik, sekitar 2 MB per detik ke terminal | - |

Sekali muat ulang layar (ada pesan baru) memakan sekitar 3,4 ms, paling sering tiap 100 ms.

## Temuan

- Tanpa penanganan, TUI diam di 21-23 MB setelah dipakai mengirim, karena Go menahan memori yang sudah tidak dipakai. `debug.FreeOSMemory()` 5 detik setelah kegiatan terakhir menurunkannya ke 17 MB. Timernya mati saat diam, jadi tidak ada biaya CPU.
- `GOGC=50` cuma menurunkan 21,2 MB ke 18,7 MB dan membuat GC jalan hampir tiga kali lebih sering, jadi tidak dipakai.
- Baris yang berisi emoji selalu ditulis ulang utuh oleh renderer kalau ada yang berubah di baris itu. Awan yang bergerak di sebelahnya membuat potongan foto di baris itu ikut dikirim 8 kali per detik (49 KB per detik). Setelah awannya diam di baris seperti itu, jadi 3 KB per detik.
- Gambar pertama video: `palettegen` menunggu seluruh videonya dibaca, 2,3 detik untuk video 14 detik. Dengan `trim=end_frame=1` jadi 0,16 detik.
- Video Sixel lewat `tea.Image` memakan 8,5 detik CPU untuk 8 detik video dan 39 MB, walau cuma 10 gambar per detik. Penulis Sixel sendiri dengan palet tetap butuh 2-4 ms per gambar, dibanding 36-74 ms di library-nya. Foto tetap lewat `tea.Image`, sekali gambar sekitar 0,4 detik CPU.

## Belum diukur

- TUI dipakai seharian penuh.
- Ornamen, foto profil, dan media yang langsung tampil dengan akun asli.
- Puncak history sync dengan akun asli. Angka di atas memakai data buatan.
