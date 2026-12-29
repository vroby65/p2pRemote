// SPDX-License-Identifier: AGPL-3.0
package browserhost

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

func visibleFilePath(name string) bool {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

func fileResponse(status int, contentType string, body io.ReadCloser) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {contentType}, "Cache-Control": {"no-store"}}, Body: body}
}

func homeFiles(ctx context.Context, home, name string, browse bool) *http.Response {
	unavailable := func() *http.Response {
		return fileResponse(http.StatusNotFound, "text/plain", io.NopCloser(strings.NewReader("File or folder unavailable")))
	}
	if !(browse && name == ".") && !visibleFilePath(name) {
		return unavailable()
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return unavailable()
	}
	defer func() {
		if root != nil {
			root.Close()
		}
	}()
	for parent := name; parent != "."; parent = path.Dir(parent) {
		info, err := root.Lstat(parent)
		if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
			return unavailable()
		}
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return unavailable()
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return unavailable()
	}
	if browse {
		defer file.Close()
		entries, err := file.ReadDir(2049)
		if err != nil && !errors.Is(err, io.EOF) {
			return unavailable()
		}
		if len(entries) > 2048 {
			return fileResponse(http.StatusBadRequest, "text/plain", io.NopCloser(strings.NewReader("This folder has too many entries")))
		}
		type entry struct {
			Name      string `json:"name"`
			Directory bool   `json:"directory"`
		}
		list := []entry{}
		for _, e := range entries {
			if visibleFilePath(e.Name()) && (e.IsDir() || e.Type().IsRegular()) {
				list = append(list, entry{e.Name(), e.IsDir()})
			}
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].Directory != list[j].Directory {
				return list[i].Directory
			}
			return list[i].Name < list[j].Name
		})
		data, _ := json.Marshal(list)
		return fileResponse(http.StatusOK, "application/json", io.NopCloser(bytes.NewReader(data)))
	}
	filename := path.Base(name)
	var response *http.Response
	if info.Mode().IsRegular() {
		response = fileResponse(http.StatusOK, "application/octet-stream", file)
		response.Header.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	} else if info.IsDir() {
		file.Close()
		reader, writer := io.Pipe()
		archiveRoot := root
		root = nil
		go func() {
			defer archiveRoot.Close()
			writer.CloseWithError(zipFolder(ctx, writer, archiveRoot, name))
		}()
		filename += ".zip"
		response = fileResponse(http.StatusOK, "application/zip", reader)
	} else {
		file.Close()
		return unavailable()
	}
	response.Header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	return response
}

func zipFolder(ctx context.Context, out io.Writer, root *os.Root, name string) error {
	zipper := zip.NewWriter(out)
	prefix := path.Dir(name)
	count := 0
	err := fs.WalkDir(root.FS(), name, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !visibleFilePath(file) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		count++
		if count > 20000 {
			return errors.New("folder contains too many entries")
		}
		member := file
		if prefix != "." {
			member = strings.TrimPrefix(file, prefix+"/")
		}
		if entry.IsDir() {
			_, err := zipper.Create(member + "/")
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		source, err := root.OpenFile(file, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			return err
		}
		defer source.Close()
		info, err := source.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("file changed during download")
		}
		memberWriter, err := zipper.Create(member)
		if err != nil {
			return err
		}
		_, err = io.Copy(memberWriter, source)
		return err
	})
	if err != nil {
		return err
	}
	return zipper.Close()
}
