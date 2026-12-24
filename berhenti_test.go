package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// TestServeExitsOnSIGTERM: setelah SIGTERM, proses web harus selesai dan
// melepas portnya. ARVEDEPLOY menghentikan release lama dengan SIGTERM;
// proses yang tidak keluar membuat langkah "stopping the previous process"
// gagal dan release lama tetap hidup dengan database tertutup.
func TestServeExitsOnSIGTERM(t *testing.T) {
	if os.Getenv("ARVEMART_UJI_SERVE") == "1" {
		app, err := newApp()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		if err := run(app, nil); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(4)
		}
		os.Exit(0)
	}
	if testing.Short() {
		t.Skip("menjalankan proses terpisah")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()

	cmd := exec.Command(os.Args[0], "-test.run=^TestServeExitsOnSIGTERM$")
	cmd.Env = append(os.Environ(),
		"ARVEMART_UJI_SERVE=1",
		"APP_PORT="+strconv.Itoa(port),
		"DB_CONNECTION=sqlite",
		"DB_DSN=file:uji-berhenti?mode=memory&cache=shared",
		"APP_KEY=base64:q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=",
		"APP_ENV=testing",
		"MAIL_DRIVER=log",
		"LOG_LEVEL=error",
		"SCHEDULE_IN_WEB=false",
	)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/healthz"
	up := false
	for i := 0; i < 100 && !up; i++ {
		if res, err := http.Get(url); err == nil {
			res.Body.Close()
			up = res.StatusCode == http.StatusOK
		}
		if !up {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if !up {
		_ = cmd.Process.Kill()
		t.Fatal("server tidak menyala")
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("proses keluar dengan galat: %v", err)
		}
	case <-time.After(20 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("proses tidak keluar 20 detik setelah SIGTERM")
	}
	if res, err := http.Get(url); err == nil {
		res.Body.Close()
		t.Fatalf("port masih menjawab setelah proses berhenti (status %d)", res.StatusCode)
	}
}
