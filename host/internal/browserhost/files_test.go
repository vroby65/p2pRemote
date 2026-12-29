package browserhost

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestHomeFilesFolderAndDownload(t *testing.T) {
	home := t.TempDir()
	folder := filepath.Join(home, "Project")
	for _, dir := range []string{"nested", "empty", ".private"} {
		if err := os.MkdirAll(filepath.Join(folder, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	data := bytes.Repeat([]byte("sample contents\n"), 100000)
	for name, content := range map[string][]byte{"nested/data.txt": data, "empty.txt": nil, ".private/secret": data} {
		if err := os.WriteFile(filepath.Join(folder, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(folder, "link")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	list := homeFiles(ctx, home, "Project", true)
	var entries []struct{ Name string }
	err := json.NewDecoder(list.Body).Decode(&entries)
	list.Body.Close()
	if err != nil || len(entries) != 3 || entries[0].Name != "empty" || entries[1].Name != "nested" || entries[2].Name != "empty.txt" {
		t.Fatalf("unexpected listing: %v, %v", entries, err)
	}

	download := homeFiles(ctx, home, "Project", false)
	body, err := io.ReadAll(download.Body)
	download.Body.Close()
	if err != nil || download.StatusCode != http.StatusOK {
		t.Fatal(download.StatusCode, err)
	}
	archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range archive.File {
		names = append(names, entry.Name)
		if entry.Name == "Project/nested/data.txt" {
			reader, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(reader)
			reader.Close()
			if err != nil || !bytes.Equal(got, data) {
				t.Fatal("folder download changed file contents")
			}
		}
	}
	expected := []string{"Project/", "Project/empty/", "Project/empty.txt", "Project/nested/", "Project/nested/data.txt"}
	if !reflect.DeepEqual(names, expected) {
		t.Fatalf("unexpected ZIP entries: %q", names)
	}

	empty := homeFiles(ctx, home, "Project/empty.txt", false)
	defer empty.Body.Close()
	if empty.StatusCode != http.StatusOK || empty.Header.Get("Content-Length") != "0" {
		t.Fatal("empty file download failed")
	}
	for _, name := range []string{"../outside", "Project/link", "Project/.private/secret"} {
		response := homeFiles(ctx, home, name, false)
		response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("restricted path was available: %q", name)
		}
	}
	bodyReader := homeFiles(ctx, home, "Project", false).Body
	if err := bodyReader.Close(); err != nil {
		t.Fatal(err)
	}
}
