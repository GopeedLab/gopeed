package http

import (
	"context"
	"net/http"
	"sync"

	"github.com/GopeedLab/gopeed/pkg/base"
)

// mayConfirmRange reports whether a full Resolve response leaves Range support
// open: some servers honor Range without sending Accept-Ranges.
func (f *Fetcher) mayConfirmRange(resp *http.Response) bool {
	if resp.StatusCode != base.HttpCodeOK || resp.ContentLength <= 0 {
		return false
	}
	// An explicit Accept-Ranges value, such as "none", is the server's answer.
	if resp.Header.Get(base.HttpHeaderAcceptRanges) != "" {
		return false
	}
	// Only a plain GET is safe to repeat.
	sent := resp.Request
	if sent == nil || sent.Method != http.MethodGet || (sent.Body != nil && sent.Body != http.NoBody) ||
		sent.Header.Get(base.HttpHeaderRange) != "" {
		return false
	}
	// The downloader's own sources can be streams that are readable only once,
	// and they declare Range support when they have it.
	return f.ctl.LocalSource == nil || !f.ctl.LocalSource(sent.URL.String())
}

// cancelWhenResolveCompletes cancels a request once the Resolve response has
// been read in full. The returned function ends the watch; no cancel happens
// after it returns.
func (f *Fetcher) cancelWhenResolveCompletes(cancel context.CancelFunc) func() {
	exited, size := f.prefetchExitCh, f.knownSize()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-stop:
		case <-exited:
			if f.prefetchSize.Load() >= size {
				cancel()
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stop)
			<-done
		})
	}
}

// downloadedLocked is the progress of conn. Until the Range question is settled
// and the Resolve response is handed over, that response keeps delivering the
// first connection's bytes. The caller holds connMu.
func (f *Fetcher) downloadedLocked(conn *connection) int64 {
	if conn.ID == 0 && f.resolveFallback.Load() && (f.rangePending.Load() || f.prefetchHandover.Load()) {
		return max(conn.Downloaded, f.prefetchSize.Load())
	}
	return conn.Downloaded
}

// continueResolveResp finishes the download from the Resolve response after
// Range support could not be confirmed. The bytes read so far move to the
// target file and the rest of the response is written there directly.
func (f *Fetcher) continueResolveResp(conn *connection) {
	// Set before rangePending is cleared, so the progress never steps back.
	f.prefetchHandover.Store(true)
	f.rangePending.Store(false)
	if f.resolveFinished() {
		completed, err := f.completeFromResolveFallback(conn)
		if err != nil {
			f.runConnectionFallback(conn, asTerminal(err))
			return
		}
		if !completed && conn.ctx.Err() == nil {
			f.runConnectionFallback(conn, errIncompleteResponse)
		}
		return
	}

	// Stop the prefetch between two reads, leaving the response open.
	f.resolveRespLock.Lock()
	select {
	case <-f.prefetchStopCh:
	default:
		close(f.prefetchStopCh)
	}
	f.resolveRespLock.Unlock()
	<-f.prefetchExitCh

	f.resolveRespLock.Lock()
	resp, cancel := f.resolveResp, f.resolveRespCancel
	f.resolveResp, f.resolveRespCancel = nil, nil // Take ownership
	f.resolveRespLock.Unlock()
	discard := func() {
		if resp != nil {
			resp.Body.Close()
			cancel()
		}
	}
	if conn.ctx.Err() != nil {
		discard()
		return
	}
	// The prefetch may have ended on its own before it saw the handover, and
	// then it has already closed the response.
	if err := f.prefetchErr; err != nil {
		discard()
		f.cleanupPrefetchFile()
		f.runConnectionFallback(conn, err)
		return
	}
	if f.prefetchSize.Load() >= f.knownSize() {
		discard()
		completed, err := f.completeFromResolveFallback(conn)
		if err != nil {
			f.runConnectionFallback(conn, asTerminal(err))
		} else if !completed && conn.ctx.Err() == nil {
			f.runConnectionFallback(conn, errIncompleteResponse)
		}
		return
	}
	if resp == nil {
		return // Paused meanwhile.
	}

	// Keep the progress while the bytes move to the target file.
	f.connMu.Lock()
	conn.Downloaded = f.prefetchSize.Load()
	f.connMu.Unlock()
	prefetched, err := f.stopPrefetchAndCopyData()
	if err != nil {
		// The prefix could not be persisted. Keep the temporary file (as
		// stopPrefetchAndCopyData did) and abandon the reused response so the
		// fallback cannot continue from an offset that was never written.
		f.resolveFallback.Store(false)
		discard()
		f.runConnectionFallback(conn, asTerminal(err))
		return
	}
	f.resolveDataPos.Store(prefetched)
	f.connMu.Lock()
	conn.Chunk = newChunk(0, 0)
	conn.Chunk.Downloaded = prefetched
	conn.Downloaded = prefetched
	f.connMu.Unlock()

	if err := f.readResolveResp(conn, resp, cancel); err != nil && conn.ctx.Err() == nil {
		f.runConnectionFallback(conn, err)
	}
}
