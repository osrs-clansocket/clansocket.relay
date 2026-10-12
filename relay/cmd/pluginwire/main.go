package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	relativePath    = "contract/plugin-wire.generated.json"
	defaultSource   = "github:osrs-clansocket/clansocket-plugin@main"
	javaRoot        = "src/main/java/"
	constantsSuffix = "ClanSocketConstants.java"
	fetchTimeout    = 60 * time.Second
)

func main() {
	source := flag.String("source", defaultSource, "github:<owner>/<repo>@<ref> or dir:<path to a plugin checkout>")
	check := flag.Bool("check", false, "compare the source against the committed contract and fail on drift")
	flag.Parse()

	files, err := load(*source)
	if err != nil {
		fail(err)
	}
	wire, err := extract(files)
	if err != nil {
		fail(err)
	}
	wire.Source = *source
	rendered, err := render(wire)
	if err != nil {
		fail(err)
	}

	if *check {
		committed, err := os.ReadFile(relativePath)
		if err != nil {
			fail(fmt.Errorf("the committed plugin wire contract is missing: %w", err))
		}
		if !bytes.Equal(withoutSource(committed), withoutSource(rendered)) {
			fail(errors.New("the plugin wire surface drifted from the committed contract; run `go run ./cmd/pluginwire` and adapt the relay"))
		}
		fmt.Println("plugin wire contract matches", *source)
		return
	}

	if err := os.WriteFile(relativePath, rendered, 0o644); err != nil {
		fail(err)
	}
	fmt.Println("wrote", relativePath)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "pluginwire:", err)
	os.Exit(1)
}

func withoutSource(data []byte) []byte {
	var w Wire
	if json.Unmarshal(data, &w) != nil {
		return data
	}
	w.Source = ""
	out, _ := json.Marshal(w)
	return out
}

func load(source string) (map[string]string, error) {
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
		if header.Typeflag != tar.TypeReg || !isJavaSource(inside) {
			continue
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
		if d.IsDir() || !isJavaSource(rel) {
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

func isJavaSource(path string) bool {
	return strings.HasPrefix(path, javaRoot) && strings.HasSuffix(path, ".java")
}

func render(w Wire) ([]byte, error) {
	out, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
