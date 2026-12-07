package main

// Extended Windows 7 compatibility probe for the patched Go toolchain.
// Covers the code paths that differ from upstream on Windows 7:
//   - runtime entropy (readRandom -> BCryptGenRandom fallback)
//   - crypto/rand, crypto/tls, net/http, os.Root, os/user, exec

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"sync"
	"time"
)

func check(name string, err error) {
	if err != nil {
		fmt.Printf("FAIL %-28s %v\n", name, err)
		return
	}
	fmt.Printf("ok   %-28s\n", name)
}

func main() {
	fmt.Println("== go:", runtime.Version(), runtime.GOOS+"/"+runtime.GOARCH)

	// 1. crypto/rand (crypto/internal/sysrand -> ProcessPrng/BCryptGenRandom)
	b := make([]byte, 32)
	_, err := rand.Read(b)
	check("crypto/rand Read", err)
	_, err = rand.Prime(rand.Reader, 512)
	check("crypto/rand Prime", err)
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	check("rsa.GenerateKey", err)

	// 2. TLS handshake over loopback (crypto/rand + crypto/tls + http)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "tls-pong")
	}))
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL)
	if err == nil {
		var body []byte
		body, err = io.ReadAll(resp.Body)
		resp.Body.Close()
		if err == nil && !bytes.Contains(body, []byte("tls-pong")) {
			err = fmt.Errorf("unexpected body %q", body)
		}
	}
	check("https roundtrip (TLS)", err)

	// 3. plain http + json
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]int{"n": 42})
	}))
	defer hs.Close()
	var got map[string]int
	resp, err = hs.Client().Get(hs.URL)
	if err == nil {
		err = json.NewDecoder(resp.Body).Decode(&got)
		resp.Body.Close()
	}
	check("http+json roundtrip", err)

	// 4. self-signed cert creation (crypto/x509, needs rand)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "win7.test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	if key != nil {
		_, err = x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	}
	check("x509.CreateCertificate", err)

	// 5. map growth/iteration (runtime rand seeded state)
	m := map[int]int{}
	for i := 0; i < 1000; i++ {
		m[i] = i
	}
	check("map with 1000 entries", nil)

	// 6. os.Root (OBJ_DONT_REPARSE / FILE_DISPOSITION fallbacks on Win7)
	tmp := os.TempDir()
	rootDir := tmp + `\win7probe_root`
	os.RemoveAll(rootDir)
	if err := os.MkdirAll(rootDir, 0777); err == nil {
		err = os.WriteFile(rootDir+`\a.txt`, []byte("inside"), 0666)
		if err == nil {
			var r *os.Root
			r, err = os.OpenRoot(rootDir)
			if err == nil {
				var f *os.File
				if f, err = r.Open("a.txt"); err == nil {
					var data []byte
					data, err = io.ReadAll(f)
					f.Close()
					if err == nil && string(data) != "inside" {
						err = fmt.Errorf("bad content %q", data)
					}
				}
				r.Close()
			}
		}
	}
	check("os.Root open/read", err)
	check("os.Root RemoveAll", os.RemoveAll(rootDir))

	// 7. os/user
	u, err := user.Current()
	if err == nil {
		fmt.Printf("     user: %s / %s\n", u.Username, u.Name)
	}
	check("os/user Current", err)

	// 8. exec + pipes
	out, err := exec.Command("cmd", "/c", "echo", "pipe-ok").Output()
	check("os/exec Output", err)
	if err == nil && !bytes.Contains(out, []byte("pipe-ok")) {
		fmt.Printf("FAIL os/exec content %q\n", out)
	}

	// 9. net: goroutine/timer/netpoll over TCP loopback. Keep the number of
	// connections small: Windows 7 has ~16k ephemeral ports and closed
	// loopback connections sit in TIME_WAIT for 2 minutes.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		check("net.Listen", err)
	} else {
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func(c net.Conn) {
					io.Copy(c, c)
					c.Close()
				}(c)
			}
		}()
		var wg sync.WaitGroup
		var mu sync.Mutex
		fails := 0
		for i := 0; i < 32; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < 4; j++ {
					c, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
					if err != nil {
						mu.Lock()
						fails++
						if fails < 3 {
							fmt.Printf("     dial: %v\n", err)
						}
						mu.Unlock()
						return
					}
					c.SetDeadline(time.Now().Add(time.Second))
					if _, err := c.Write([]byte("x")); err == nil {
						buf := make([]byte, 1)
						if _, err := io.ReadFull(c, buf); err != nil {
							mu.Lock()
							fails++
							mu.Unlock()
						}
					} else {
						mu.Lock()
						fails++
						mu.Unlock()
					}
					c.Close()
					time.Sleep(2 * time.Millisecond)
				}
			}()
		}
		wg.Wait()
		ln.Close()
		if fails > 0 {
			fmt.Printf("FAIL tcp echo stress           %d failures\n", fails)
		} else {
			fmt.Println("ok   tcp echo stress (32x4 conns)")
		}
	}

	// 10. timers: 200 goroutines sleeping (high-res timer / IOCP path)
	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); time.Sleep(20 * time.Millisecond) }()
	}
	wg.Wait()
	fmt.Printf("ok   timer flood               %v\n", time.Since(start).Round(time.Millisecond))

	// 11. file IO large + rename + stat
	p := tmp + `\win7probe_big.bin`
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<16) // 1 MiB
	err = os.WriteFile(p, data, 0666)
	if err == nil {
		err = os.Rename(p, p+".renamed")
	}
	if err == nil {
		var st os.FileInfo
		st, err = os.Stat(p + ".renamed")
		if err == nil && st.Size() != int64(len(data)) {
			err = fmt.Errorf("size %d != %d", st.Size(), len(data))
		}
		os.Remove(p + ".renamed")
	}
	check("1MiB write/rename/stat", err)

	// 12. GC pressure
	var sink [][]byte
	for i := 0; i < 64; i++ {
		sink = append(sink, bytes.Repeat([]byte{byte(i)}, 1<<20))
	}
	runtime.GC()
	sink = nil
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fmt.Printf("ok   gc pressure               heap=%dKB\n", ms.HeapAlloc/1024)

	fmt.Println("== probe done")
}
