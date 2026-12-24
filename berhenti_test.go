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
	cmd, done, port := startServe(t, "uji-berhenti")
	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/healthz"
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

// startServe menjalankan "serve" di proses terpisah dengan SQLite kosong
// (belum dimigrasi) dan menunggu sampai /healthz menjawab.
func startServe(t *testing.T, db string, env ...string) (*exec.Cmd, chan error, int) {
	t.Helper()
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
		"DB_DSN=file:"+db+"?mode=memory&cache=shared",
		"APP_KEY=base64:q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=",
		"APP_ENV=testing",
		"MAIL_DRIVER=log",
		"LOG_LEVEL=error",
		"SCHEDULE_IN_WEB=false",
	)
	cmd.Env = append(cmd.Env, env...)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/healthz"
	for i := 0; i < 100; i++ {
		if res, err := http.Get(url); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return cmd, done, port
			}
		}
		select {
		case err := <-done:
			t.Fatalf("server berhenti sebelum menyala: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Fatal("server tidak menyala")
	return nil, nil, 0
}

func readyzStatus(t *testing.T, port int) int {
	t.Helper()
	res, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

// TestServeMigratesBeforeListening: deploy di ARVEDEPLOY tidak punya langkah
// migrate. Release baru harus menjalankan migrasinya sendiri sebelum menyala,
// supaya kolom baru (misalnya services.display_priority) sudah ada saat
// beranda dibuka.
func TestServeMigratesBeforeListening(t *testing.T) {
	_, _, port := startServe(t, "uji-migrasi-start")
	if code := readyzStatus(t, port); code != http.StatusOK {
		t.Fatalf("/readyz = %d setelah start, migrasi belum jalan", code)
	}
	res, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("beranda = %d setelah start", res.StatusCode)
	}
}

// TestReadyzRefusesPendingMigrations: dengan migrasi otomatis dimatikan dan
// migrasi belum jalan, /readyz menjawab 503 sehingga health check menolak
// release itu dan traffic tetap di release lama.
func TestReadyzRefusesPendingMigrations(t *testing.T) {
	_, _, port := startServe(t, "uji-migrasi-mati", "DB_MIGRATE_ON_START=false")
	if code := readyzStatus(t, port); code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz = %d dengan migrasi belum jalan, mau 503", code)
	}
}
