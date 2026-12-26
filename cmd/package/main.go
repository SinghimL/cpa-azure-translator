// Command package builds the Linux amd64 native library and its store archive.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/SinghimL/cpa-azure-translator/internal/protocol"
	"github.com/SinghimL/cpa-azure-translator/internal/version"
)

const (
	platform = "linux_amd64"
	library  = protocol.Model + ".so"
	archive  = protocol.Model + "_" + version.Version + "_" + platform + ".zip"
)

func main() {
	only := flag.Bool("build-only", false, "build and validate the native library without creating a ZIP")
	cc := flag.String("cc", "", "C compiler targeting Linux amd64 (required for cross-compilation)")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := build(*only, *cc); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func build(only bool, cc string) error {
	if cc == "" && (runtime.GOOS != "linux" || runtime.GOARCH != "amd64") {
		return fmt.Errorf("cross-compilation requires -cc with a Linux amd64 C compiler")
	}
	if _, err := os.Stat("cmd/azure-translator/native.go"); err != nil {
		return fmt.Errorf("run from the project root: %w", err)
	}
	out := filepath.Join("dist", platform)
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("dist", ".build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	path := filepath.Join(tmp, library)
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-buildmode=c-shared", "-ldflags=-s -w -extldflags=-Wl,--strip-all", "-o", path, "./cmd/azure-translator")
	cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=1", "GOOS=linux", "GOARCH=amd64", "GOAMD64=v1")
	if cc != "" {
		cmd.Env = append(cmd.Env, "CC="+cc)
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if err := checkLibrary(path); err != nil {
		return err
	}
	if !only {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		zipData, err := pack(data)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(tmp, archive), zipData, 0644); err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(tmp, "checksums.txt"), checksum(zipData), 0644); err != nil {
			return err
		}
	}
	if err = os.Rename(path, filepath.Join(out, library)); err != nil {
		return err
	}
	fmt.Println(filepath.Join(out, library))
	if !only {
		for _, name := range []string{archive, "checksums.txt"} {
			dst := filepath.Join("dist", name)
			if err = os.Rename(filepath.Join(tmp, name), dst); err != nil {
				return err
			}
			fmt.Println(dst)
		}
	}
	return nil
}

// Fixed ZIP metadata keeps the archive stable for identical library bytes.
func pack(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: library, Method: zip.Deflate, ModifiedDate: 33} // 1980-01-01
	h.SetMode(0755)
	w, err := z.CreateHeader(h)
	if err != nil {
		return nil, err
	}
	if _, err = w.Write(data); err != nil {
		return nil, err
	}
	if err = z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func checksum(data []byte) []byte {
	return fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(data), archive)
}
