package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/util"

	gonanoid "github.com/matoous/go-nanoid/v2"
)

type PreviewInput struct {
	ID    string         `json:"previewId"`
	Batch map[string]any `json:"batch"`
	Files []PreviewEdit  `json:"files"`
}
type PreviewEdit struct {
	Index     int            `json:"index"`
	Overrides map[string]any `json:"overrides"`
}
type PreviewOutput struct {
	Res             *base.Resource `json:"res,omitempty"`
	PreviousIndexes []int          `json:"previousIndexes,omitempty"`
	Files           []PreviewRow   `json:"files"`
}
type PreviewRow struct {
	SizeEstimated bool            `json:"sizeEstimated,omitempty"`
	Index         int             `json:"index"`
	Name          string          `json:"name"`
	Size          int64           `json:"size"`
	Thumbnail     string          `json:"thumbnail,omitempty"`
	Options       []*base.Setting `json:"options"`
	Error         string          `json:"error,omitempty"`
}
type fileHook struct {
	fn      any
	session *engineSession
}
type filePreview struct {
	lazy                            *lazyTree
	providerIdentity, providerTitle string

	id        string
	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
	timer     *time.Timer
	timeout   time.Duration
	hooks     map[*base.FileInfo]fileHook
	refs      map[*engineSession]string
	rows      []PreviewRow
	callbacks []fileHook
	batch     []*base.Setting
	global    fileHook
	req       *base.Request
	resource  *base.Resource
	lastBatch map[string]any
}

func newFilePreview(d *Downloader) *filePreview {
	ctx, cancel := context.WithCancel(d.backgroundCtx)
	return &filePreview{ctx: ctx, cancel: cancel, timeout: d.cfg.ExtensionEventTimeout, hooks: make(map[*base.FileInfo]fileHook), refs: make(map[*engineSession]string)}
}
func (p *filePreview) capture(src, dst *base.FileInfo, s *engineSession, owner string) {
	if src.OnOptionsChange == nil {
		if h, ok := p.hooks[src]; ok {
			p.hooks[dst] = h
		}
		return
	}
	if _, ok := p.refs[s]; !ok {
		s.Retain()
		p.refs[s] = owner
	}
	p.hooks[dst] = fileHook{previewFunction(src.OnOptionsChange), s}
}
func (p *filePreview) close() {
	p.cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.timer != nil {
		p.timer.Stop()
	}
	for s := range p.refs {
		s.Release()
	}
}
func (d *Downloader) ReleasePreview(id string) {
	if v, ok := d.previews.LoadAndDelete(id); ok {
		v.(*filePreview).close()
	}
}
func (d *Downloader) dropPreviews(owner string) {
	d.previews.Range(func(k, v any) bool {
		for _, o := range v.(*filePreview).refs {
			if o == owner || owner == "" {
				d.ReleasePreview(k.(string))
				break
			}
		}
		return true
	})
}

const previewLifetime = 15 * time.Minute

func initialPreviewRow(i int, f *base.FileInfo) (PreviewRow, error) {
	fields, err := previewFields(f.Options)
	if err != nil {
		return PreviewRow{}, err
	}
	if f.Req != nil {
		defaults := f.Req.ExtensionConfig().Options
		for _, field := range fields {
			if value, ok := defaults[field.Name]; ok && field.Value == nil && accepts(field, value) {
				field.Value = value
			}
		}
	}
	return PreviewRow{Index: i, Name: f.Name, Size: f.Size, SizeEstimated: f.SizeEstimated, Options: fields, Thumbnail: f.Thumbnail}, nil
}

func (p *filePreview) open(d *Downloader, res *base.Resource) error {
	if len(p.hooks) == 0 && p.global.session == nil && p.lazy == nil {
		return nil
	}
	used := make(map[*engineSession]bool)
	p.resource = res
	if p.lazy != nil {
		// Keep the input for file callbacks separate from the public first page.
		p.resource = &base.Resource{}
		used[p.lazy.hook.session] = true
	}
	if p.global.session != nil {
		used[p.global.session] = true
		if err := validateFileKeys(res.Files); err != nil {
			return err
		}
	}
	for i, f := range res.Files {
		h := p.hooks[f]
		if h.session != nil {
			used[h.session] = true
		}
		p.callbacks = append(p.callbacks, h)
		row, err := initialPreviewRow(i, f)
		if err != nil {
			return err
		}
		p.rows = append(p.rows, row)
	}
	p.hooks = nil
	if len(used) == 0 {
		return nil
	}
	for s := range p.refs {
		if !used[s] {
			s.Release()
			delete(p.refs, s)
		}
	}
	var err error
	p.batch, err = previewFields(res.Options)
	if err != nil {
		return err
	}
	for i, f := range res.Files {
		if p.callbacks[i].session == nil {
			continue
		}
		if f.Req == nil {
			return errors.New("dynamic file requires a request")
		}
		row, err := p.render(PreviewEdit{Index: i}, fieldValues(p.batch))
		if err != nil {
			return err
		}
		f.SizeEstimated = row.SizeEstimated
		f.Name, f.Size, f.Options, f.Thumbnail = row.Name, row.Size, row.Options, row.Thumbnail
		cfg := f.Req.ExtensionConfig()
		cfg.Options = fieldValues(row.Options)
		f.Req.Extension = &cfg
		if err = f.Req.Validate(); err != nil {
			return err
		}
	}
	res.CalcSize(nil)
	p.lastBatch = fieldValues(p.batch)
	if p.lazy != nil {
		page, err := p.loadPage(pageKey{})
		if err != nil {
			return err
		}
		res.LazyFiles = page
		if res.InitialLevel < 1 {
			res.InitialLevel = 1
		}
	}
	if p.global.session != nil {
		copyRes, err := clonePreview(res)
		if err != nil {
			return err
		}
		p.resource = copyRes
	}
	id, err := gonanoid.New()
	if err != nil {
		return err
	}
	d.extensionsMu.RLock()
	defer d.extensionsMu.RUnlock()
	if d.closed.Load() {
		return errors.New("downloader closed")
	}
	for _, owner := range p.refs {
		ext, err := d.requireExtensionLocked(owner)
		if err != nil {
			return err
		}
		if ext.Disabled {
			return errors.New("preview extension disabled")
		}
	}
	p.id = id
	p.timer = time.AfterFunc(previewLifetime, func() { d.ReleasePreview(id) })
	d.previews.Store(id, p)
	return nil
}
func fieldValues(fields []*base.Setting) map[string]any {
	m := map[string]any{}
	for _, f := range fields {
		if f.Value != nil {
			m[f.Name] = f.Value
		}
	}
	return m
}
func accepts(f *base.Setting, v any) bool {
	if v == nil {
		return true
	}
	if f.Multiple {
		_, err := multiSettingValues(f, v, false)
		return err == nil
	}
	if f.Type == "boolean" {
		_, ok := v.(bool)
		return ok
	}
	if !multiChoiceType(f.Type, v) {
		return false
	}
	if len(f.Options) == 0 {
		return true
	}
	for _, o := range f.Options {
		if o != nil && reflect.DeepEqual(o.Value, v) {
			return true
		}
	}
	return false
}
func previewFields(input []*base.Setting) ([]*base.Setting, error) {
	if len(input) == 0 {
		return []*base.Setting{}, nil
	}
	data, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	var fields []*base.Setting
	if err = json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, f := range fields {
		if f == nil || f.Name == "" || f.Title == "" || names[f.Name] || !accepts(f, f.Value) ||
			(f.Type != "string" && f.Type != "number" && f.Type != "boolean") ||
			(f.Multiple && (f.Type == "boolean" || len(f.Options) == 0)) {
			return nil, errors.New("invalid preview field")
		}
		names[f.Name] = true
	}
	return fields, nil
}
func (p *filePreview) prepare(edit PreviewEdit, batch map[string]any) (PreviewRow, error) {
	row := p.rows[edit.Index]
	fields, err := previewFields(row.Options)
	if err != nil {
		return row, err
	}
	values := map[string]any{}
	for _, f := range fields {
		if v, ok := batch[f.Name]; ok && v != nil && accepts(f, v) {
			for _, group := range p.batch {
				if group.Name == f.Name && group.Type == f.Type && group.Multiple == f.Multiple {
					f.Value = v
					break
				}
			}
		}
		if v, ok := edit.Overrides[f.Name]; ok {
			if !accepts(f, v) {
				return row, fmt.Errorf("invalid selection for %s", f.Name)
			}
			f.Value = v
		}
		values[f.Name] = f.Value
	}
	for key := range edit.Overrides {
		if _, ok := values[key]; !ok {
			return row, errors.New("unknown option")
		}
	}
	row.Options = fields
	return row, nil
}
func (p *filePreview) render(edit PreviewEdit, batch map[string]any) (PreviewRow, error) {
	row, err := p.prepare(edit, batch)
	if err != nil {
		return row, err
	}
	h := p.callbacks[edit.Index]
	if h.session == nil {
		return row, nil
	}
	ctx, cancel := context.WithTimeout(p.ctx, p.timeout)
	defer cancel()
	// Give JS plain objects, never pointers to the stored resource or request.
	file := *p.resource.Files[edit.Index]
	file.SizeEstimated = row.SizeEstimated
	file.Name, file.Options, file.Size, file.Thumbnail = row.Name, row.Options, row.Size, row.Thumbnail
	raw, err := json.Marshal(map[string]any{"req": file.Req, "file": file, "options": fieldValues(row.Options)})
	if err != nil {
		return row, err
	}
	var args map[string]any
	if err = json.Unmarshal(raw, &args); err != nil {
		return row, err
	}
	result, err := h.session.engine.CallFunctionContext(ctx, h.fn, args)
	if err != nil {
		return row, fmt.Errorf("option preview failed: %w", err)
	}
	raw, err = json.Marshal(result)
	if err != nil {
		return row, err
	}
	var patch struct {
		SizeEstimated *bool           `json:"sizeEstimated"`
		Name          *string         `json:"name"`
		Size          *int64          `json:"size"`
		Thumbnail     *string         `json:"thumbnail"`
		Options       []*base.Setting `json:"options"`
	}
	if len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &patch) != nil {
		return row, errors.New("invalid preview response")
	}
	if patch.Name != nil {
		row.Name = *patch.Name
	}
	if patch.Size != nil {
		row.Size = *patch.Size
	}
	if patch.SizeEstimated != nil {
		row.SizeEstimated = *patch.SizeEstimated
	}
	if row.Name == "" || util.ReplaceInvalidFilename(row.Name) != row.Name || row.Size < 0 || (p.lazy != nil && !validLazyName(row.Name)) {
		return row, errors.New("invalid preview name or size")
	}
	if patch.Thumbnail != nil {
		f := &base.FileInfo{Thumbnail: *patch.Thumbnail}
		(&base.Resource{Files: []*base.FileInfo{f}}).SanitizeExtensionResult()
		row.Thumbnail = f.Thumbnail
	}
	if patch.Options != nil {
		row.Options, err = previewFields(patch.Options)
	}
	return row, err
}
func (d *Downloader) PreviewOptions(input PreviewInput) (PreviewOutput, error) {
	var out PreviewOutput
	v, ok := d.previews.Load(input.ID)
	if !ok {
		return out, errors.New("preview expired")
	}
	p := v.(*filePreview)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctx.Err() != nil {
		return out, errors.New("preview closed")
	}
	p.timer.Reset(previewLifetime)
	seen := map[int]bool{}
	fields := p.batch
	for k, v := range input.Batch {
		valid := false
		for _, f := range fields {
			if f.Name == k && accepts(f, v) {
				valid = true
				break
			}
		}
		if !valid {
			return out, errors.New("invalid batch selection")
		}
	}
	out.Files = []PreviewRow{}
	for _, edit := range input.Files {
		if edit.Index < 0 || edit.Index >= len(p.rows) || seen[edit.Index] {
			return PreviewOutput{}, errors.New("invalid preview index")
		}
		seen[edit.Index] = true
	}
	if p.global.session != nil {
		// Missing and null batch values both leave that field at its file default.
		batch := map[string]any{}
		for name, v := range input.Batch {
			if v != nil {
				batch[name] = v
			}
		}
		input.Batch = batch
	}
	if p.lazy != nil {
		p.setLazyBatch(input.Batch)
	}
	if p.global.session != nil && !reflect.DeepEqual(p.lastBatch, input.Batch) {
		return p.renderResource(input)
	}
	for _, edit := range input.Files {
		row, err := p.render(edit, input.Batch)
		if err != nil {
			row = PreviewRow{Index: edit.Index, Error: err.Error()}
		} else if p.lazy != nil {
			p.cacheLazyEdit(row, edit.Overrides)
		} else if p.global.session != nil {
			f := p.resource.Files[edit.Index]
			f.SizeEstimated = row.SizeEstimated
			f.Name, f.Size, f.Thumbnail, f.Options = row.Name, row.Size, row.Thumbnail, row.Options
		}
		out.Files = append(out.Files, row)
	}
	return out, nil
}
