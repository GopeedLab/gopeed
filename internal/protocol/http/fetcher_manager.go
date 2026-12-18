package http

import (
	"net/url"
	"path"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
	fhttp "github.com/GopeedLab/gopeed/pkg/protocol/http"
)

// ============================================================================
// Fetcher Data (for Store/Restore)
// ============================================================================

type fetcherData struct {
	Connections           []*connection
	RedirectURL           string // Saved redirect URL for resume
	IfRange               string // Strong ETag or Last-Modified validator for safe resume
	RangeReprobeEligible  bool   // Origin advertised Range before falling back to sequential mode
	RangeValidatorPinned  bool   // Recovered Range mode must keep the same If-Range validator
	SequentialSizeUnknown bool   // Interrupted chunked sequential streams restart from byte zero
	SizeKnown             *bool  // Nil for legacy snapshots; false means unknown length
	Range                 *bool  // Authoritative Range mode; nil for records saved by older versions
	ResourceSize          *int64 // Resource size from the same snapshot; authority is recorded by SizeKnown
	FileSize              *int64 // Single-file size from the same snapshot; nil for older records
}

// ============================================================================
// Fetcher Manager
// ============================================================================

type FetcherManager struct {
}

func (fm *FetcherManager) Name() string {
	return "http"
}

func (fm *FetcherManager) Filters() []*fetcher.SchemeFilter {
	return []*fetcher.SchemeFilter{
		{
			Type:    fetcher.FilterTypeUrl,
			Pattern: "HTTP",
		},
		{
			Type:    fetcher.FilterTypeUrl,
			Pattern: "HTTPS",
		},
	}
}

func (fm *FetcherManager) Build() fetcher.Fetcher {
	return &Fetcher{}
}

func (fm *FetcherManager) ParseName(u string) string {
	var name string
	url, err := url.Parse(u)
	if err != nil {
		return ""
	}
	name = path.Base(url.Path)
	if name == "" || name == "/" || name == "." {
		name = url.Hostname()
	}
	return name
}

func (fm *FetcherManager) AutoRename() bool {
	return true
}

func (fm *FetcherManager) DefaultConfig() any {
	return &config{
		UserAgent:   DefaultUserAgent,
		Connections: 16,
		MaxRetries:  defaultMaxRetries,
	}
}

func (fm *FetcherManager) Store(f fetcher.Fetcher) (data any, err error) {
	_f := f.(*Fetcher)
	_f.redirectLock.Lock()
	redirectURL := _f.redirectURL
	_f.redirectLock.Unlock()

	// Build an immutable snapshot while holding the same lock used by download
	// workers to update Range mode and connection progress. The storage layer
	// marshals this value after Store returns, so returning live pointers would
	// otherwise race with the active download and could persist a mixed state.
	_f.connMu.Lock()
	connections := snapshotConnectionsLocked(_f.connections)
	ifRange := _f.ifRange
	rangeReprobeEligible := _f.rangeReprobeEligible
	rangeValidatorPinned := _f.rangeValidatorPinned
	sequentialSizeUnknown := _f.sequentialSizeUnknown
	sizeKnown := _f.hasKnownSize()
	var rangeMode *bool
	var resourceSize *int64
	var fileSize *int64
	if _f.meta != nil && _f.meta.Res != nil {
		value := _f.meta.Res.Range
		rangeMode = &value
		size := _f.meta.Res.Size
		resourceSize = &size
		if len(_f.meta.Res.Files) > 0 && _f.meta.Res.Files[0] != nil {
			size := _f.meta.Res.Files[0].Size
			fileSize = &size
		}
	}
	_f.connMu.Unlock()

	return &fetcherData{
		Connections:           connections,
		RedirectURL:           redirectURL,
		IfRange:               ifRange,
		RangeReprobeEligible:  rangeReprobeEligible,
		RangeValidatorPinned:  rangeValidatorPinned,
		SequentialSizeUnknown: sequentialSizeUnknown,
		SizeKnown:             &sizeKnown,
		Range:                 rangeMode,
		ResourceSize:          resourceSize,
		FileSize:              fileSize,
	}, nil
}

// snapshotConnectionsLocked copies only the serialized connection state and
// deep-copies chunks. The caller must hold the fetcher's connMu.
func snapshotConnectionsLocked(connections []*connection) []*connection {
	snapshot := make([]*connection, len(connections))
	for i, conn := range connections {
		if conn == nil {
			continue
		}
		copyConn := &connection{
			ID:         conn.ID,
			Role:       conn.Role,
			State:      conn.State,
			Downloaded: conn.Downloaded,
			Completed:  conn.Completed,
		}
		if conn.Chunk != nil {
			copyChunk := *conn.Chunk
			if conn.Chunk.End != nil {
				end := *conn.Chunk.End
				copyChunk.End = &end
			}
			copyConn.Chunk = &copyChunk
		}
		snapshot[i] = copyConn
	}
	return snapshot
}

// RestoreSize also runs before a paused task has a live fetcher. Older
// checkpoints could store a display hint in both size fields.
func (fd *fetcherData) RestoreSize(res *base.Resource) (knownEmpty bool) {
	if res == nil {
		return false
	}
	unknown := fd.SizeKnown != nil && !*fd.SizeKnown
	if unknown {
		res.Size = 0
	} else if fd.ResourceSize != nil {
		res.Size = *fd.ResourceSize
	}
	if len(res.Files) > 0 && res.Files[0] != nil {
		if unknown {
			res.Files[0].Size = 0
		} else if fd.FileSize != nil {
			res.Files[0].Size = *fd.FileSize
		}
	}
	return fd.SizeKnown != nil && *fd.SizeKnown && res.Size == 0
}

func (fm *FetcherManager) Restore() (v any, f func(meta *fetcher.FetcherMeta, v any) fetcher.Fetcher) {
	return &fetcherData{}, func(meta *fetcher.FetcherMeta, v any) fetcher.Fetcher {
		fd := v.(*fetcherData)
		fb := &FetcherManager{}
		fetcher := fb.Build().(*Fetcher)
		fetcher.meta = meta
		base.ParseReqExtra[fhttp.ReqExtra](fetcher.meta.Req)
		base.ParseOptExtra[fhttp.OptsExtra](fetcher.meta.Opts)
		if len(fd.Connections) > 0 {
			fetcher.connections = fd.Connections
		}
		// Restore redirect URL for resume
		if fd.RedirectURL != "" {
			fetcher.redirectURL = fd.RedirectURL
		}
		fetcher.ifRange = fd.IfRange
		fetcher.rangeReprobeEligible = fd.RangeReprobeEligible
		fetcher.rangeValidatorPinned = fd.RangeValidatorPinned
		fetcher.sequentialSizeUnknown = fd.SequentialSizeUnknown
		if fd.SizeKnown != nil {
			known := *fd.SizeKnown
			fetcher.sizeKnown = &known
		}
		if fd.Range != nil && fetcher.meta.Res != nil {
			// Recovery-critical resource fields live in the same persisted snapshot
			// as Connections, making them authoritative over task metadata that may
			// have been saved just before or after this record.
			fetcher.meta.Res.Range = *fd.Range
		}
		fd.RestoreSize(fetcher.meta.Res)
		return fetcher
	}
}

func (fm *FetcherManager) Close() error {
	return nil
}
