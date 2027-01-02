package bt

import (
	"io"
	"os"
	"strings"
	"sync/atomic"

	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/segments"
	"github.com/anacrolix/torrent/storage"
)

// Even with downloads disabled, normal file storage can rename failed pieces
// to .part, trim oversized files or create empty files during verification.
// Restored seeds only read final paths and keep verification results in memory.
func (s *deferredFileStorage) bindSeed(path string) ([]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, os.ErrClosed
	}
	if s.owner != nil {
		return nil, nil
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	s.owner = root
	reader := &seedReader{root: root, info: s.info, files: s.info.UpvertedFiles(), index: s.info.FileSegmentsIndex()}
	complete := make([]atomic.Bool, s.info.NumPieces())
	s.torrent.Piece = func(p metainfo.Piece) storage.PieceImpl {
		return seedPiece{io.NewSectionReader(reader, p.Offset(), p.Length()), &complete[p.Index()]}
	}
	return append([]bool(nil), s.knownHashes...), nil
}

type seedReader struct {
	root  *os.Root
	info  *metainfo.Info
	files []metainfo.FileInfo
	index segments.Index
}

func (r *seedReader) ReadAt(b []byte, off int64) (int, error) {
	n := 0
	for i, e := range r.index.LocateIter(segments.Extent{Start: off, Length: int64(len(b))}) {
		if e.Length == 0 {
			continue
		}
		chunk := b[:e.Length]
		if strings.ContainsRune(r.files[i].Attr, 'p') {
			clear(chunk)
		} else {
			_, name := torrentFileLayout(r.info, r.files[i])
			file, err := r.root.Open(name)
			if err != nil {
				return n, io.EOF
			}
			count, err := file.ReadAt(chunk, e.Start)
			file.Close()
			if err != nil {
				return n + count, err
			}
		}
		n += len(chunk)
		b = b[len(chunk):]
	}
	if len(b) != 0 {
		return n, io.EOF
	}
	return n, nil
}

type seedPiece struct {
	*io.SectionReader
	complete *atomic.Bool
}

func (p seedPiece) WriteAt([]byte, int64) (int, error) { return 0, os.ErrPermission }
func (p seedPiece) MarkComplete() error                { p.complete.Store(true); return nil }
func (p seedPiece) MarkNotComplete() error             { p.complete.Store(false); return nil }
func (p seedPiece) Completion() storage.Completion {
	return storage.Completion{Ok: true, Complete: p.complete.Load()}
}
