package ipc

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestIPC(t *testing.T) {
	// Path unix socket maksimal 108 karakter, t.TempDir() bisa kepanjangan.
	dir, err := os.MkdirTemp("", "wa")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s")
	os.WriteFile(path, nil, 0o600) // sisa socket dari proses yang mati

	ctx, stop := context.WithCancel(context.Background())
	l, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		Serve(ctx, l, func(r Request) Response {
			if r.Text == "gagal" {
				return Response{Error: "tidak terkirim"}
			}
			return Response{ID: r.Cmd + r.Chat + r.Text}
		})
	}()
	if r, err := Call(path, Request{Cmd: "send", Chat: "budi", Text: "halo\n\"dunia\""}); err != nil || r.ID != "sendbudihalo\n\"dunia\"" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := Call(path, Request{Text: "gagal"}); err == nil || err.Error() != "tidak terkirim" {
		t.Fatalf("err = %v", err)
	}
	stop()
	<-done
	if _, err := Call(path, Request{}); !IsDown(err) {
		t.Fatalf("setelah berhenti: %v", err)
	}
}
