# Konfigurasi & Data Lokal

## Lokasi Data

- **Windows (aktif):** `%LOCALAPPDATA%\tianshi\` (mengikuti `os.UserCacheDir()` + `tianshi`)
- **Linux/macOS (rencana):** `~/.config/tianshi/` *(dukungan OS belum diimplementasikan)*

| File / Folder | Keterangan |
|---|---|
| `session.db` | Kunci login perangkat tertaut. **Jangan di-commit, dibagikan, atau disinkronkan ke cloud.** |
| `messages.db` | Riwayat chat, indeks pencarian FTS5, dan metadata aplikasi |
| `config.json` | Pengaturan privasi |
| `tianshi.lock` | Lock file untuk menjaga maksimal satu koneksi aktif |
| `tianshi.sock` | Unix domain socket (`AF_UNIX`) untuk IPC lokal di Windows 10/11 |
| `tianshi.log` | Log koneksi saat TUI berjalan |
| `media/` | File media sementara selama TUI terbuka; dikosongkan saat dibuka dan ditutup |
| `avatars/` | Cache foto profil |

## `config.json`

File bersifat opsional; jika tidak ada, semua opsi memakai nilai bawaan (`true`).

```json
{
  "centang_biru": true,
  "lihat_status": true
}
```

| Field | Tipe | Bawaan | Keterangan |
|---|---|---|---|
| `centang_biru` | `bool` | `true` | Mengirim tanda baca (centang biru) saat pesan dibuka |
| `lihat_status` | `bool` | ikut `centang_biru` | Memberi tahu pengirim saat statusnya dilihat |

Field yang tidak dikenal akan ditolak oleh parser agar salah ketik nama pengaturan tidak diam-diam mengaktifkan centang biru.

## Info / About Profil

Di **Setelan → Profil → Info**, WhatsApp menggunakan format Info/About sementara (maksimal 50 karakter) dengan pilihan durasi: `1 jam`, `8 jam`, `1 hari` *(bawaan)*, `2 hari`, `1 minggu`, dan `Kustom…` (contoh input: `30m`, `6 jam`, `3 hari`, `1 minggu`; maksimal 30 hari).

## Migrasi Aman dari `whatsli`

Jika sebelumnya kamu memakai versi bernama `whatsli`, data lama tersimpan di `%LOCALAPPDATA%\whatsli\`.

1. **Tutup semua proses `wa.exe` dan `tianshi.exe`** (cek di Task Manager atau PowerShell):
   ```powershell
   Get-Process -Name 'wa','tianshi' -ErrorAction SilentlyContinue
   ```

2. **Buat cadangan (backup)** sebelum memindahkan database:
   ```powershell
   $src = "$env:LOCALAPPDATA\whatsli"
   $bak = "$env:LOCALAPPDATA\whatsli-backup-$(Get-Date -Format 'yyyyMMdd-HHmmss')"
   Copy-Item -Path $src -Destination $bak -Recurse
   ```

3. **Pastikan folder tujuan belum ada** (jangan menimpa data baru secara tidak sengaja):
   ```powershell
   $dst = "$env:LOCALAPPDATA\tianshi"
   if (Test-Path $dst) {
       Write-Warning "Folder tujuan $dst sudah ada. Periksa isinya secara manual sebelum memindahkan."
   } else {
       Move-Item -Path $src -Destination $dst
       Write-Output "Migrasi selesai ke $dst"
   }
   ```

4. Jalankan `.\bin\tianshi.exe`. Setelah login dan riwayat dipastikan aman, folder backup bisa dihapus secara manual bila tidak diperlukan lagi.
