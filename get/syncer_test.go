package get

import (
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestStoreRepo(t *testing.T) {
	// Respond to http://localhost:8080/repo serving the content of the testdata/repo directory
	http.Handle("/", http.FileServer(http.Dir("testdata")))

	directory := filepath.Join(os.TempDir(), "syncer_test")
	err := os.RemoveAll(directory)
	if err != nil {
		t.Error(err)
	}

	archs := map[string]bool{
		"x86_64": true,
	}
	storage := NewFileStorage(directory)
	url, err := url.Parse("http://localhost:8080/repo")
	if err != nil {
		t.Error(err)
	}
	syncer := NewSyncer(*url, archs, storage, false, false)

	// first sync
	err = syncer.StoreRepo()
	if err != nil {
		t.Error(err)
	}

	expectedFiles := []string{
		filepath.Join("repodata", "0967c2f17755f88a7e8b2185a9b2a87d72cc3f10cc3574e3fcedd997e84db42b-updateinfo.xml.gz"),
		filepath.Join("repodata", "06288a8a3ec708ceabe3197087e9aa93cbf4d5b81a391857c0cbec9a676fdba2-filelists.xml.gz"),
		filepath.Join("repodata", "f08a89e1946493d15313244a30a2962e7a43fc07205b9f7fca1ebeec3c6d2d2e-other.xml.gz"),
		filepath.Join("repodata", "dadb7d32493327d1afdead2b4f191f8bcd449bcfe48fda241a0b94555c5495f6-primary.xml.gz"),
		filepath.Join("repodata", "repomd.xml"),
		filepath.Join("x86_64", "milkyway-dummy-2.0-1.1.x86_64.rpm"),
		filepath.Join("x86_64", "orion-dummy-1.1-1.1.x86_64.rpm"),
		filepath.Join("x86_64", "hoag-dummy-1.1-2.1.x86_64.rpm"),
		filepath.Join("x86_64", "perseus-dummy-1.1-1.1.x86_64.rpm"),
		filepath.Join("x86_64", "orion-dummy-sle12-1.1-4.1.x86_64.rpm"),
	}

	for _, file := range expectedFiles {
		originalInfo, serr := os.Stat(filepath.Join("testdata", "repo", file))
		if err != nil {
			t.Fatal(serr)
		}
		syncedInfo, serr := os.Stat(filepath.Join(directory, file))
		if serr != nil {
			t.Fatal(serr)
		}
		if originalInfo.Size() != syncedInfo.Size() {
			t.Error("original and synced versions of", file, "differ:", originalInfo.Size(), "vs", syncedInfo.Size())
		}
	}

	// second sync
	err = syncer.StoreRepo()
	if err != nil {
		t.Error(err)
	}
}

func TestStoreRepoZstd(t *testing.T) {
	directory := filepath.Join(os.TempDir(), "syncer_test")
	err := os.RemoveAll(directory)
	if err != nil {
		t.Error(err)
	}

	archs := map[string]bool{
		"x86_64": true,
	}
	storage := NewFileStorage(directory)
	url, err := url.Parse("http://localhost:8080/zstrepo")
	if err != nil {
		t.Error(err)
	}
	syncer := NewSyncer(*url, archs, storage, false, false)

	// first sync
	err = syncer.StoreRepo()
	if err != nil {
		t.Error(err)
	}

	expectedFiles := []string{
		filepath.Join("repodata", "106c411e443c6b97e7d547f78e32d6d2cdf8e80577999954fdb770d8a21581a0-filelists.xml.zst"),
		filepath.Join("repodata", "d7fd4cf502d9e1ab8865bc9690c34c3cadcfda0db269f4ddc9c6f026db3f2400-primary.xml.zst"),
		filepath.Join("repodata", "fa0767ea9359279bb6e8ec93a70cefb3863e4fa4bcbeebbfe755a5ce16c21b94-other.xml.zst"),
		filepath.Join("repodata", "repomd.xml"),
		filepath.Join("x86_64", "milkyway-dummy-2.0-1.1.x86_64.rpm"),
		filepath.Join("x86_64", "orion-dummy-1.1-1.1.x86_64.rpm"),
		filepath.Join("x86_64", "hoag-dummy-1.1-2.1.x86_64.rpm"),
		filepath.Join("x86_64", "perseus-dummy-1.1-1.1.x86_64.rpm"),
		filepath.Join("x86_64", "orion-dummy-sle12-1.1-4.1.x86_64.rpm"),
	}

	for _, file := range expectedFiles {
		originalInfo, serr := os.Stat(filepath.Join("testdata", "zstrepo", file))
		if err != nil {
			t.Fatal(serr)
		}
		syncedInfo, serr := os.Stat(filepath.Join(directory, file))
		if serr != nil {
			t.Fatal(serr)
		}
		if originalInfo.Size() != syncedInfo.Size() {
			t.Error("original and synced versions of", file, "differ:", originalInfo.Size(), "vs", syncedInfo.Size())
		}
	}

	// second sync
	err = syncer.StoreRepo()
	if err != nil {
		t.Error(err)
	}
}

func TestStoreRepoRetriesTransientStatusCode(t *testing.T) {
	// Serve a 504 for the first two requests, then the content of testdata
	served := http.StripPrefix("/flaky/", http.FileServer(http.Dir("testdata")))
	var mutex sync.Mutex
	transientFailures := 0
	failuresServed := func() int {
		mutex.Lock()
		defer mutex.Unlock()
		return transientFailures
	}
	http.HandleFunc("/flaky/", func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		if transientFailures < 2 {
			transientFailures++
			mutex.Unlock()
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		mutex.Unlock()
		served.ServeHTTP(w, r)
	})

	directory := filepath.Join(os.TempDir(), "syncer_test_retry")
	err := os.RemoveAll(directory)
	if err != nil {
		t.Error(err)
	}

	archs := map[string]bool{
		"x86_64": true,
	}
	storage := NewFileStorage(directory)
	url, err := url.Parse("http://localhost:8080/flaky/repo")
	if err != nil {
		t.Error(err)
	}
	syncer := NewSyncer(*url, archs, storage, false, false)

	err = syncer.StoreRepo()
	if err != nil {
		t.Error(err)
	}

	if failuresServed() != 2 {
		t.Error("expected the two transient failures to be served, got", failuresServed())
	}

	_, err = os.Stat(filepath.Join(directory, "repodata", "repomd.xml"))
	if err != nil {
		t.Error(err)
	}
}

func TestStoreRepoRetriesConnectionReset(t *testing.T) {
	// Reset the first two connections (repomd.xml, then the Release fallback), then serve testdata
	served := http.StripPrefix("/reset/", http.FileServer(http.Dir("testdata")))
	var mutex sync.Mutex
	resets := 0
	http.HandleFunc("/reset/", func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		if resets < 2 {
			resets++
			mutex.Unlock()
			conn, _, err := http.NewResponseController(w).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.(*net.TCPConn).SetLinger(0) // close with RST
			conn.Close()
			return
		}
		mutex.Unlock()
		served.ServeHTTP(w, r)
	})

	directory := filepath.Join(os.TempDir(), "syncer_test_reset")
	err := os.RemoveAll(directory)
	if err != nil {
		t.Error(err)
	}

	url, err := url.Parse("http://localhost:8080/reset/repo")
	if err != nil {
		t.Error(err)
	}
	syncer := NewSyncer(*url, map[string]bool{"x86_64": true}, NewFileStorage(directory), false, false)

	err = syncer.StoreRepo()
	if err != nil {
		t.Error(err)
	}
}

func TestStoreDebRepo(t *testing.T) {
	directory := filepath.Join(os.TempDir(), "syncer_test")
	err := os.RemoveAll(directory)
	if err != nil {
		t.Error(err)
	}

	archs := map[string]bool{
		"amd64": true,
	}

	storage := NewFileStorage(directory)
	url, err := url.Parse("http://localhost:8080/deb_repo")
	if err != nil {
		t.Error(err)
	}
	syncer := NewSyncer(*url, archs, storage, false, false)

	// first sync
	err = syncer.StoreRepo()
	if err != nil {
		t.Error(err)
	}

	expectedFiles := []string{
		"Packages.gz",
		"Release",
		filepath.Join("amd64", "milkyway-dummy_2.0-1.1_amd64.deb"),
		filepath.Join("amd64", "orion-dummy_1.1-1.1_amd64.deb"),
		filepath.Join("amd64", "hoag-dummy_1.1-2.1_amd64.deb"),
		filepath.Join("amd64", "perseus-dummy_1.1-1.1_amd64.deb"),
		filepath.Join("amd64", "orion-dummy-sle12_1.1-4.1_amd64.deb"),
	}

	for _, file := range expectedFiles {
		originalInfo, serr := os.Stat(filepath.Join("testdata", "deb_repo", file))
		if err != nil {
			t.Fatal(serr)
		}
		syncedInfo, serr := os.Stat(filepath.Join(directory, file))
		if serr != nil {
			t.Fatal(serr)
		}
		if originalInfo.Size() != syncedInfo.Size() {
			t.Error("original and synced versions of", file, "differ:", originalInfo.Size(), "vs", syncedInfo.Size())
		}
	}

	// second sync
	err = syncer.StoreRepo()
	if err != nil {
		t.Error(err)
	}
}

func TestStoreRepoRetriesHTTP2StreamReset(t *testing.T) {
	// Reset the first two streams (repomd.xml, then the Release fallback), then serve testdata
	served := http.StripPrefix("/", http.FileServer(http.Dir("testdata")))
	var mutex sync.Mutex
	resets := 0
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		if resets < 2 {
			resets++
			mutex.Unlock()
			panic(http.ErrAbortHandler) // sends RST_STREAM with INTERNAL_ERROR
		}
		mutex.Unlock()
		served.ServeHTTP(w, r)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()

	previous := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = previous }()

	directory := filepath.Join(os.TempDir(), "syncer_test_h2_reset")
	err := os.RemoveAll(directory)
	if err != nil {
		t.Error(err)
	}

	url, err := url.Parse(server.URL + "/repo")
	if err != nil {
		t.Error(err)
	}
	syncer := NewSyncer(*url, map[string]bool{"x86_64": true}, NewFileStorage(directory), false, false)

	err = syncer.StoreRepo()
	if err != nil {
		t.Error(err)
	}
	if resets != 2 {
		t.Errorf("expected 2 reset streams, got %d", resets)
	}
}

func TestStoreRepoReportsUnreadablePackageList(t *testing.T) {
	// xz is not supported, so the package list can't be read. filelists comes after it, as in real repos
	entry := `<data type="%s"><checksum type="sha256">%x</checksum><location href="%s"/></data>`
	repomd := "<repomd>" +
		fmt.Sprintf(entry, "primary", sha256.Sum256([]byte("primary")), "repodata/primary.xml.xz") +
		fmt.Sprintf(entry, "filelists", sha256.Sum256([]byte("filelists")), "repodata/filelists.xml.gz") +
		"</repomd>"
	files := map[string]string{
		"/repo/repodata/repomd.xml":       repomd,
		"/repo/repodata/primary.xml.xz":   "primary",
		"/repo/repodata/filelists.xml.gz": "filelists",
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, found := files[r.URL.Path]
		if !found {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, content)
	}))
	defer server.Close()

	url, err := url.Parse(server.URL + "/repo")
	if err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(t.TempDir(), "repo")
	syncer := NewSyncer(*url, map[string]bool{}, NewFileStorage(directory), false, false)

	if err = syncer.StoreRepo(); err == nil {
		t.Error("expected an error, the package list can't be read")
	}
	if _, err = os.Stat(directory); !os.IsNotExist(err) {
		t.Error("expected nothing to be committed, got", err)
	}
}
