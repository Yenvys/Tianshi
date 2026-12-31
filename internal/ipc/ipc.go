// Package ipc menitipkan perintah ke proses yang sedang memegang koneksi. Isinya satu JSON per arah.
package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"time"
)

type Request struct {
	Cmd  string `json:"cmd"`
	Chat string `json:"chat,omitempty"`
	Text string `json:"text,omitempty"`
}

type Response struct {
	ID    string `json:"id,omitempty"`
	Error string `json:"error,omitempty"`
}

// Listen hanya boleh dipanggil pemegang wa.lock, karena sisa socket lama langsung dihapus.
func Listen(path string) (net.Listener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return net.Listen("unix", path)
}

func Serve(ctx context.Context, l net.Listener, handle func(Request) Response) {
	defer context.AfterFunc(ctx, func() { l.Close() })()
	defer l.Close()
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			var req Request
			if err := json.NewDecoder(io.LimitReader(conn, 1<<20)).Decode(&req); err != nil {
				return
			}
			json.NewEncoder(conn).Encode(handle(req))
		}()
	}
}

func Call(path string, req Request) (resp Response, err error) {
	conn, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		return resp, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Minute))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return resp, err
	}
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return resp, errors.New("tidak ada jawaban, pesan mungkin sudah terkirim. Cek dulu sebelum mengirim ulang")
	}
	if resp.Error != "" {
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}

// IsDown: tidak ada yang mendengarkan, jadi permintaannya pasti belum diproses.
func IsDown(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial"
}
