package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/GopeedLab/gopeed/pkg/api"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/rest/model"
)

// One downloader owns the extension runtime, preview handles and Blob URLs
// until the caller closes stdin. No HTTP listener or desktop state is needed.
func runHost(cmd commandOptions, stdin io.Reader, stdout, stderr io.Writer) (err error) {
	dir, err := os.MkdirTemp("", "gopeed-host-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	d, err := newDownloader(cmd.webview, dir, stderr, stderr)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Close()) }()

	output := filepath.Join(dir, "downloads")
	if cmd.dir != "" {
		output, err = filepath.Abs(cmd.dir)
		if err != nil {
			return err
		}
	}
	// Apply startup defaults together. A separate proxy patch would mark the
	// store as initialized before the download directory is configured.
	if err := d.InitServerConfig(&base.DownloaderStoreConfig{Proxy: cmd.proxy}, output); err != nil {
		return err
	}
	if cmd.extension != "" {
		if err := loadExtension(d, cmd.extension, cmd.settings); err != nil {
			return err
		}
	}
	service, err := api.NewService(d)
	if err != nil {
		return err
	}

	// Preserve request order, including for pipelined requests. A large
	// selection or task batch can exceed Scanner's default 64 KiB limit.
	lines := bufio.NewScanner(stdin)
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		reply, err := dispatchHostRequest(service, lines.Bytes())
		if err != nil {
			reply, err = json.Marshal(model.NewErrorResult(err.Error(), model.CodeInvalidParam))
			if err != nil {
				return err
			}
		}
		if _, err := stdout.Write(append(reply, '\n')); err != nil {
			return err
		}
	}
	return lines.Err()
}

// Match the SDK's RestRequest wire format. Route parameters are unescaped
// once by the API service, so keep escaped separators in the path here.
func dispatchHostRequest(service *api.Service, line []byte) ([]byte, error) {
	var request struct {
		Method string          `json:"method"`
		Path   string          `json:"path"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(line, &request); err != nil {
		return nil, err
	}
	if strings.TrimSpace(request.Method) == "" {
		return nil, errors.New("missing request method")
	}
	u, err := url.ParseRequestURI(request.Path)
	if err != nil || !strings.HasPrefix(request.Path, "/api/v1/") || strings.Contains(request.Path, "#") {
		return nil, errors.New("expected an /api/v1/ path with optional query parameters")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, err
	}
	_, data := service.JSON(request.Method, u.EscapedPath(), query, request.Data, nil)
	return data, nil
}
