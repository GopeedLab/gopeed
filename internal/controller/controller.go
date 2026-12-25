package controller

import (
	"github.com/GopeedLab/gopeed/internal/tempfiles"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/rs/zerolog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

type Controller struct {
	TempFiles         *tempfiles.Scope
	ManagedProduction func(string) bool
	// LocalSource reports whether a URL is served by the downloader itself.
	LocalSource func(string) bool
	TempDir     string
	GetConfig   func(v any)
	GetProxy    func(requestProxy *base.RequestProxy) func(*http.Request) (*url.URL, error)
	// Logger is the downloader's core logger. It may be nil, in which case
	// fetchers log nothing.
	Logger *zerolog.Logger
	FileController
	//ContextDialer() (proxy.Dialer, error)
}

type FileController interface {
	// Touch creates a file of the given size that several connections can
	// write at different offsets.
	Touch(name string, size int64) (file *os.File, err error)
	// Complete must be called on a file opened by Touch once every byte of it
	// has been written, before it is closed.
	Complete(file *os.File)
}

type DefaultFileController struct {
}

func NewController() *Controller {
	return &Controller{
		GetConfig: func(v any) {},
		GetProxy: func(requestProxy *base.RequestProxy) func(*http.Request) (*url.URL, error) {
			return requestProxy.ToHandler()
		},
		FileController: &DefaultFileController{},
	}
}

func (c *DefaultFileController) Touch(name string, size int64) (file *os.File, err error) {
	dir := filepath.Dir(name)
	if err = os.MkdirAll(dir, os.ModePerm); err != nil {
		return
	}
	file, err = os.Create(name)
	if err != nil {
		return
	}
	if size > 0 {
		err = os.Truncate(name, size)
		if err != nil {
			return nil, err
		}
	}
	// Set the size first: it still reports a full disk before the download.
	markSparse(file)
	return
}

func (c *DefaultFileController) Complete(file *os.File) {
	clearSparse(file)
}

/*func (c *DefaultController) ContextDialer() (proxy.Dialer, error) {
	// return proxy.SOCKS5("tpc", "127.0.0.1:9999", nil, nil)
	var dialer proxy.Dialer
	return &DialerWarp{dialer: dialer}, nil
}

type DialerWarp struct {
	dialer proxy.Dialer
}

type ConnWarp struct {
	conn net.Conn
}

func (c *ConnWarp) Read(b []byte) (n int, err error) {
	return c.conn.Read(b)
}

func (c *ConnWarp) Write(b []byte) (n int, err error) {
	return c.conn.Write(b)
}

func (c *ConnWarp) Close() error {
	return c.conn.Close()
}

func (c *ConnWarp) LocalAddr() net.Addr {
	return c.conn.LocalAddr()
}

func (c *ConnWarp) RemoteAddr() net.Addr {
	return c.conn.RemoteAddr()
}

func (c *ConnWarp) SetDeadline(t time.Time) error {
	return c.conn.SetDeadline(t)
}

func (c *ConnWarp) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}

func (c *ConnWarp) SetWriteDeadline(t time.Time) error {
	return c.conn.SetWriteDeadline(t)
}

func (d *DialerWarp) Dial(network, addr string) (c net.Conn, err error) {
	conn, err := d.dialer.Dial(network, addr)
	if err != nil {
		return nil, err
	}
	return &ConnWarp{conn: conn}, nil
}*/
