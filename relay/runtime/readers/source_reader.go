package readers

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"relay/core/extractors"
)

const (
	fetchTimeout = 60 * time.Second
	sourceCap    = 256 << 20
)

func LoadSource(source string) (map[string]string, error) {
	kind, rest, ok := strings.Cut(source, ":")
	if !ok {
		return nil, fmt.Errorf("source %q is not github:<owner>/<repo>@<ref> or dir:<path>", source)
	}
	switch kind {
	case "github":
		return loadGitHub(rest)
	case "dir":
		return loadDir(rest)
	}
	return nil, fmt.Errorf("source kind %q is not github or dir", kind)
}

func loadGitHub(spec string) (map[string]string, error) {
	repo, ref, ok := strings.Cut(spec, "@")
	if !ok || repo == "" || ref == "" {
		return nil, fmt.Errorf("github source %q is not <owner>/<repo>@<ref>", spec)
	}
	client := &http.Client{Timeout: fetchTimeout}
	resp, err := client.Get("https://codeload.github.com/" + repo + "/tar.gz/" + ref)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github answered %d for %s@%s", resp.StatusCode, repo, ref)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return nil, err
	}
	files := make(map[string]string)
	var held int64
	archive := tar.NewReader(gz)
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		_, inside, _ := strings.Cut(header.Name, "/")
		if header.Typeflag != tar.TypeReg || !extractors.IsJavaSource(inside) {
			continue
		}
		held += header.Size
		if held > sourceCap {
			return nil, fmt.Errorf("the Java sources of %s@%s pass %d bytes", repo, ref, sourceCap)
		}
		body, err := io.ReadAll(archive)
		if err != nil {
			return nil, err
		}
		files[inside] = string(body)
	}
}

func loadDir(root string) (map[string]string, error) {
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() || !extractors.IsJavaSource(rel) {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[rel] = string(body)
		return nil
	})
	return files, err
}
