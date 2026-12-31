package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/internal/githubmirror"
	"github.com/GopeedLab/gopeed/internal/logger"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download/engine"
	gojaerror "github.com/GopeedLab/gopeed/pkg/download/engine/inject/error"
	gojautil "github.com/GopeedLab/gopeed/pkg/download/engine/util"
	enginewebview "github.com/GopeedLab/gopeed/pkg/download/engine/webview"
	"github.com/GopeedLab/gopeed/pkg/util"
	"github.com/dop251/goja"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/transport"
)

var (
	gitSuffix = ".git"

	extensionsDir       = "extensions"
	extensionIgnoreDirs = []string{gitSuffix, "node_modules"}

	ErrExtensionNoManifest = fmt.Errorf("manifest.json not found")
	ErrExtensionNotFound   = fmt.Errorf("extension not found")
)

type ActivationEvent string

const (
	EventOnResolve ActivationEvent = "onResolve"
	EventOnStart   ActivationEvent = "onStart"
	EventOnError   ActivationEvent = "onError"
	EventOnDone    ActivationEvent = "onDone"
)

func (d *Downloader) InstallExtensionByGit(url string) (*Extension, error) {
	return d.fetchExtensionByGit(url, d.InstallExtensionByFolder)
}

func (d *Downloader) InstallExtensionByFolder(path string, devMode bool) (*Extension, error) {
	return d.installExtensionByFolder(path, devMode, nil)
}

// expected identifies the installation that requested a Git update. Recheck it
// after the clone so an in-flight update cannot revive an uninstalled extension.
func (d *Downloader) installExtensionByFolder(path string, devMode bool, expected *Extension) (*Extension, error) {
	ext, err := d.parseExtensionByPath(path)
	if err != nil {
		return nil, err
	}

	d.extensionsMu.Lock()
	defer d.extensionsMu.Unlock()
	idx := slices.IndexFunc(d.extensions, func(e *Extension) bool { return e.Identity == ext.Identity })
	var installedExt *Extension
	if idx >= 0 {
		installedExt = d.extensions[idx]
	}
	if expected != nil {
		if ext.Identity != expected.Identity {
			return nil, fmt.Errorf("repository manifest identity does not match %q", expected.Identity)
		}
		if installedExt == nil || !installedExt.UpdatedAt.Equal(expected.UpdatedAt) {
			return nil, fmt.Errorf("extension installation changed during update")
		}
	}
	if installedExt != nil && installedExt.DevMode != devMode {
		return nil, fmt.Errorf("extension %q already has a different installation mode", ext.Identity)
	}
	// Installation state comes from the host, independently of manifest fields.
	ext.DevMode, ext.DevPath = devMode, ""
	// if dev mode, don't copy to the extensions' directory
	if devMode {
		ext.DevPath, err = filepath.Abs(path)
		if err != nil {
			return nil, err
		}
	} else {
		if err = util.CopyDir(path, d.ExtensionPath(ext), extensionIgnoreDirs...); err != nil {
			return nil, err
		}
	}

	// if extension is not installed, add it to the list, otherwise update it
	if installedExt == nil {
		ext.CreatedAt = time.Now()
		ext.UpdatedAt = ext.CreatedAt
		if err := d.storage.Put(bucketExtension, ext.Identity, ext); err != nil {
			return nil, err
		}
		d.extensions = append(d.extensions, ext)
		d.webviewProfilesLock.Lock()
		delete(d.webviewProfiles, ext.Identity)
		d.webviewProfilesLock.Unlock()
		return ext, nil
	}
	updated := installedExt.snapshot()
	updated.update(ext)
	if err := d.storage.Put(bucketExtension, updated.Identity, updated); err != nil {
		return nil, err
	}
	d.extensions[idx] = updated
	return updated, nil
}

// UpgradeCheckExtension Check if there is a new version for the extension.
func (d *Downloader) UpgradeCheckExtension(identity string) (newVersion string, err error) {
	ext, err := d.GetExtension(identity)
	if err != nil {
		return
	}
	installUrl := ext.buildInstallUrl()
	if installUrl == "" {
		return
	}
	_, err = d.fetchExtensionByGit(installUrl, func(tempExtPath string, devMode bool) (*Extension, error) {
		tempExt, err := d.parseExtensionByPath(tempExtPath)
		if err != nil {
			return nil, err
		}
		if tempExt.Identity != identity {
			return nil, fmt.Errorf("repository manifest identity does not match %q", identity)
		}
		if tempExt.Version != ext.Version {
			newVersion = tempExt.Version
		}
		return tempExt, nil
	})
	return
}

func (d *Downloader) UpgradeExtension(identity string) error {
	ext, err := d.GetExtension(identity)
	if err != nil {
		return err
	}
	installUrl := ext.buildInstallUrl()
	if installUrl == "" {
		return nil
	}
	_, err = d.fetchExtensionByGit(installUrl, func(path string, devMode bool) (*Extension, error) {
		return d.installExtensionByFolder(path, devMode, ext)
	})
	return err
}

func (d *Downloader) UpdateExtensionSettings(identity string, settings map[string]any) error {
	d.extensionsMu.Lock()
	defer d.extensionsMu.Unlock()
	ext, err := d.requireExtensionLocked(identity)
	if err != nil {
		return err
	}
	updated := ext.snapshot()
	for _, setting := range updated.Settings {
		if value, ok := settings[setting.Name]; ok {
			if setting.Multiple {
				values, err := multiSettingValues(setting, value, true)
				if err != nil {
					return err
				}
				setting.Value = values
			} else {
				if kind := reflect.ValueOf(value).Kind(); kind == reflect.Slice || kind == reflect.Array {
					return fmt.Errorf("setting %q expects a single value", setting.Name)
				}
				setting.Value = tryParse(value, setting.Type)
			}
		}
	}
	if err := d.storage.Put(bucketExtension, ext.Identity, updated); err != nil {
		return err
	}
	ext.Settings = updated.Settings
	return nil
}

func (d *Downloader) SwitchExtension(identity string, status bool) error {
	d.extensionsMu.Lock()
	defer d.extensionsMu.Unlock()
	ext, err := d.requireExtensionLocked(identity)
	if err != nil {
		return err
	}
	updated := *ext
	updated.Disabled = !status
	if err := d.storage.Put(bucketExtension, ext.Identity, &updated); err != nil {
		return err
	}
	ext.Disabled = updated.Disabled
	if !status {
		d.dropPreviews(identity)
	}
	return nil
}

func (d *Downloader) DeleteExtension(identity string) error {
	d.extensionsMu.Lock()
	defer d.extensionsMu.Unlock()
	ext, err := d.requireExtensionLocked(identity)
	if err != nil {
		return err
	}
	if err := d.removeExtensionWebViewProfile(identity); err != nil {
		return fmt.Errorf("remove extension WebView data: %w", err)
	}
	// remove from disk
	if !ext.DevMode {
		if err := os.RemoveAll(d.ExtensionPath(ext)); err != nil {
			return err
		}
	}
	if err = d.storage.Delete(bucketExtensionStorage, identity); err != nil {
		return err
	}
	if err = d.storage.Delete(bucketExtension, identity); err != nil {
		return err
	}
	// remove from extensions
	for i, e := range d.extensions {
		if e.Identity == identity {
			d.dropPreviews(identity)
			d.extensions = append(d.extensions[:i], d.extensions[i+1:]...)
			break
		}
	}
	return nil
}

func (d *Downloader) GetExtensions() []*Extension {
	d.extensionsMu.RLock()
	defer d.extensionsMu.RUnlock()
	extensions := make([]*Extension, len(d.extensions))
	for i, ext := range d.extensions {
		extensions[i] = ext.snapshot()
	}
	return extensions
}

func (d *Downloader) GetExtension(identity string) (*Extension, error) {
	d.extensionsMu.RLock()
	defer d.extensionsMu.RUnlock()
	ext, err := d.requireExtensionLocked(identity)
	if err != nil {
		return nil, err
	}
	return ext.snapshot(), nil
}

func (d *Downloader) requireExtensionLocked(identity string) (*Extension, error) {
	extension := d.getExtension(identity)
	if extension == nil {
		return nil, ErrExtensionNotFound
	}
	return extension, nil
}

func (d *Downloader) getExtension(identity string) *Extension {
	for _, ext := range d.extensions {
		if ext.Identity == identity {
			return ext
		}
	}
	return nil
}

// waitForExtensionGit waits for clones and their install/check handlers before
// shutdown releases storage and temporary files. Close cancels backgroundCtx first.
func (d *Downloader) waitForExtensionGit() {
	d.extensionGitLock.Lock()
	d.extensionGitLock.Unlock()
	d.extensionGitWG.Wait()
}

func (d *Downloader) fetchExtensionByGit(rawURL string, handler func(string, bool) (*Extension, error)) (*Extension, error) {
	// Pair admission with shutdown so no operation is added after its wait starts.
	d.extensionGitLock.Lock()
	if d.closed.Load() {
		d.extensionGitLock.Unlock()
		return nil, fmt.Errorf("downloader is closed")
	}
	d.extensionGitWG.Add(1)
	d.extensionGitLock.Unlock()
	defer d.extensionGitWG.Done()
	ctx := d.backgroundCtx
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") {
		rawURL = "https://" + rawURL
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("invalid extension repository URL")
	}
	subPath := filepath.FromSlash(parsed.Fragment)
	if filepath.IsAbs(subPath) || subPath == ".." || strings.HasPrefix(filepath.Clean(subPath), ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("invalid extension directory")
	}
	parsed.Fragment = ""
	parsed.Path = strings.TrimSuffix(strings.TrimRight(parsed.Path, "/"), gitSuffix) + gitSuffix
	officialURL := parsed.String()
	cfg, err := d.GetConfig()
	if err != nil {
		return nil, err
	}
	proxyOptions := transport.ProxyOptions{}
	if proxyURL := cfg.Proxy.ToUrl(); proxyURL != nil {
		proxyOptions.URL = proxyURL.Scheme + "://" + proxyURL.Host
		if proxyURL.User != nil {
			proxyOptions.Username = proxyURL.User.Username()
			proxyOptions.Password, _ = proxyURL.User.Password()
		}
	}
	tempDir, err := os.MkdirTemp(d.cfg.TempDir, "gopeed-extension-")
	if err != nil {
		return nil, err
	}
	if err = d.tempFiles.Track(tempDir); err != nil {
		_ = os.RemoveAll(tempDir)
		return nil, err
	}
	defer d.tempFiles.Remove(tempDir)
	repoDir := filepath.Join(tempDir, "repo")
	repo, err := githubmirror.Fallback(ctx, cfg.GithubMirror, officialURL,
		githubmirror.Options[*git.Repository]{Kind: githubmirror.Repository},
		func(ctx context.Context, candidate string) (*git.Repository, error) {
			if err := os.RemoveAll(repoDir); err != nil {
				return nil, err
			}
			return git.PlainCloneContext(ctx, repoDir, false, &git.CloneOptions{URL: candidate, Depth: 1, ProxyOptions: proxyOptions})
		},
	)
	if err != nil {
		return nil, err
	}
	// Preserve the canonical source instead of persisting a selected mirror.
	repoConfig, err := repo.Config()
	if err != nil {
		return nil, err
	}
	if remote := repoConfig.Remotes["origin"]; remote != nil {
		remote.URLs = []string{officialURL}
	}
	if err = repo.SetConfig(repoConfig); err != nil {
		return nil, err
	}
	return handler(filepath.Join(repoDir, subPath), false)
}

func (d *Downloader) parseExtensionByPath(path string) (*Extension, error) {
	// resolve extension manifest
	manifestTempPath := filepath.Join(path, "manifest.json")
	if _, err := os.Stat(manifestTempPath); os.IsNotExist(err) {
		return nil, ErrExtensionNoManifest
	}
	file, err := os.ReadFile(manifestTempPath)
	if err != nil {
		return nil, err
	}
	var ext Extension
	if err = json.Unmarshal(file, &ext); err != nil {
		return nil, err
	}
	if err = ext.validate(); err != nil {
		return nil, err
	}
	ext.Identity = ext.buildIdentity()
	return &ext, nil
}

func (d *Downloader) triggerOnResolve(req *base.Request) (*base.Resource, error) {
	return d.resolveWithExtensions(req, d.GetExtensions(), nil)
}

func (d *Downloader) resolveWithExtensions(req *base.Request, extensions []*Extension, p *filePreview) (res *base.Resource, err error) {
	err = doTrigger(d, extensions,
		EventOnResolve,
		req,
		&OnResolveContext{
			Req: req,
		},
		func(ext *Extension, gopeed *Instance, ctx *OnResolveContext) {
			if ctx.Res == nil {
				return
			}
			// An extension later in the chain may replace a previous result.
			if p != nil && ctx.Res != res {
				p.lazy = nil
			}
			// Only the host can supply a lazy preview page and its handles.
			ctx.Res.LazyFiles = nil
			if ctx.Res.LoadFiles != nil && p != nil {
				if strings.TrimSpace(ctx.Res.Name) == "" {
					ctx.Res.Name = ""
				}
				p.captureLoader(ctx.Res, req, gopeed.session, ext.Identity)
				p.providerIdentity, p.providerTitle = ext.Identity, ext.Title
				ctx.Res.LoadFiles, ctx.Res.OnOptionsChange = nil, nil
				if ctx.Res.Files == nil {
					ctx.Res.SanitizeExtensionResult()
				}
			} else if len(ctx.Res.Files) > 0 {
				if err := ctx.Res.Validate(); err != nil {
					gopeed.Logger.logger.Warn().Err(err).Msgf("[%s] resource invalid", ext.buildIdentity())
					return
				}
				if p != nil {
					p.captureResource(ctx.Res, req, gopeed.session, ext.Identity)
					p.providerIdentity, p.providerTitle = ext.Identity, ext.Title
				}
				ctx.Res.OnOptionsChange = nil
				for i, file := range ctx.Res.Files {
					c := *file
					c.Req = file.Req.WithResolveDefaults(req)
					if p != nil {
						p.capture(file, &c, gopeed.session, ext.Identity)
					}
					c.OnOptionsChange = nil
					ctx.Res.Files[i] = &c
				}
				ctx.Res.SanitizeExtensionResult()
				ensureResourceRequestRawURLs(req, ctx.Res)
				ctx.Res.CalcSize(nil)
			}
			res = ctx.Res
		},
	)
	if err == nil && p != nil && p.lazy != nil && res != nil && res.Files != nil {
		return nil, errors.New("use either loadFiles or files")
	}
	return
}

func (d *Downloader) resolveTaskExtensions(task base.ResolveTask, p *filePreview) (*base.Resource, error) {
	req := task.Req
	identity := req.ExtensionConfig().Identity
	if identity == "" {
		if req.BrowserAnchor() != nil {
			return nil, errors.New("browser anchor requires an extension identity")
		}
		return d.resolveWithExtensions(req, d.GetExtensions(), p)
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	ext, err := d.GetExtension(identity)
	if err != nil || ext.Disabled {
		return nil, ErrExtensionNotFound
	}
	if req.BrowserAnchor() != nil {
		req, err = ext.browserRequest(req)
		if err != nil {
			return nil, err
		}
	}
	res, err := d.resolveWithExtensions(req, []*Extension{ext}, p)
	if err == nil && res != nil && req.BrowserAnchor() != nil {
		for _, file := range res.Files {
			if err := file.Req.Validate(); err != nil {
				return nil, fmt.Errorf("invalid file %q: %w", file.Name, err)
			}
		}
	}
	return res, err
}

func (d *Downloader) triggerOnStart(task *Task) error {
	return doTrigger(d, d.GetExtensions(),
		EventOnStart,
		task.Meta.Req,
		&OnStartContext{
			Task: newOnStartExtensionTask(task),
		},
		func(ext *Extension, gopeed *Instance, ctx *OnStartContext) {
			// Validate request structure
			if ctx.Task.Meta.Req != nil {
				if err := ctx.Task.Meta.Req.Validate(); err != nil {
					gopeed.Logger.logger.Warn().Err(err).Msgf("[%s] request invalid", ext.buildIdentity())
					return
				}
			}
		},
	)
}

func (d *Downloader) triggerOnError(task *Task, err error) {
	doTrigger(d, d.GetExtensions(),
		EventOnError,
		task.Meta.Req,
		&OnErrorContext{
			Task:  newOnErrorExtensionTask(d, task),
			Error: err,
		},
		nil,
	)
}

func (d *Downloader) triggerOnDone(task *Task) {
	doTrigger(d, d.GetExtensions(),
		EventOnDone,
		task.Meta.Req,
		&OnDoneContext{
			Task: newOnDoneExtensionTask(task),
		},
		nil,
	)
}

func doTrigger[T any](d *Downloader, extensions []*Extension, event ActivationEvent, req *base.Request, ctx T, handler func(ext *Extension, gopeed *Instance, ctx T)) error {
	var err error
	for _, ext := range extensions {
		if ext.Disabled {
			continue
		}
		for _, script := range ext.Scripts {
			if script.match(event, req) {
				// A retained file callback must keep its own script environment.
				gopeed := &Instance{Events: make(InstanceEvents)}
				gopeed.Info = NewExtensionInfo(ext)
				gopeed.Logger = newInstanceLogger(ext, d.ExtensionLogger)
				gopeed.Settings = parseSettings(ext.Settings)
				gopeed.Storage = &ContextStorage{
					storage:  d.storage,
					identity: ext.buildIdentity(),
				}
				scriptFilePath := filepath.Join(d.ExtensionPath(ext), script.Entry)
				if _, err = os.Stat(scriptFilePath); os.IsNotExist(err) {
					gopeed.Logger.logger.Error().Err(err).Msgf("[%s] script file not exist", ext.buildIdentity())
					continue
				}
				func() {
					var scriptFile *os.File
					scriptFile, err = os.Open(scriptFilePath)
					if err != nil {
						gopeed.Logger.logger.Error().Err(err).Msgf("[%s] open script file failed", ext.buildIdentity())
						return
					}
					defer scriptFile.Close()
					var scriptBuf []byte
					scriptBuf, err = io.ReadAll(scriptFile)
					if err != nil {
						gopeed.Logger.logger.Error().Err(err).Msgf("[%s] read script file failed", ext.buildIdentity())
						return
					}
					// Init request labels
					if req.Labels == nil {
						req.Labels = make(map[string]string)
					}
					engine, session := d.newExtensionEngine()
					defer session.CloseIfIdle()
					timeout := d.cfg.ExtensionEventTimeout
					if event == EventOnResolve && req.BrowserAnchor() != nil && d.cfg.BrowserResolveTimeout > 0 {
						timeout = d.cfg.BrowserResolveTimeout
					}
					eventCtx, cancelEvent := context.WithTimeout(d.backgroundCtx, timeout)
					defer cancelEvent()
					defer func() {
						if eventCtx.Err() != nil {
							session.Close()
						}
					}()
					gopeed.session = session
					gopeed.Runtime = &InstanceRuntime{
						WebView: d.newExtensionWebViewRuntime(session, ext.buildIdentity()),
					}
					err = injectGopeed(engine.Runtime, gopeed, engine.Post)
					if err != nil {
						gopeed.Logger.logger.Error().Err(err).Msgf("[%s] engine inject failed", ext.buildIdentity())
						return
					}
					_, err = engine.RunStringContext(eventCtx, string(scriptBuf))
					if err != nil {
						gopeed.Logger.logger.Error().Err(err).Msgf("[%s] run script failed", ext.buildIdentity())
						return
					}
					if fn, ok := gopeed.Events[event]; ok {
						_, err = engine.CallFunctionContext(eventCtx, fn, ctx)
						if err != nil {
							gopeed.Logger.logger.Error().Err(err).Msgf("[%s] call function failed: %s", ext.buildIdentity(), event)
							return
						}
						if handler != nil {
							handler(ext, gopeed, ctx)
						}
					}
				}()
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return err
				}
			}
		}
	}

	// Only return MessageError
	if me, ok := gojautil.AssertError[*gojaerror.MessageError](err); ok {
		return me
	}
	return nil
}

func (d *Downloader) ExtensionPath(ext *Extension) string {
	if ext.DevMode {
		return ext.DevPath
	}
	return filepath.Join(d.cfg.StorageDir, extensionsDir, ext.Identity)
}

type Extension struct {
	// Identity is global unique for an extension, it's a combination of author and name
	Identity    string `json:"identity"`
	Name        string `json:"name"`
	Author      string `json:"author"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	// Version semantic version string, like: 1.0.0
	Version string `json:"version"`
	// Homepage homepage url
	Homepage string `json:"homepage"`
	// Repository git repository info
	Repository *Repository       `json:"repository"`
	Scripts    []*Script         `json:"scripts"`
	Browser    *ExtensionBrowser `json:"browser,omitempty"`
	Settings   []*Setting        `json:"settings"`
	// Disabled if true, this extension will be ignored
	Disabled bool `json:"disabled"`

	DevMode bool `json:"devMode"`
	// DevPath is the local path of extension source code
	DevPath string `json:"devPath"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Manifest scripts, options and repository metadata are replaced as a whole.
// Settings are updated individually and need independent records for readers.
func (e *Extension) snapshot() *Extension {
	ext := *e
	if len(e.Settings) == 0 {
		return &ext
	}
	ext.Settings = make([]*Setting, 0, len(e.Settings))
	for _, setting := range e.Settings {
		if setting != nil {
			copy := *setting
			if values, ok := setting.Value.([]any); ok {
				copy.Value = slices.Clone(values)
			}
			ext.Settings = append(ext.Settings, &copy)
		}
	}
	return &ext
}

func (e *Extension) validate() error {
	if e.Name == "" {
		return fmt.Errorf("extension name is required")
	}
	identity := e.buildIdentity()
	if !filepath.IsLocal(identity) || identity == "." || strings.ContainsAny(identity, `/\`) {
		return fmt.Errorf("invalid extension identity")
	}
	for _, setting := range e.Settings {
		if setting == nil {
			return fmt.Errorf("invalid extension setting")
		}
		if setting.Multiple {
			if err := validateMultiSetting(setting); err != nil {
				return err
			}
		}
	}
	for _, script := range e.Scripts {
		if script == nil || !filepath.IsLocal(script.Entry) {
			return fmt.Errorf("invalid extension script entry")
		}
	}
	if e.Browser != nil {
		if err := e.Browser.validate(e.Scripts); err != nil {
			return err
		}
	}
	if e.Title == "" {
		return fmt.Errorf("extension title is required")
	}
	if e.Version == "" {
		return fmt.Errorf("extension version is required")
	}
	return nil
}

func (e *Extension) buildIdentity() string {
	if e.Author == "" {
		return e.Name
	}
	return e.Author + "@" + e.Name
}

func (e *Extension) buildInstallUrl() string {
	if e.Repository == nil || e.Repository.Url == "" {
		return ""
	}
	repoUrl := e.Repository.Url
	if e.Repository.Directory != "" {
		if strings.HasSuffix(repoUrl, "/") {
			repoUrl = repoUrl[:len(repoUrl)-1]
		}
		dir := e.Repository.Directory
		if strings.HasPrefix(dir, "/") {
			dir = dir[1:]
		}
		repoUrl = repoUrl + "#" + dir
	}
	return repoUrl
}

func (e *Extension) update(newExt *Extension) error {
	e.DevPath = newExt.DevPath
	e.Title = newExt.Title
	e.Description = newExt.Description
	e.Icon = newExt.Icon
	e.Version = newExt.Version
	e.Homepage = newExt.Homepage
	e.Repository = newExt.Repository
	e.Scripts = newExt.Scripts
	e.Browser = newExt.Browser
	// Adopt the new manifest, retaining values compatible with the new definitions.
	previous := make(map[string]*Setting, len(e.Settings))
	for _, setting := range e.Settings {
		previous[setting.Name] = setting
	}
	e.Settings = make([]*Setting, 0, len(newExt.Settings))
	for _, definition := range newExt.Settings {
		setting := *definition
		old := previous[setting.Name]
		if old != nil && old.Type == SettingTypeString && setting.Type == SettingTypePassword && !old.Multiple {
			// Keep existing credentials when an extension starts masking a string field.
			setting.Value = old.Value
		} else if old != nil && old.Type == setting.Type {
			if setting.Multiple {
				setting.Value = mergeMultiSetting(old, &setting)
			} else if !old.Multiple {
				setting.Value = old.Value
			}
		}
		e.Settings = append(e.Settings, &setting)
	}
	e.UpdatedAt = time.Now()
	return nil
}

type Repository struct {
	Url       string `json:"url"`
	Directory string `json:"directory"`
}

type Script struct {
	// Event active event name
	Event string `json:"event"`
	// Match rules
	Match *Match `json:"match"`
	// Entry js script file path
	Entry string `json:"entry"`
}

func (s *Script) match(event ActivationEvent, req *base.Request) bool {
	if s.Event == "" {
		return false
	}
	if s.Event != string(event) {
		return false
	}
	if s.Match == nil || (len(s.Match.Urls) == 0 && len(s.Match.Labels) == 0) {
		return false
	}

	// match url
	targetURL := req.RawURL
	if targetURL == "" {
		targetURL = req.URL
	}
	for _, url := range s.Match.Urls {
		if util.Match(url, targetURL) {
			return true
		}
	}

	// match label
	for _, label := range s.Match.Labels {
		if _, ok := req.Labels[label]; ok {
			return true
		}
	}
	return false
}

type Match struct {
	// Urls match expression, refer to https://developer.chrome.com/docs/extensions/mv3/match_patterns/
	Urls []string `json:"urls"`
	// Labels match request labels
	Labels []string `json:"labels"`
}

// Keep the public manifest types compatible with existing API clients.
type SettingType = base.SettingType
type Setting = base.Setting
type Option = base.Option

const (
	SettingTypeString   = base.SettingTypeString
	SettingTypeNumber   = base.SettingTypeNumber
	SettingTypeBoolean  = base.SettingTypeBoolean
	SettingTypePassword = base.SettingTypePassword
)

// Instance inject to js context when extension script is activated
type Instance struct {
	session  *engineSession
	Events   InstanceEvents   `json:"events"`
	Info     *ExtensionInfo   `json:"info"`
	Logger   *InstanceLogger  `json:"logger"`
	Settings map[string]any   `json:"settings"`
	Storage  *ContextStorage  `json:"storage"`
	Runtime  *InstanceRuntime `json:"runtime"`
}

type InstanceRuntime struct {
	WebView *enginewebview.Runtime `json:"webview"`
}

type InstanceEvents map[ActivationEvent]engine.JSFunction

func (h InstanceEvents) register(name ActivationEvent, fn engine.JSFunction) {
	h[name] = fn
}

func (h InstanceEvents) OnResolve(fn engine.JSFunction) {
	h.register(EventOnResolve, fn)
}

func (h InstanceEvents) OnStart(fn engine.JSFunction) {
	h.register(EventOnStart, fn)
}

func (h InstanceEvents) OnError(fn engine.JSFunction) {
	h.register(EventOnError, fn)
}

func (h InstanceEvents) OnDone(fn engine.JSFunction) {
	h.register(EventOnDone, fn)
}

type ExtensionInfo struct {
	Identity string `json:"identity"`
	Name     string `json:"name"`
	Author   string `json:"author"`
	Title    string `json:"title"`
	Version  string `json:"version"`
}

func NewExtensionInfo(ext *Extension) *ExtensionInfo {
	return &ExtensionInfo{
		Identity: ext.buildIdentity(),
		Name:     ext.Name,
		Author:   ext.Author,
		Title:    ext.Title,
		Version:  ext.Version,
	}
}

type InstanceLogger struct {
	identity string
	devMode  bool
	logger   *logger.Logger
}

func (l *InstanceLogger) Debug(msg ...goja.Value) {
	if l.devMode {
		l.logger.Debug().Msg(l.append(msg...))
	}
}

func (l *InstanceLogger) Info(msg ...goja.Value) {
	l.logger.Info().Msg(l.append(msg...))
}

func (l *InstanceLogger) Warn(msg ...goja.Value) {
	l.logger.Warn().Msg(l.append(msg...))
}

func (l *InstanceLogger) Error(msg ...goja.Value) {
	l.logger.Error().Msg(l.append(msg...))
}

func (l *InstanceLogger) append(msg ...goja.Value) string {
	strMsg := make([]string, len(msg))
	for i, m := range msg {
		strMsg[i] = m.String()
	}
	return fmt.Sprintf("[%s] %s", l.identity, strings.Join(strMsg, " "))
}

func newInstanceLogger(extension *Extension, logger *logger.Logger) *InstanceLogger {
	return &InstanceLogger{
		identity: extension.buildIdentity(),
		devMode:  extension.DevMode,
		logger:   logger,
	}
}

type OnResolveContext struct {
	Req *base.Request  `json:"req"`
	Res *base.Resource `json:"res"`
}

type OnStartContext struct {
	Task *ExtensionTask `json:"task"`
}

type OnErrorContext struct {
	Task  *OnErrorExtensionTask `json:"task"`
	Error error                 `json:"error"`
}

type OnDoneContext struct {
	Task *Task `json:"task"`
}

// ExtensionTask is a wrapper of Task, it's used to interact with extension scripts.
// Avoid extension scripts modifying task directly, use ExtensionTask to encapsulate task,
// only some fields can be modified, such as request info.
type ExtensionTask struct {
	*Task
	Meta *ExtensionTaskMeta `json:"meta"`
}

// ExtensionTaskMeta preserves metadata fields while exposing request operations
// at the existing meta.req path.
type ExtensionTaskMeta struct {
	*fetcher.FetcherMeta
	Req *ExtensionTaskRequest `json:"req"`
}

// OnErrorExtensionTask adds error-recovery controls to ExtensionTask.
// Continue is intentionally only exposed to onError handlers.
type OnErrorExtensionTask struct {
	download *Downloader

	*ExtensionTask
}

func cloneExtensionTask(task *Task) *Task {
	if task.statusLock != nil {
		task.statusLock.Lock()
		defer task.statusLock.Unlock()
	}
	newTask := task.cloneLocked()
	newTask.Meta.Req = task.Meta.Req
	return newTask
}

func newExtensionTask(task *Task) *ExtensionTask {
	view := cloneExtensionTask(task)
	return &ExtensionTask{
		Task: view,
		Meta: &ExtensionTaskMeta{
			FetcherMeta: view.Meta,
			Req:         &ExtensionTaskRequest{Request: view.Meta.Req, task: view},
		},
	}
}

func newOnStartExtensionTask(task *Task) *ExtensionTask {
	return newExtensionTask(task)
}

func newOnErrorExtensionTask(download *Downloader, task *Task) *OnErrorExtensionTask {
	return &OnErrorExtensionTask{
		download:      download,
		ExtensionTask: newExtensionTask(task),
	}
}

func newOnDoneExtensionTask(task *Task) *Task {
	return cloneExtensionTask(task)
}

// SetUrl replaces the task request URL.
//
// Deprecated: Use task.meta.req.setUrl instead.
func (t *ExtensionTask) SetUrl(url string) {
	t.Meta.Req.SetUrl(url)
}

func (t *OnErrorExtensionTask) Continue() error {
	return t.download.Continue(&TaskFilter{
		IDs: []string{t.ID},
	})
}

func parseSettings(settings []*Setting) map[string]any {
	m := make(map[string]any)
	for _, s := range settings {
		if s.Multiple {
			// Scripts may mutate their own array without changing the stored preferences.
			values, _ := s.Value.([]any)
			m[s.Name] = append([]any{}, values...)
		} else {
			m[s.Name] = tryParse(s.Value, s.Type)
		}
	}
	return m
}

func tryParse(val any, settingType SettingType) any {
	if val == nil {
		return nil
	}
	switch settingType {
	case SettingTypeString, SettingTypePassword:
		return fmt.Sprint(val)
	case SettingTypeNumber:
		vv, err := strconv.ParseFloat(fmt.Sprint(val), 64)
		if err != nil {
			return nil
		}
		return vv
	case SettingTypeBoolean:
		vv, err := strconv.ParseBool(fmt.Sprint(val))
		if err != nil {
			return nil
		}
		return vv
	default:
		return nil
	}
}

type ContextStorage struct {
	storage  Storage
	identity string
}

func (s *ContextStorage) Get(key string) any {
	raw := s.getRawData()
	if v, ok := raw[key]; ok {
		return v
	}
	return nil
}

func (s *ContextStorage) Set(key string, value string) {
	raw := s.getRawData()
	raw[key] = value
	s.storage.Put(bucketExtensionStorage, s.identity, raw)
}

func (s *ContextStorage) Remove(key string) {
	raw := s.getRawData()
	delete(raw, key)
	s.storage.Put(bucketExtensionStorage, s.identity, raw)
}

func (s *ContextStorage) Keys() []string {
	raw := s.getRawData()
	keys := make([]string, 0)
	for k := range raw {
		keys = append(keys, k)
	}
	return keys
}

func (s *ContextStorage) Clear() {
	s.storage.Delete(bucketExtensionStorage, s.identity)
}

func (s *ContextStorage) getRawData() map[string]string {
	var data map[string]string
	s.storage.Get(bucketExtensionStorage, s.identity, &data)
	if data == nil {
		data = make(map[string]string)
	}
	return data
}
