package licensecheck

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type fixtureModule struct {
	path    string
	version string
	files   map[string]string
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "licenses", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeProxyModule(t *testing.T, proxy string, m fixtureModule) {
	t.Helper()
	dir := filepath.Join(proxy, escapeModPath(m.path), "@v")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gomod := "module " + m.path + "\n\ngo 1.25.0\n"
	write(t, filepath.Join(dir, "list"), m.version+"\n")
	write(t, filepath.Join(dir, m.version+".info"), `{"Version":"`+m.version+`","Time":"2024-01-01T00:00:00Z"}`)
	write(t, filepath.Join(dir, m.version+".mod"), gomod)
	files := map[string]string{"go.mod": gomod, "lib.go": "package " + filepath.Base(m.path) + "\n\nvar Name = \"" + m.path + "\"\n"}
	for k, v := range m.files {
		files[k] = v
	}
	writeZip(t, filepath.Join(dir, m.version+".zip"), m.path+"@"+m.version, files)
}

func writeZip(t *testing.T, path, prefix string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(prefix + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func buildFixtureBinary(t *testing.T, mods []fixtureModule) (string, string) {
	t.Helper()
	root := t.TempDir()
	proxy, cache, src := filepath.Join(root, "proxy"), filepath.Join(root, "modcache"), filepath.Join(root, "src")
	var req, imports, uses strings.Builder
	for _, m := range mods {
		writeProxyModule(t, proxy, m)
		req.WriteString("require " + m.path + " " + m.version + "\n")
		imports.WriteString("\t\"" + m.path + "\"\n")
		uses.WriteString("\tprintln(" + filepath.Base(m.path) + ".Name)\n")
	}
	write(t, filepath.Join(src, "go.mod"), "module example.com/app\n\ngo 1.25.0\n\n"+req.String())
	write(t, filepath.Join(src, "main.go"), "package main\n\nimport (\n"+imports.String()+")\n\nfunc main() {\n"+uses.String()+"}\n")
	bin := filepath.Join(root, "app")
	cmd := exec.Command("go", "build", "-mod=mod", "-modcacherw", "-o", bin, ".")
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "GOPROXY=file://"+filepath.ToSlash(proxy), "GOSUMDB=off", "GONOSUMDB=*", "GOFLAGS=",
		"GOMODCACHE="+cache, "GOWORK=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0", "GOPATH="+filepath.Join(root, "gopath"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build fixture: %v\n%s", err, out)
	}
	return bin, cache
}
