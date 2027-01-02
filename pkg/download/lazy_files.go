package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"reflect"
	"strings"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download/engine"
	"github.com/GopeedLab/gopeed/pkg/util"
	gonanoid "github.com/matoous/go-nanoid/v2"
)

// Directory handles and cursors are scoped to a preview. The empty handle is the root.
type pageKey struct{ folder, cursor string }

type lazyDir struct {
	id, path string
	parent   *lazyDir
}

type lazyTree struct {
	hook     fileHook
	dirs     map[string]*lazyDir
	pages    map[pageKey]*base.LazyPage
	tokens   map[pageKey]string
	seen     map[pageKey]bool
	files    []lazyFileState
	revision uint64
	walk     *selectionWalk
}

type lazyFileState struct {
	current   *base.LazyItem
	overrides map[string]any
	revision  uint64
}

// PageRequest addresses the first or a subsequent page of one folder.
type PageRequest struct {
	ID     string `json:"previewId"`
	Folder string `json:"folderId"`
	Cursor string `json:"cursor"`
}

func (p *filePreview) captureLoader(res *base.Resource, req *base.Request, session *engineSession, owner string) {
	p.global = fileHook{}
	p.req = req
	if _, ok := p.refs[session]; !ok {
		session.Retain()
		p.refs[session] = owner
	}
	p.lazy = &lazyTree{
		hook:   fileHook{previewFunction(res.LoadFiles), session},
		dirs:   map[string]*lazyDir{"": {}},
		pages:  make(map[pageKey]*base.LazyPage),
		tokens: make(map[pageKey]string),
		seen:   make(map[pageKey]bool),
	}
}

// Keep pages immutable while HTTP clients are encoding a previous response.
func lazyFile(file *base.FileInfo, row PreviewRow) *base.LazyItem {
	req := file.Req
	if len(file.Options) > 0 || len(row.Options) > 0 {
		copyReq := *req
		cfg := req.ExtensionConfig()
		cfg.Options = fieldValues(row.Options)
		copyReq.Extension = &cfg
		req = &copyReq
	}
	return &base.LazyItem{
		Index: &row.Index, Name: row.Name, Path: file.Path, Req: req,
		Size: row.Size, SizeEstimated: row.SizeEstimated, Options: row.Options,
		Key: file.Key, Ctime: file.Ctime, Thumbnail: row.Thumbnail,
	}
}

func (p *filePreview) setLazyBatch(batch map[string]any) {
	// A cancelled selection walk can cache files the client has never seen.
	// Refresh those only when the user browses or selects them again.
	if !reflect.DeepEqual(p.lastBatch, batch) {
		p.lazy.revision++
		p.lastBatch = batch
	}
	p.lazy.walk = nil
}

func (p *filePreview) cacheLazyEdit(row PreviewRow, overrides map[string]any) {
	p.lazy.files[row.Index] = lazyFileState{
		current:   lazyFile(p.resource.Files[row.Index], row),
		revision:  p.lazy.revision,
		overrides: overrides,
	}
}

func (p *filePreview) currentFile(index int) (*base.LazyItem, error) {
	state := &p.lazy.files[index]
	if state.revision != p.lazy.revision {
		if len(p.rows[index].Options) > 0 || p.callbacks[index].session != nil {
			row, err := p.render(PreviewEdit{Index: index, Overrides: state.overrides}, p.lastBatch)
			if err != nil {
				return nil, err
			}
			state.current = lazyFile(p.resource.Files[index], row)
		}
		state.revision = p.lazy.revision
	}
	return state.current, nil
}

func (p *filePreview) currentPage(page *base.LazyPage) (*base.LazyPage, error) {
	out := page
	for i, entry := range page.Items {
		if entry.Index == nil {
			continue
		}
		file, err := p.currentFile(*entry.Index)
		if err != nil {
			return nil, err
		}
		if entry == file {
			continue
		}
		if out == page {
			out = &base.LazyPage{Items: append([]*base.LazyItem(nil), page.Items...), Next: page.Next}
		}
		out.Items[i] = file
	}
	return out, nil
}

type filePageInput struct {
	Items []struct {
		base.FileInfo
		Folder string `json:"folderId"`
	} `json:"items"`
	Next string `json:"nextCursor"`
}

// Functions must stay on the original JS engine. Extract them before decoding
// the file metadata, as for a full-list resource preview.
func decodeFilePage(raw any, loader fileHook) (*filePageInput, map[int]fileHook, error) {
	data, ok := raw.(map[string]any)
	if !ok {
		return nil, nil, errors.New("loadFiles must return an object")
	}
	entries, ok := data["items"].([]any)
	if !ok {
		return nil, nil, errors.New("loadFiles must return items")
	}
	hooks := map[int]fileHook{}
	for i, entry := range entries {
		fields, ok := entry.(map[string]any)
		if !ok {
			return nil, nil, errors.New("invalid file entry")
		}
		for _, field := range []string{"path", "initialLevel", "loadFiles", "files", "lazyFiles"} {
			if _, exists := fields[field]; exists {
				return nil, nil, fmt.Errorf("invalid entry field %s", field)
			}
		}
		if id, folder := fields["folderId"]; folder {
			if name, ok := id.(string); !ok || name == "" || fields["req"] != nil || fields["options"] != nil || fields["onOptionsChange"] != nil {
				return nil, nil, errors.New("invalid directory entry")
			}
		}
		if v := fields["onOptionsChange"]; v != nil {
			fn, ok := previewFunction(v).(engine.JSFunction)
			if !ok {
				return nil, nil, errors.New("invalid file option callback")
			}
			hooks[i] = fileHook{fn, loader.session}
			delete(fields, "onOptionsChange")
		}
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return nil, nil, err
	}
	var page filePageInput
	if err = json.Unmarshal(encoded, &page); err != nil {
		return nil, nil, err
	}
	return &page, hooks, nil
}

func validLazyName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

// Called under the preview mutex, or before the first page has been published.
func (p *filePreview) loadPage(key pageKey) (*base.LazyPage, error) {
	t := p.lazy
	if cached := t.pages[key]; cached != nil {
		return cached, nil
	}
	dir := t.dirs[key.folder]
	if dir == nil {
		return nil, errors.New("unknown directory")
	}
	args := map[string]any{}
	if key.folder != "" {
		args["folderId"] = dir.id
	}
	if key.cursor != "" {
		raw, ok := t.tokens[key]
		if !ok {
			return nil, errors.New("invalid directory cursor")
		}
		args["cursor"] = raw
	}
	ctx, cancel := context.WithTimeout(p.ctx, p.timeout)
	defer cancel()
	raw, err := t.hook.session.engine.CallFunctionContext(ctx, t.hook.fn, args)
	if err != nil {
		return nil, err
	}
	wire, hooks, err := decodeFilePage(raw, t.hook)
	if err != nil {
		return nil, err
	}
	if wire.Next != "" && t.seen[pageKey{key.folder, wire.Next}] {
		return nil, errors.New("repeated directory cursor")
	}
	// Stage the new inputs separately so a failed page can be retried without
	// consuming a file index, publishing a partial result or losing callbacks.
	staged := &filePreview{ctx: p.ctx, timeout: p.timeout, batch: p.batch, lazy: t, resource: &base.Resource{}}
	page := &base.LazyPage{Items: make([]*base.LazyItem, 0, len(wire.Items))}
	newDirs := map[string]*lazyDir{}
	var added []lazyFileState
	for pos := range wire.Items {
		if err := p.ctx.Err(); err != nil {
			return nil, err
		}
		e := &wire.Items[pos]
		if !validLazyName(e.Name) {
			return nil, fmt.Errorf("invalid tree entry %q", e.Name)
		}
		item := &base.LazyItem{Name: util.ReplaceInvalidFilename(e.Name)}
		if e.Folder != "" {
			depth := 0
			for a := dir; a != nil; a = a.parent {
				depth++
				if a.id == e.Folder || depth > 128 {
					return nil, errors.New("invalid directory depth or cycle")
				}
			}
			item.Folder = gonanoid.Must()
			newDirs[item.Folder] = &lazyDir{e.Folder, path.Join(dir.path, item.Name), dir}
		} else {
			f := &e.FileInfo
			f.Path = dir.path
			f.Req = f.Req.WithResolveDefaults(p.req)
			if err = f.Req.Validate(); err != nil {
				return nil, err
			}
			if f.Size < 0 {
				return nil, errors.New("invalid file size")
			}
			ensureRequestRawURL(f.Req)
			(&base.Resource{Files: []*base.FileInfo{f}}).SanitizeExtensionResult()
			i := len(added)
			row, err := initialPreviewRow(i, f)
			if err != nil {
				return nil, err
			}
			staged.resource.Files = append(staged.resource.Files, f)
			staged.rows = append(staged.rows, row)
			staged.callbacks = append(staged.callbacks, hooks[pos])
			if len(f.Options) > 0 || hooks[pos].session != nil {
				row, err = staged.render(PreviewEdit{Index: i}, p.lastBatch)
				if err != nil {
					return nil, err
				}
			}
			row.Index += len(t.files)
			staged.rows[i].Index = row.Index
			item = lazyFile(f, row)
			added = append(added, lazyFileState{current: item, revision: t.revision})
		}
		page.Items = append(page.Items, item)
	}
	if wire.Next != "" {
		t.seen[pageKey{key.folder, wire.Next}] = true
		page.Next = gonanoid.Must()
		t.tokens[pageKey{key.folder, page.Next}] = wire.Next
	}
	for id, child := range newDirs {
		t.dirs[id] = child
	}
	p.rows = append(p.rows, staged.rows...)
	p.callbacks = append(p.callbacks, staged.callbacks...)
	p.resource.Files = append(p.resource.Files, staged.resource.Files...)
	t.files = append(t.files, added...)
	t.pages[key] = page
	return page, nil
}

func (d *Downloader) lockTree(id string) (*filePreview, error) {
	v, ok := d.previews.Load(id)
	if !ok {
		return nil, errors.New("preview expired")
	}
	p := v.(*filePreview)
	p.mu.Lock()
	if p.ctx.Err() != nil || p.lazy == nil {
		p.mu.Unlock()
		return nil, errors.New("lazy preview unavailable")
	}
	p.timer.Reset(previewLifetime)
	return p, nil
}

// LoadFiles reads or reuses a single preview page without changing the selection.
func (d *Downloader) LoadFiles(r PageRequest) (*base.LazyPage, error) {
	p, err := d.lockTree(r.ID)
	if err != nil {
		return nil, err
	}
	defer p.mu.Unlock()
	page, err := p.loadPage(pageKey{r.Folder, r.Cursor})
	if err != nil {
		return nil, err
	}
	return p.currentPage(page)
}

// SelectionRequest starts a walk with Selection or resumes it with Cursor.
type SelectionRequest struct {
	ID        string         `json:"previewId"`
	Selection *TreeSelection `json:"selection"`
	Cursor    string         `json:"cursor"`
}

// TreeSelection stores the root rule and exceptions, including re-selected descendants.
type TreeSelection struct {
	Root    bool              `json:"root"`
	Folders []FolderSelection `json:"folders,omitempty"`
	Files   []FileSelection   `json:"files,omitempty"`
}

// FolderSelection includes or excludes a subtree, including unread pages.
type FolderSelection struct {
	ID       string `json:"folderId"`
	Selected bool   `json:"selected"`
}

// FileSelection overrides the enclosing folder's selection for one file.
type FileSelection struct {
	Index    int  `json:"index"`
	Selected bool `json:"selected"`
}

// SelectedPage can be empty with Next set when a page contains only folders.
type SelectedPage struct {
	Files []*base.LazyItem `json:"files"`
	Next  string           `json:"nextCursor,omitempty"`
}

// Bound each selection reply even when a provider has no paging API.
const selectionPageSize = 500

type selectionWalk struct {
	queue      []pageKey
	pending    []*base.LazyItem
	folders    map[string]bool
	files      map[int]bool
	next, last string
	reply      *SelectedPage
}

// Each positive rule owns its subtree, except where another rule takes over.
// This also supports re-including individual files below an excluded directory.
func (p *filePreview) beginSelection(s *TreeSelection) (*selectionWalk, error) {
	t := p.lazy
	w := &selectionWalk{folders: map[string]bool{}, files: map[int]bool{}}
	if s.Root {
		w.queue = append(w.queue, pageKey{})
	}
	for _, rule := range s.Folders {
		if rule.ID == "" || t.dirs[rule.ID] == nil || w.folders[rule.ID] {
			return nil, errors.New("invalid folder selection")
		}
		w.folders[rule.ID] = true
		if rule.Selected {
			w.queue = append(w.queue, pageKey{folder: rule.ID})
		}
	}
	for _, rule := range s.Files {
		i := rule.Index
		if i < 0 || i >= len(t.files) || w.files[i] {
			return nil, errors.New("invalid file selection")
		}
		w.files[i] = true
		if rule.Selected {
			file, err := p.currentFile(i)
			if err != nil {
				return nil, err
			}
			w.pending = append(w.pending, file)
		}
	}
	return w, nil
}

// LoadSelection advances the selected subtree walk by at most one provider page.
func (d *Downloader) LoadSelection(r SelectionRequest) (*SelectedPage, error) {
	p, err := d.lockTree(r.ID)
	if err != nil {
		return nil, err
	}
	defer p.mu.Unlock()
	t := p.lazy
	if r.Selection != nil && r.Cursor == "" {
		w, err := p.beginSelection(r.Selection)
		if err != nil {
			return nil, err
		}
		t.walk = w
	} else if r.Selection != nil || r.Cursor == "" || t.walk == nil {
		return nil, errors.New("invalid selection request")
	}
	w := t.walk
	if r.Cursor != "" && w.last == r.Cursor {
		return w.reply, nil
	}
	if r.Cursor != w.next {
		return nil, errors.New("stale selection cursor")
	}
	// One directory page per step. A cancelled client simply stops requesting steps.
	if len(w.pending) < selectionPageSize && len(w.queue) > 0 {
		key := w.queue[0]
		pg, err := p.loadPage(key)
		if err != nil {
			return nil, err
		}
		// Commit progress only after all selected callbacks succeed. A retry
		// must be able to reuse the same cursor without duplicating children.
		queue, pending := w.queue[1:], w.pending
		for _, item := range pg.Items {
			if item.Folder != "" {
				if !w.folders[item.Folder] {
					queue = append(queue, pageKey{folder: item.Folder})
				}
			} else if !w.files[*item.Index] {
				file, err := p.currentFile(*item.Index)
				if err != nil {
					return nil, err
				}
				pending = append(pending, file)
			}
		}
		if pg.Next != "" {
			queue = append(queue, pageKey{key.folder, pg.Next})
		}
		w.queue, w.pending = queue, pending
	}
	count := min(len(w.pending), selectionPageSize)
	out := &SelectedPage{Files: append([]*base.LazyItem{}, w.pending[:count]...)}
	w.pending = w.pending[count:]
	if len(w.pending) == 0 {
		w.pending = nil
	}
	if len(w.queue) > 0 || len(w.pending) > 0 {
		out.Next = gonanoid.Must()
	}
	w.last, w.next, w.reply = r.Cursor, out.Next, out
	return out, nil
}
