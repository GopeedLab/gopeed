package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download/engine"
	"github.com/dop251/goja"
)

func (p *filePreview) captureResource(res *base.Resource, req *base.Request, session *engineSession, owner string) {
	p.req = req
	p.global = fileHook{}
	if res.OnOptionsChange == nil {
		return
	}
	if _, ok := p.refs[session]; !ok {
		session.Retain()
		p.refs[session] = owner
	}
	p.global = fileHook{previewFunction(res.OnOptionsChange), session}
}

func previewFunction(fn any) any {
	if f, ok := fn.(func(goja.FunctionCall) goja.Value); ok {
		return engine.JSFunction(f)
	}
	return fn
}

func clonePreview(res *base.Resource) (*base.Resource, error) {
	raw, err := json.Marshal(res)
	if err != nil {
		return nil, err
	}
	var copy base.Resource
	err = json.Unmarshal(raw, &copy)
	return &copy, err
}

func fileKey(f *base.FileInfo) string {
	if f.Key != "" {
		return "key:" + f.Key
	}
	return "path:" + f.Path + "\x00" + f.Name
}
func validateFileKeys(files []*base.FileInfo) error {
	seen := map[string]bool{}
	for _, f := range files {
		key := fileKey(f)
		if seen[key] {
			return errors.New("duplicate preview file identity; provide distinct file keys")
		}
		seen[key] = true
	}
	return nil
}

// A batch change is one JS call. Prepare effective per-file fields first so
// unsupported values and explicit overrides are handled exactly as on single edits.
func (p *filePreview) renderResource(in PreviewInput) (PreviewOutput, error) {
	var out PreviewOutput
	res, err := clonePreview(p.resource)
	if err != nil {
		return out, err
	}
	old := map[string]int{}
	for i, f := range res.Files {
		old[fileKey(f)] = i
	}
	for _, edit := range in.Files {
		row, err := p.prepare(edit, in.Batch)
		if err != nil {
			return out, err
		}
		res.Files[edit.Index].Options = row.Options
	}
	for _, field := range res.Options {
		// Batch is a complete snapshot. Omitting a previously chosen field clears it.
		field.Value = in.Batch[field.Name]
	}
	raw, err := json.Marshal(map[string]any{"req": p.req, "res": res, "options": in.Batch})
	if err != nil {
		return out, err
	}
	var args map[string]any
	if err = json.Unmarshal(raw, &args); err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(p.ctx, p.timeout)
	defer cancel()
	result, err := p.global.session.engine.CallFunctionContext(ctx, p.global.fn, args)
	if err != nil {
		return out, fmt.Errorf("resource preview: %w", err)
	}
	patch, ok := result.(map[string]any)
	if !ok {
		return out, errors.New("invalid resource preview")
	}
	// Detach functions from JS results before crossing the JSON boundary.
	hooks := map[int]any{}
	if files, ok := patch["files"].([]any); ok {
		for i, item := range files {
			if file, ok := item.(map[string]any); ok && file["onOptionsChange"] != nil {
				hooks[i] = previewFunction(file["onOptionsChange"])
				delete(file, "onOptionsChange")
			}
		}
	}
	delete(patch, "onOptionsChange")
	raw, err = json.Marshal(patch)
	if err != nil {
		return out, err
	}
	if _, replace := patch["files"]; replace {
		res.Files = nil
	}
	if _, replace := patch["options"]; replace {
		res.Options = nil
	}
	if err = json.Unmarshal(raw, res); err != nil {
		return out, err
	}
	if err = res.Validate(); err != nil {
		return out, err
	}
	res.SanitizeExtensionResult()
	if err = validateFileKeys(res.Files); err != nil {
		return out, err
	}
	fields, err := previewFields(res.Options)
	if err != nil {
		return out, err
	}
	rows := make([]PreviewRow, len(res.Files))
	callbacks := make([]fileHook, len(res.Files))
	for i, f := range res.Files {
		if f.Size < 0 || f.Name == "" || f.Req.Validate() != nil {
			return out, errors.New("invalid preview file")
		}
		f.Req = f.Req.WithResolveDefaults(p.req)
		if err = f.Req.Validate(); err != nil {
			return out, err
		}
		if f.Options, err = previewFields(f.Options); err != nil {
			return out, err
		}
		previous := -1
		rows[i] = PreviewRow{Index: i, Name: f.Name, Size: f.Size, SizeEstimated: f.SizeEstimated, Options: f.Options, Thumbnail: f.Thumbnail}
		if j, ok := old[fileKey(f)]; ok {
			previous = j
			callbacks[i] = p.callbacks[j]
			// Preserve the complete input schema when a callback hid some controls.
			if callbacks[i].session != nil && hooks[i] == nil {
				rows[i] = p.rows[j]
				rows[i].Index = i
			}
		}
		if fn := hooks[i]; fn != nil {
			callbacks[i] = fileHook{fn, p.global.session}
		}
		out.PreviousIndexes = append(out.PreviousIndexes, previous)
	}
	ensureResourceRequestRawURLs(p.req, res)
	res.CalcSize(nil)
	if err = p.ctx.Err(); err != nil {
		return out, err
	}
	// Commit only after validating the whole replacement.
	snapshot, err := clonePreview(res)
	if err != nil {
		return out, err
	}
	p.resource, p.rows, p.callbacks, p.batch = snapshot, rows, callbacks, fields
	p.lastBatch = fieldValues(fields)
	out.Res = res
	out.Files = []PreviewRow{}
	return out, nil
}
