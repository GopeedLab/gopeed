package controller

import (
	"github.com/GopeedLab/gopeed/internal/tempfiles"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/rs/zerolog"
	"golang.org/x/time/rate"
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
	// DownloadLimiter and UploadLimiter are the downloader-wide speed limits
	// shared by all tasks and protocols. Nil means unlimited.
	DownloadLimiter *rate.Limiter
	UploadLimiter   *rate.Limiter
	FileController
	//ContextDialer() (proxy.Dialer, error)
}

type FileController interface {
	Touch(name string, size int64) (file *os.File, err error)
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
	return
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
