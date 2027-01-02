package ftp

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/base"
)

// startMLSTServer serves one file, README, with the given MLST facts and
// SIZE reply. An empty SIZE reply hangs up.
func startMLSTServer(t *testing.T, facts, sizeReply, content string) string {
	t.Helper()
	listen := func() net.Listener {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		return ln
	}
	ln, data := listen(), listen()
	replies := map[string]string{
		"USER": "230 Logged in",
		"FEAT": "211-Features:\r\n MLST type*;size*;modify*;\r\n SIZE\r\n211 End",
		"TYPE": "200 OK",
		"MLST": "250-Begin\r\n " + facts + " README\r\n250 End.",
		"SIZE": sizeReply,
		"EPSV": fmt.Sprintf("229 Entering Extended Passive Mode (|||%d|)", data.Addr().(*net.TCPAddr).Port),
	}
	serve := func(c net.Conn) {
		defer c.Close()
		_, _ = io.WriteString(c, "220 ready\r\n")
		in := bufio.NewScanner(c)
		for in.Scan() {
			cmd, _, _ := strings.Cut(in.Text(), " ")
			reply, ok := replies[cmd]
			switch {
			case cmd == "QUIT":
				return
			case cmd == "RETR":
				_, _ = io.WriteString(c, "150 Opening data connection\r\n")
				d, err := data.Accept()
				if err != nil {
					return
				}
				_, _ = io.WriteString(d, content)
				_ = d.Close()
				reply = "226 Transfer complete"
			case !ok:
				reply = "500 Unknown command"
			case reply == "":
				return
			}
			_, _ = io.WriteString(c, reply+"\r\n")
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(c)
		}
	}()
	return "ftp://" + ln.Addr().String() + "/README"
}

// ProFTPD and Pure-FTPd report the length of a link itself in MLST.
func TestResolveFileUsesSize(t *testing.T) {
	content := strings.Repeat("readme\n", 100)
	const proftpd = "modify=20240227070744;perm=adfr;size=18;type=file;"
	for _, tc := range []struct{ name, facts, size string }{
		{"proftpd", proftpd, "213 700"},
		{"pureftpd", "type=OS.unix=slink:/pub/files/README;size=17;modify=20190618165831;", "213 700"},
		{"refused", "type=file;size=700;modify=20240227070744;", "550 SIZE not available"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := buildFetcher(testManager(nil))
			resolveTask(t, f, startMLSTServer(t, tc.facts, tc.size, content), nil)
			res := f.Meta().Res
			if res.Size != 700 || res.Files[0].Size != 700 || res.Files[0].Ctime == nil {
				t.Fatalf("got size %d and file %+v, want 700 bytes with a time", res.Size, res.Files[0])
			}
			startAndWait(t, f)
			checkFile(t, f.Meta().SingleFilepath(), SHA256Hex([]byte(content)))
		})
	}

	// A connection lost during SIZE must not leave the link's length behind.
	f := buildFetcher(testManager(nil))
	if err := f.Resolve(&base.Request{URL: startMLSTServer(t, proftpd, "", content)}); err == nil {
		t.Fatalf("resolved %d bytes after the connection dropped", f.Meta().Res.Size)
	}
}
