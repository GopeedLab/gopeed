package bt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"sync"

	g "github.com/anacrolix/generics"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
)

// deferredFileStorage lets metadata resolve without opening the user's files.
// It binds once. After binding, pieces are supplied directly by file storage.
type deferredFileStorage struct {
	mu          sync.RWMutex
	ctx         context.Context
	info        *metainfo.Info
	hash        metainfo.Hash
	knownHashes []bool
	owner       storage.ClientImplCloser
	torrent     storage.TorrentImpl
	pieceErrors pieceErrorTracker
	closed      bool
}

func (s *deferredFileStorage) OpenTorrent(ctx context.Context, info *metainfo.Info, hash metainfo.Hash) (storage.TorrentImpl, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.info != nil {
		return storage.TorrentImpl{}, errors.New("torrent storage already opened or closed")
	}
	s.ctx, s.info, s.hash = ctx, info, hash
	s.knownHashes = make([]bool, info.NumPieces())
	return storage.TorrentImpl{
		PieceWithHash: func(p metainfo.Piece, hash g.Option[[]byte]) storage.PieceImpl {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.closed {
				return metadataPiece{err: os.ErrClosed}
			}
			if s.owner == nil {
				s.knownHashes[p.Index()] = hash.Ok
				// A missing v2 hash must remain unknown until its arrival changes
				// completion and updates the library's piece request priorities.
				return metadataPiece{known: hash.Ok}
			}
			var piece storage.PieceImpl
			if s.torrent.PieceWithHash != nil {
				piece = s.torrent.PieceWithHash(p, hash)
			} else {
				piece = s.torrent.Piece(p)
			}
			return trackedPiece{PieceImpl: piece, tracker: &s.pieceErrors, index: p.Index(), length: p.Length()}
		},
		Close: s.Close,
	}, nil
}

// pieceError reports storage state transition failures that the library logs
// and ignores, such as a part file that cannot be promoted over an existing
// final file. Reporting completion while such an error is pending would leave
// stale final data behind.
func (s *deferredFileStorage) pieceError() error {
	return s.pieceErrors.err()
}

// retryVerification reports which pieces should be checked again when Start
// retries after storage state transition errors. Known pieces are re-checked
// as on a fresh bind, and any piece with a recorded error is included even if
// its hash arrived later.
func (s *deferredFileStorage) retryVerification() []bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	pieces := append([]bool(nil), s.knownHashes...)
	for _, index := range s.pieceErrors.indexes() {
		if index >= 0 && index < len(pieces) {
			pieces[index] = true
		}
	}
	return pieces
}

// closeWriters drops cached file handles so a retry verifies the files the
// user left on disk instead of handles to replaced or removed files.
func (s *deferredFileStorage) closeWriters() error {
	s.mu.RLock()
	closeWriters := s.torrent.CloseWriters
	s.mu.RUnlock()
	if closeWriters == nil {
		return nil
	}
	return closeWriters()
}

func (s *deferredFileStorage) bind(opts storage.NewFileClientOpts) ([]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, os.ErrClosed
	}
	if s.info == nil {
		return nil, errors.New("torrent metadata is not ready")
	}
	if s.owner != nil {
		return nil, nil
	}
	if opts.FilePathMaker == nil {
		opts.FilePathMaker = func(o storage.FilePathMakerOpts) string { _, name := torrentFileLayout(o.Info, *o.File); return name }
	}
	owner := storage.NewFileOpts(opts)
	t, err := owner.OpenTorrent(s.ctx, s.info, s.hash)
	if err != nil {
		owner.Close()
		return nil, err
	}
	s.owner, s.torrent = owner, t
	return append([]bool(nil), s.knownHashes...), nil
}

func (s *deferredFileStorage) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.owner == nil {
		return nil
	}
	var err error
	if s.torrent.Close != nil {
		err = s.torrent.Close()
	}
	return errors.Join(err, s.owner.Close())
}

type pieceErrorTracker struct {
	mu   sync.Mutex
	errs map[int]error
}

func (t *pieceErrorTracker) record(piece int, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err == nil {
		delete(t.errs, piece)
		return
	}
	if t.errs == nil {
		t.errs = make(map[int]error)
	}
	t.errs[piece] = err
}

func (t *pieceErrorTracker) indexes() []int {
	t.mu.Lock()
	defer t.mu.Unlock()
	indexes := make([]int, 0, len(t.errs))
	for index := range t.errs {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	return indexes
}

func (t *pieceErrorTracker) err() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.errs) == 0 {
		return nil
	}
	indexes := make([]int, 0, len(t.errs))
	for index := range t.errs {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	errs := make([]error, 0, len(indexes))
	for _, index := range indexes {
		errs = append(errs, fmt.Errorf("piece %d: %w", index, t.errs[index]))
	}
	return errors.Join(errs...)
}

// trackedPiece forwards piece I/O and records MarkComplete/MarkNotComplete
// failures. The library logs those errors without exposing them through its
// completion API, so the fetcher must retain them itself.
type trackedPiece struct {
	storage.PieceImpl
	tracker *pieceErrorTracker
	index   int
	length  int64
}

func (p trackedPiece) MarkComplete() error {
	err := p.PieceImpl.MarkComplete()
	p.tracker.record(p.index, err)
	return err
}

func (p trackedPiece) MarkNotComplete() error {
	err := p.PieceImpl.MarkNotComplete()
	p.tracker.record(p.index, err)
	return err
}

func (p trackedPiece) WriteTo(w io.Writer) (int64, error) {
	if writer, ok := p.PieceImpl.(io.WriterTo); ok {
		return writer.WriteTo(w)
	}
	return io.CopyN(w, io.NewSectionReader(p, 0, p.length), p.length)
}

type metadataPiece struct {
	known bool
	err   error
}

func (p metadataPiece) Completion() storage.Completion {
	return storage.Completion{Ok: p.known, Err: p.err}
}
func (p metadataPiece) ReadAt([]byte, int64) (int, error) {
	return 0, errors.New("download storage is not initialized")
}
func (p metadataPiece) WriteAt([]byte, int64) (int, error) {
	return 0, errors.New("download storage is not initialized")
}
func (p metadataPiece) MarkComplete() error { return errors.New("download storage is not initialized") }
func (p metadataPiece) MarkNotComplete() error {
	return errors.New("download storage is not initialized")
}
