import 'dart:async';
import 'dart:convert';

import 'package:desktop_drop/desktop_drop.dart';
import 'package:desktop_multi_window/desktop_multi_window.dart' as multi_window;
import 'package:file_picker/file_picker.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart'
    show Clipboard, FilteringTextInputFormatter, TextInputAction, TextInputType, TextInputFormatter;
import 'package:flutter/widgets.dart' as flutter show Flexible, Row;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:path/path.dart' as path;
import 'package:shadcn_flutter/shadcn_flutter.dart';
import 'package:window_manager/window_manager.dart';

import '../../../../api/model/create_task.dart';
import '../../../../api/model/create_task_batch.dart';
import '../../../../api/model/downloader_config.dart';
import '../../../../api/model/options.dart' as api_options;
import '../../../../api/model/request.dart';
import '../../../../core/capabilities/app_capabilities.dart';
import '../../../../core/utils/breakpoints.dart';
import '../../../../core/utils/text_wrap.dart';
import '../../../../core/window/app_window_chrome.dart';
import '../../../../core/window/app_window_payload.dart';
import '../../../../core/capabilities/app_navigation_capability.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_choice_segmented_control.dart';
import '../../../../shared/widgets/app_http_headers_editor.dart';
import '../../../../shared/widgets/app_form_row.dart';
import '../../../../shared/widgets/app_form_pair.dart';
import '../../../../shared/widgets/app_number_input.dart';
import '../../../../shared/services/download_directory_picker.dart';
import '../../../../shared/widgets/app_path_picker_field.dart';
import '../../../../shared/widgets/recent_download_directories_dropdown.dart';
import '../../../../shared/widgets/app_text_field.dart';
import '../../../../shared/widgets/app_tooltip.dart';
import '../../../../shared/widgets/app_toast.dart';
import '../../../../l10n/l10n.dart';
import '../../../../util/util.dart';
import '../../application/pending_create_task.dart';
import '../../application/pending_download.dart';
import '../../application/task_list_navigation.dart';
import '../widgets/history_search_field.dart';
import '../widgets/create_task_action_buttons.dart';
import '../widgets/create_task_advanced_toggle.dart';
import '../widgets/resolve_download_dialog.dart';
import '../../../../shared/widgets/app_dialog.dart';

class CreateTaskWindowPage extends ConsumerStatefulWidget {
  const CreateTaskWindowPage({
    super.key,
    this.windowController,
    this.initialTask,
    this.browserPanel,
    this.onClose,
    this.modal = false,
  });

  final multi_window.WindowController? windowController;
  final CreateTask? initialTask;
  final BrowserPanel? browserPanel;
  final ValueChanged<bool>? onClose;
  final bool modal;

  @override
  ConsumerState<CreateTaskWindowPage> createState() => _CreateTaskWindowPageState();
}

class _CreateTaskWindowPageState extends ConsumerState<CreateTaskWindowPage> {
  final _urlController = TextEditingController();
  final _renameController = TextEditingController();
  final _connectionsController = TextEditingController(text: '16');
  final _directoryController = TextEditingController();
  final _proxyServerController = TextEditingController();
  final _proxyPortController = TextEditingController();
  final _proxyUsernameController = TextEditingController();
  final _proxyPasswordController = TextEditingController();
  final _httpHeadersController = AppHttpHeadersController(defaultNames: const ['User-Agent', 'Cookie', 'Referer']);
  final _trackersController = TextEditingController();
  final _archivePasswordController = TextEditingController();
  final _checksumHashController = TextEditingController();
  final _formScrollController = ScrollController();

  String _httpMethod = 'GET';
  String _httpBody = '';
  String? _initialRawUrl;
  int _initialSize = 0;
  Map<String, String>? _initialLabels;
  RequestProxyMode _proxyMode = RequestProxyMode.follow;
  String _proxyScheme = 'http';
  String _checksumAlgorithm = 'md5';
  bool _skipVerifyCert = false;
  bool? _autoTorrent;
  bool? _deleteTorrentAfterDownload;
  bool? _autoExtract;
  bool _deleteAfterExtract = false;
  String _ftpTls = _ftpTlsNone;
  bool _allLinksFtp = false;
  bool _hasPlainFtpLink = false;
  List<DownloadCategory> _downloadCategories = const [];
  List<String> _recentDownloadDirectories = const [];

  bool _showAdvanced = false;
  int _advancedScrollRequest = 0;
  bool _directDownload = false;
  int _protocolTab = 0;
  bool _creating = false;
  final Map<String, int> _completedSubmissionCounts = {};
  int _createSession = 0;
  bool _draggingTorrent = false;
  bool _asDefaultPath = false;
  String _configuredDownloadDirectory = '';

  /// Index into `_downloadCategories` as filtered by `_loadDefaults`
  /// (`!isDeleted`), not into the raw config list; null when the directory
  /// falls outside every category. Cached, so it can lag the field while the
  /// debounce is pending — `onShortcutSelected` reads exactly this value.
  int? _activeCategoryIndex;
  Timer? _categoryHighlightTimer;

  /// Whether the user picked a directory in this dialog. The backend routes a
  /// task to its category directory only when this stays false, so the flag is
  /// tracked on its own instead of comparing the field with the default dir.
  bool _directoryManuallySet = false;

  /// Guards the controller listener while the page fills the field itself.
  bool _programmaticDirectoryWrite = false;

  /// The text of the directory field the page knows about. The controller also
  /// reports selection changes, e.g. when the caret moves, so the listener
  /// compares the text to tell a user edit from a caret move.
  String _lastDirectoryText = '';

  BrowserPanel? _browserPanel;
  late final AppNavigationService _navigation;

  Future<void> _closeBrowserPanel() async {
    final panel = _browserPanel;
    _browserPanel = null;
    if (panel?.events == true) {
      try {
        await _navigation.sendPanelEvent(panel!.requestId, 'closed');
      } catch (error) {
        debugPrint('Could not close browser panel: $error');
      }
    }
  }

  String _fileDataUri = '';
  bool _programmaticUrlChange = false;
  String _lastUrlText = '';

  @override
  void initState() {
    super.initState();
    _browserPanel = widget.browserPanel;
    _navigation = ref.read(appCapabilitiesProvider).navigation;
    _urlController.addListener(_handleUrlChanged);
    _directoryController.addListener(_handleDirectoryChanged);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final pending = ref.read(pendingCreateTaskProvider);
      final task = widget.initialTask ?? pending?.task;
      if (widget.initialTask == null) _browserPanel = pending?.panel;
      _applyInitialTask(task);
      if (widget.initialTask == null) {
        ref.read(pendingCreateTaskProvider.notifier).clear();
      }
      if (widget.windowController == null) {
        // Navigating to /create again reuses this page, so consume subsequent
        // browser/share requests as well as the initial pending task.
        ref.listenManual(pendingCreateTaskProvider, (_, next) {
          if (next == null) return;
          ref.read(pendingCreateTaskProvider.notifier).clear();
          unawaited(_closeBrowserPanel());
          _browserPanel = next.panel;
          _applyInitialTask(next.task);
        });
      }
      if (task == null || _urlController.text.trim().isEmpty) {
        unawaited(_loadClipboardUrl());
      }
    });
    unawaited(_loadDefaults());
  }

  @override
  void dispose() {
    unawaited(_closeBrowserPanel());
    _urlController.removeListener(_handleUrlChanged);
    _urlController.dispose();
    _directoryController.removeListener(_handleDirectoryChanged);
    _categoryHighlightTimer?.cancel();
    _categoryHighlightTimer = null;
    _renameController.dispose();
    _directoryController.dispose();
    _connectionsController.dispose();
    _proxyServerController.dispose();
    _proxyPortController.dispose();
    _proxyUsernameController.dispose();
    _proxyPasswordController.dispose();
    _httpHeadersController.dispose();
    _trackersController.dispose();
    _archivePasswordController.dispose();
    _checksumHashController.dispose();
    _formScrollController.dispose();
    super.dispose();
  }

  void _toggleAdvanced() {
    final expanding = !_showAdvanced;
    final request = ++_advancedScrollRequest;
    setState(() => _showAdvanced = expanding);
    if (expanding) {
      unawaited(_scrollForAdvancedOptions(request));
    } else if (_formScrollController.hasClients) {
      final position = _formScrollController.position;
      position.jumpTo(position.pixels);
    }
  }

  Future<void> _scrollForAdvancedOptions(int request) async {
    await Future<void>.delayed(_advancedScrollDelay);
    for (var attempt = 0; attempt < _advancedScrollExtentChecks; attempt++) {
      await WidgetsBinding.instance.endOfFrame;
      if (!mounted || !_showAdvanced || request != _advancedScrollRequest || !_formScrollController.hasClients) {
        return;
      }
      final position = _formScrollController.position;
      final target = (position.pixels + _advancedScrollDistance).clamp(
        position.minScrollExtent,
        position.maxScrollExtent,
      );
      if (target - position.pixels >= 1) {
        try {
          await _formScrollController.animateTo(target, duration: _advancedScrollDuration, curve: Curves.easeOutCubic);
        } catch (_) {
          // The window or scroll position can be disposed while the animation is running.
        }
        return;
      }
      if (attempt + 1 < _advancedScrollExtentChecks) {
        await Future<void>.delayed(_advancedScrollExtentRetryDelay);
      }
    }
  }

  void _handleUrlChanged() {
    final urlText = _urlController.text;
    if (urlText != _lastUrlText) {
      _initialSize = 0;
      _lastUrlText = urlText;
      _renameController.clear();
      if (!_programmaticUrlChange && _fileDataUri.isNotEmpty) {
        _fileDataUri = '';
      }
      if (_inputUrls().length > 1) {
        _checksumHashController.clear();
        _checksumAlgorithm = 'md5';
      }
    }
    _recognizeMagnetUri(urlText.trim());
    _refreshFtpLinks();
  }

  /// Shows the FTP options (the 32-connection limit and the TLS select) only
  /// while the input contains FTP links.
  void _refreshFtpLinks() {
    final links = Util.textToLines(_urlController.text).map((line) => line.trim()).where((line) => line.isNotEmpty);
    final allFtp = links.isNotEmpty && links.every((link) => _parseProtocol(link) == _TaskProtocol.ftp);
    final hasPlainFtp = links.any(_isPlainFtpUrl);
    if (allFtp == _allLinksFtp && hasPlainFtp == _hasPlainFtpLink) return;
    if (!mounted) {
      _allLinksFtp = allFtp;
      _hasPlainFtpLink = hasPlainFtp;
      return;
    }
    setState(() {
      _allLinksFtp = allFtp;
      _hasPlainFtpLink = hasPlainFtp;
    });
  }

  void _applyInitialTask(CreateTask? task) {
    if (task == null || !mounted) return;
    final req = task.req;
    final opts = task.opts ?? api_options.Options();
    _createSession++;
    _completedSubmissionCounts.clear();
    setState(() {
      _initialSize = 0;
      _checksumAlgorithm = 'md5';
      _checksumHashController.clear();
      if (req?.url.isNotEmpty == true) {
        _fileDataUri = '';
        _renameController.clear();
        _httpMethod = 'GET';
        _httpBody = '';
        _replaceHttpHeaders(const {'User-Agent': '', 'Cookie': '', 'Referer': ''});
        _trackersController.clear();
        _ftpTls = _ftpTlsNone;
        _protocolTab = 0;
        _urlController.text = req!.url;
        _initialRawUrl = req.rawUrl;
        _initialLabels = req.labels == null ? null : Map<String, String>.of(req.labels!);
        _applyInitialProxy(req.proxy);
        _skipVerifyCert = req.skipVerifyCert;
        switch (_parseProtocol(req.url)) {
          case _TaskProtocol.http:
            if (req.extra is Map) {
              final extra = ReqExtraHttp.fromJson(Map<String, dynamic>.from(req.extra! as Map));
              _httpMethod = extra.method;
              _httpBody = extra.body;
              if (extra.header.isNotEmpty) {
                _replaceHttpHeaders(extra.header);
              }
            }
            break;
          case _TaskProtocol.bt:
            _protocolTab = 1;
            if (req.extra is Map) {
              final extra = ReqExtraBt.fromJson(Map<String, dynamic>.from(req.extra! as Map));
              _trackersController.text = extra.trackers.join('\n');
            }
            break;
          case _TaskProtocol.ftp:
            if (req.extra is Map) {
              final tls = ReqExtraFtp.fromJson(Map<String, dynamic>.from(req.extra! as Map)).tls;
              if (_ftpTlsModes.contains(tls)) {
                _ftpTls = tls;
              }
            }
            break;
          case _TaskProtocol.ed2k:
          case null:
            break;
        }
      }
      // Filling the field is not a manual choice, the caller decides whether
      // the task keeps its directory.
      _directoryManuallySet = opts.skipAutoCategorize;
      _asDefaultPath = opts.skipAutoCategorize && opts.asDefaultPath;
      _programmaticDirectoryWrite = true;
      // A task without a directory uses the configured one, the field must
      // not keep the directory of the previous task.
      _directoryController.text = opts.path.isNotEmpty ? opts.path : _configuredDownloadDirectory;
      _programmaticDirectoryWrite = false;
      _initialSize = opts.size;
      if (opts.extra is Map) {
        final extra = api_options.OptsExtraHttp.fromJson(Map<String, dynamic>.from(opts.extra! as Map));
        if (extra.connections > 0) {
          _connectionsController.text = extra.connections.toString();
        }
        _autoTorrent = extra.autoTorrent;
        _deleteTorrentAfterDownload = extra.deleteTorrentAfterDownload;
        _autoExtract = extra.autoExtract;
        _archivePasswordController.text = extra.archivePassword;
        _deleteAfterExtract = extra.deleteAfterExtract;
        if (extra.checksum != null) {
          if (extra.checksum!.algorithm.isNotEmpty) {
            _checksumAlgorithm = extra.checksum!.algorithm;
          }
          _checksumHashController.text = extra.checksum!.expected;
        }
      }
    });
    _applyCategoryHighlightNow();
  }

  void _applyInitialProxy(RequestProxy? proxy) {
    _proxyMode = proxy?.mode ?? RequestProxyMode.follow;
    const supportedSchemes = {'http', 'https', 'socks5'};
    _proxyScheme = supportedSchemes.contains(proxy?.scheme) ? proxy!.scheme : 'http';
    _proxyUsernameController.text = proxy?.usr ?? '';
    _proxyPasswordController.text = proxy?.pwd ?? '';

    final host = proxy?.host.trim() ?? '';
    if (host.isEmpty) {
      _proxyServerController.clear();
      _proxyPortController.clear();
      return;
    }
    final parsed = Uri.tryParse('$_proxyScheme://$host');
    if (parsed != null && parsed.host.isNotEmpty) {
      _proxyServerController.text = parsed.host;
      _proxyPortController.text = parsed.hasPort ? parsed.port.toString() : '';
      return;
    }
    _proxyServerController.text = host;
    _proxyPortController.clear();
  }

  void _replaceHttpHeaders(Map<String, String> headers) {
    _httpHeadersController.replace(headers);
  }

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, constraints) => _buildPanel(context, stacked: constraints.maxWidth < Breakpoints.mobile),
  );

  Widget _buildPanel(BuildContext context, {required bool stacked}) {
    final palette = AppPalette.of(context);

    final page = Scaffold(
      backgroundColor: palette.sideBg,
      child: Padding(
        key: const ValueKey('create-task-safe-content'),
        padding: EdgeInsets.only(
          top: widget.modal
              ? 0
              : AppWindowChrome.reservesHeaderInset
              ? AppDesignTokens.windowHeaderHeight
              : MediaQuery.paddingOf(context).top,
        ),
        child: Column(
          children: [
            Container(
              height: 44,
              padding: const EdgeInsets.symmetric(horizontal: 24),
              child: Row(
                children: [
                  Text(
                    context.l10n.create,
                    style: TextStyle(color: palette.textPrimary, fontSize: 18, fontWeight: FontWeight.w700),
                  ),
                ],
              ),
            ),
            Expanded(
              child: SingleChildScrollView(
                key: const ValueKey('create-task-form-scroll'),
                controller: _formScrollController,
                padding: const EdgeInsets.fromLTRB(24, 8, 24, 20),
                child: Column(
                  children: [
                    AppFormRow(
                      direction: stacked ? Axis.vertical : Axis.horizontal,
                      label: context.l10n.downloadLink,
                      child: DropTarget(
                        enable: !_creating,
                        onDragEntered: (_) => _setDraggingTorrent(true),
                        onDragExited: (_) => _setDraggingTorrent(false),
                        onDragDone: (details) {
                          _setDraggingTorrent(false);
                          unawaited(_handleDroppedTorrent(details));
                        },
                        child: AnimatedContainer(
                          duration: const Duration(milliseconds: 120),
                          decoration: BoxDecoration(
                            borderRadius: BorderRadius.circular(AppDesignTokens.controlRadius),
                            border: _draggingTorrent ? Border.all(color: palette.brand, width: 2) : null,
                            color: _draggingTorrent ? palette.filterActiveBg : null,
                          ),
                          child: Stack(
                            children: [
                              SizedBox(
                                height: 120,
                                child: AppTextField(
                                  key: const ValueKey('create-task-url-input'),
                                  controller: _urlController,
                                  hintText: context.l10n.pasteDownloadLinks,
                                  keyboardType: TextInputType.multiline,
                                  textInputAction: TextInputAction.newline,
                                  maxLines: null,
                                  minLines: null,
                                  expands: true,
                                  textAlignVertical: TextAlignVertical.top,
                                  filled: true,
                                  border: Border.all(
                                    color: _draggingTorrent ? palette.brand : palette.border,
                                    width: _draggingTorrent ? 0 : 1,
                                  ),
                                  borderRadius: BorderRadius.circular(4),
                                ),
                              ),
                              Positioned(
                                right: 8,
                                bottom: 8,
                                child: Row(
                                  mainAxisSize: MainAxisSize.min,
                                  children: [
                                    _MiniInputAction(icon: Icons.folder_open_outlined, onPressed: _pickTorrentFile),
                                    const SizedBox(width: 6),
                                    _MiniInputAction(icon: Icons.history, onPressed: _showCreateHistory),
                                  ],
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ),
                    const SizedBox(height: 16),
                    AppFormRow(
                      direction: stacked ? Axis.vertical : Axis.horizontal,
                      label: context.l10n.rename,
                      child: _WindowTextField(
                        key: const ValueKey('create-task-rename-input'),
                        controller: _renameController,
                        hintText: context.l10n.keepOriginalName,
                      ),
                    ),
                    const SizedBox(height: 16),
                    AppFormRow(
                      direction: stacked ? Axis.vertical : Axis.horizontal,
                      label: context.l10n.connections,
                      child: AppNumberInput(
                        fieldKey: const ValueKey('create-task-connections-input'),
                        controller: _connectionsController,
                        min: 1,
                        max: _allLinksFtp ? _ftpMaxConnections : 256,
                        hintText: context.l10n.enterCount,
                      ),
                    ),
                    if (_hasPlainFtpLink) ...[
                      const SizedBox(height: 16),
                      AppFormRow(
                        direction: stacked ? Axis.vertical : Axis.horizontal,
                        label: context.l10n.ftpTls,
                        child: _FtpTlsSelect(
                          key: const ValueKey('create-task-ftp-tls'),
                          value: _ftpTls,
                          onChanged: (value) => setState(() => _ftpTls = value),
                        ),
                      ),
                    ],
                    const SizedBox(height: 16),
                    AppFormRow(
                      direction: stacked ? Axis.vertical : Axis.horizontal,
                      label: context.l10n.directory,
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            key: const ValueKey('create-task-directory-component'),
                            children: [
                              Expanded(
                                child: AppPathPickerField.downloadDirectory(
                                  fieldKey: const ValueKey('create-task-directory-input'),
                                  pickerKey: const ValueKey('create-task-directory-picker'),
                                  controller: _directoryController,
                                  hintText: context.l10n.chooseDownloadDirectory,
                                  onChanged: (_) {
                                    if (_asDefaultPath) {
                                      setState(() => _asDefaultPath = false);
                                    }
                                  },
                                  onDirectoryPicked: _applyPickedDirectory,
                                ),
                              ),
                              const SizedBox(width: 6),
                              RecentDownloadDirectoriesDropdown(
                                key: const ValueKey('create-task-recent-directories'),
                                buttonKey: const ValueKey('create-task-recent-directories-button'),
                                browseKey: const ValueKey('create-task-recent-directories-browse'),
                                itemKeyPrefix: 'create-task-recent-directory',
                                directories: _recentDownloadDirectories,
                                onSelected: _selectRecentDirectory,
                                onBrowse: _pickDirectoryFromRecentMenu,
                              ),
                            ],
                          ),
                          const SizedBox(height: 8),
                          _DirectoryOptions(
                            key: const ValueKey('create-task-directory-options-row'),
                            stacked: stacked,
                            asDefaultPath: _asDefaultPath,
                            canSetAsDefaultPath: _directoryManuallySet,
                            activeIndex: _activeCategoryIndex,
                            onAsDefaultPathChanged: (value) => setState(() => _asDefaultPath = value),
                            shortcuts: [
                              for (final entry in _downloadCategories.indexed)
                                _DirectoryShortcut(
                                  index: entry.$1,
                                  label: _categoryDisplayName(context, entry.$2),
                                  path: _renderPathPlaceholders(entry.$2.path),
                                ),
                            ],
                            onShortcutSelected: (shortcut) {
                              // Tapping the active shortcut again clears the selection and
                              // restores the saved default directory. Either tap is an
                              // explicit directory choice, so the task skips auto classify.
                              final turnOn = _activeCategoryIndex != shortcut.index;
                              setState(() {
                                _directoryManuallySet = true;
                                _asDefaultPath = false;
                              });
                              _directoryController.text = turnOn ? shortcut.path : _configuredDownloadDirectory;
                              _applyCategoryHighlightNow();
                            },
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(height: 8),
                    AppFormRow(
                      direction: stacked ? Axis.vertical : Axis.horizontal,
                      label: context.l10n.directDownload,
                      child: _DirectDownloadToggle(
                        value: _directDownload,
                        onChanged: (value) => setState(() => _directDownload = value),
                      ),
                    ),
                    const SizedBox(height: 20),
                    Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: CreateTaskAdvancedToggle(
                        key: const ValueKey('create-task-advanced-toggle'),
                        expanded: _showAdvanced,
                        onPressed: _toggleAdvanced,
                      ),
                    ),
                    AnimatedCrossFade(
                      key: const ValueKey('create-task-advanced-section'),
                      duration: _advancedExpandDuration,
                      firstCurve: Curves.easeOutCubic,
                      secondCurve: Curves.easeInCubic,
                      sizeCurve: Curves.easeOutCubic,
                      crossFadeState: _showAdvanced ? CrossFadeState.showFirst : CrossFadeState.showSecond,
                      firstChild: Padding(
                        key: const ValueKey('create-task-advanced-content'),
                        padding: const EdgeInsets.only(top: 18, bottom: 4),
                        child: Column(
                          children: [
                            AppFormRow(
                              direction: stacked ? Axis.vertical : Axis.horizontal,
                              label: context.l10n.proxy,
                              child: AppChoiceSegmentedControl<RequestProxyMode>(
                                key: const ValueKey('create-task-proxy-mode'),
                                showIcons: !stacked,
                                value: _proxyMode,
                                buttonKeyPrefix: 'create-task-proxy-mode',
                                alignment: WrapAlignment.start,
                                options: [
                                  AppChoiceOption(
                                    value: RequestProxyMode.follow,
                                    key: 'follow',
                                    label: context.l10n.followSettings,
                                    icon: Icons.settings_suggest_outlined,
                                  ),
                                  AppChoiceOption(
                                    value: RequestProxyMode.none,
                                    key: 'none',
                                    label: context.l10n.noProxy,
                                    icon: Icons.block_outlined,
                                  ),
                                  AppChoiceOption(
                                    value: RequestProxyMode.custom,
                                    key: 'custom',
                                    label: context.l10n.customProxy,
                                    icon: Icons.tune_outlined,
                                  ),
                                ],
                                onChanged: (value) => setState(() => _proxyMode = value),
                              ),
                            ),
                            if (_proxyMode == RequestProxyMode.custom) ...[
                              const SizedBox(height: 12),
                              AppFormRow(
                                direction: stacked ? Axis.vertical : Axis.horizontal,
                                label: context.l10n.proxyProtocol,
                                child: AppChoiceSegmentedControl<String>(
                                  key: const ValueKey('create-task-proxy-scheme'),
                                  showIcons: !stacked,
                                  value: _proxyScheme,
                                  buttonKeyPrefix: 'create-task-proxy-scheme',
                                  alignment: WrapAlignment.start,
                                  options: const [
                                    AppChoiceOption(value: 'http', label: 'HTTP', icon: Icons.http_outlined),
                                    AppChoiceOption(value: 'https', label: 'HTTPS', icon: Icons.https_outlined),
                                    AppChoiceOption(value: 'socks5', label: 'SOCKS5', icon: Icons.security_outlined),
                                  ],
                                  onChanged: (value) => setState(() => _proxyScheme = value),
                                ),
                              ),
                              const SizedBox(height: 12),
                              AppFormPair(
                                direction: stacked ? Axis.vertical : Axis.horizontal,
                                firstLabel: context.l10n.server,
                                secondLabel: context.l10n.port,
                                firstFlex: 618,
                                secondFlex: 382,
                                first: _WindowTextField(
                                  key: const ValueKey('create-task-proxy-server'),
                                  controller: _proxyServerController,
                                  hintText: context.l10n.server,
                                ),
                                second: _WindowTextField(
                                  key: const ValueKey('create-task-proxy-port'),
                                  controller: _proxyPortController,
                                  hintText: context.l10n.port,
                                  keyboardType: TextInputType.number,
                                  inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                                ),
                              ),
                              const SizedBox(height: 12),
                              AppFormPair(
                                direction: stacked ? Axis.vertical : Axis.horizontal,
                                firstLabel: context.l10n.username,
                                secondLabel: context.l10n.password,
                                first: _WindowTextField(
                                  key: const ValueKey('create-task-proxy-username'),
                                  controller: _proxyUsernameController,
                                  hintText: context.l10n.username,
                                ),
                                second: _WindowTextField(
                                  key: const ValueKey('create-task-proxy-password'),
                                  controller: _proxyPasswordController,
                                  hintText: context.l10n.password,
                                  obscureText: true,
                                ),
                              ),
                            ],
                            const SizedBox(height: 18),
                            if (!stacked) Container(height: 1, color: palette.border),
                            const SizedBox(height: 16),
                            Align(
                              alignment: Alignment.centerLeft,
                              child: Container(
                                padding: const EdgeInsets.all(3),
                                decoration: BoxDecoration(
                                  color: palette.surfaceSoft,
                                  borderRadius: BorderRadius.circular(999),
                                  border: Border.all(color: palette.border),
                                ),
                                child: Row(
                                  mainAxisSize: MainAxisSize.min,
                                  children: [
                                    _SegmentButton(
                                      label: 'HTTP',
                                      active: _protocolTab == 0,
                                      onTap: () => setState(() => _protocolTab = 0),
                                    ),
                                    _SegmentButton(
                                      label: 'BitTorrent',
                                      active: _protocolTab == 1,
                                      onTap: () => setState(() => _protocolTab = 1),
                                    ),
                                  ],
                                ),
                              ),
                            ),
                            const SizedBox(height: 16),
                            if (_protocolTab == 0) ...[
                              AppHttpHeadersEditor(
                                controller: _httpHeadersController,
                                stacked: stacked,
                                label: context.l10n.httpHeader,
                                keyPrefix: 'create-task-http-header',
                              ),
                              const SizedBox(height: 14),
                              AppFormRow(
                                direction: stacked ? Axis.vertical : Axis.horizontal,
                                label: context.l10n.skipVerifyCert,
                                child: _OptionSwitch(
                                  key: const ValueKey('create-task-skip-verify-cert'),
                                  value: _skipVerifyCert,
                                  onChanged: (value) => setState(() => _skipVerifyCert = value),
                                ),
                              ),
                              const SizedBox(height: 14),
                              AppFormRow(
                                direction: stacked ? Axis.vertical : Axis.horizontal,
                                label: context.l10n.autoTorrentEnable,
                                child: _OptionSwitch(
                                  key: const ValueKey('create-task-auto-torrent'),
                                  value: _autoTorrent ?? false,
                                  onChanged: (value) => setState(() => _autoTorrent = value),
                                ),
                              ),
                              if (_autoTorrent == true) ...[
                                const SizedBox(height: 12),
                                AppFormRow(
                                  direction: stacked ? Axis.vertical : Axis.horizontal,
                                  label: context.l10n.autoTorrentDeleteAfterDownload,
                                  child: _OptionSwitch(
                                    key: const ValueKey('create-task-delete-torrent'),
                                    value: _deleteTorrentAfterDownload ?? false,
                                    onChanged: (value) => setState(() => _deleteTorrentAfterDownload = value),
                                  ),
                                ),
                              ],
                              const SizedBox(height: 14),
                              AppFormRow(
                                direction: stacked ? Axis.vertical : Axis.horizontal,
                                label: context.l10n.autoExtract,
                                child: _OptionSwitch(
                                  key: const ValueKey('create-task-auto-extract'),
                                  value: _autoExtract ?? false,
                                  onChanged: (value) => setState(() => _autoExtract = value),
                                ),
                              ),
                              if (_autoExtract == true) ...[
                                const SizedBox(height: 12),
                                AppFormRow(
                                  direction: stacked ? Axis.vertical : Axis.horizontal,
                                  label: context.l10n.archivePassword,
                                  child: _WindowTextField(
                                    key: const ValueKey('create-task-archive-password'),
                                    controller: _archivePasswordController,
                                    hintText: context.l10n.archivePasswordHint,
                                    obscureText: true,
                                  ),
                                ),
                                const SizedBox(height: 12),
                                AppFormRow(
                                  direction: stacked ? Axis.vertical : Axis.horizontal,
                                  label: context.l10n.deleteAfterExtract,
                                  child: _OptionSwitch(
                                    key: const ValueKey('create-task-delete-after-extract'),
                                    value: _deleteAfterExtract,
                                    onChanged: (value) => setState(() => _deleteAfterExtract = value),
                                  ),
                                ),
                              ],
                              // Checksum verification is HTTP only.
                              if (_inputUrls().length <= 1 && !_allLinksFtp) ...[
                                const SizedBox(height: 14),
                                AppFormPair(
                                  direction: stacked ? Axis.vertical : Axis.horizontal,
                                  firstLabel: context.l10n.checksumAlgorithm,
                                  secondLabel: context.l10n.checksumHash,
                                  firstFlex: 382,
                                  secondFlex: 618,
                                  first: AppChoiceSegmentedControl<String>(
                                    key: const ValueKey('create-task-checksum-algorithm'),
                                    showIcons: false,
                                    value: _checksumAlgorithm,
                                    buttonKeyPrefix: 'create-task-checksum-algorithm',
                                    alignment: WrapAlignment.start,
                                    options: const [
                                      AppChoiceOption(value: 'md5', label: 'MD5', icon: Icons.tag),
                                      AppChoiceOption(value: 'sha1', label: 'SHA-1', icon: Icons.tag),
                                      AppChoiceOption(value: 'sha256', label: 'SHA-256', icon: Icons.tag),
                                    ],
                                    onChanged: (value) => setState(() => _checksumAlgorithm = value),
                                  ),
                                  second: _WindowTextField(
                                    key: const ValueKey('create-task-checksum-expected'),
                                    controller: _checksumHashController,
                                    hintText: context.l10n.checksumExpectedHint,
                                  ),
                                ),
                              ],
                            ] else ...[
                              AppFormRow(
                                direction: stacked ? Axis.vertical : Axis.horizontal,
                                label: context.l10n.trackers,
                                child: SizedBox(
                                  height: 96,
                                  child: AppTextField(
                                    controller: _trackersController,
                                    hintText: context.l10n.oneTrackerPerLine,
                                    keyboardType: TextInputType.multiline,
                                    textInputAction: TextInputAction.newline,
                                    maxLines: null,
                                    minLines: null,
                                    expands: true,
                                    textAlignVertical: TextAlignVertical.top,
                                    filled: true,
                                    border: Border.all(color: palette.border),
                                    borderRadius: BorderRadius.circular(4),
                                  ),
                                ),
                              ),
                            ],
                          ],
                        ),
                      ),
                      secondChild: const SizedBox.shrink(),
                    ),
                  ],
                ),
              ),
            ),
            // The footer stays outside the form scroll, so the actions are
            // always on screen; the form above it is what scrolls.
            SafeArea(
              key: const ValueKey('create-task-actions'),
              top: false,
              child: Container(
                padding: const EdgeInsets.fromLTRB(24, 12, 24, 20),
                decoration: BoxDecoration(
                  border: stacked ? null : Border(top: BorderSide(color: palette.border)),
                ),
                child: Align(
                  alignment: AlignmentDirectional.centerEnd,
                  heightFactor: 1,
                  child: CreateTaskActionButtons(
                    submitting: _creating,
                    onCancel: _closeWindow,
                    onSubmit: _confirm,
                    cancelLabel: context.l10n.cancel,
                    submitLabel: context.l10n.confirm,
                    cancelButtonKey: const ValueKey('create-task-cancel-button'),
                    submitButtonKey: const ValueKey('create-task-confirm-button'),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );

    return page;
  }

  Future<void> _closeWindow() async {
    final session = _createSession;
    if (_browserPanel?.events == true) await _closeBrowserPanel();
    if (!mounted || _createSession != session) return;
    if (widget.onClose != null) {
      widget.onClose!(false);
      return;
    }
    if (widget.windowController == null && mounted) {
      context.go('/');
      return;
    }
    await windowManager.close();
  }

  /// The "save as default download directory" checkbox changes a setting, not
  /// part of the task being submitted, so it is committed when the form is
  /// submitted. Writing it after the tasks were created dropped it without a
  /// word when the resolve dialog was cancelled or the creation failed.
  Future<void> _saveDefaultDirectory(int session) async {
    if (!_asDefaultPath || !_directoryManuallySet) return;
    final downloadDir = _directoryController.text.trim();
    if (downloadDir.isEmpty) return;
    try {
      final service = ref.read(gopeedServiceProvider);
      final config = await service.getConfig();
      if (!mounted || session != _createSession) return;
      config.downloadDir = downloadDir;
      await service.putConfig(config);
      if (!mounted || session != _createSession) return;
      setState(() => _configuredDownloadDirectory = downloadDir);
    } catch (error) {
      if (mounted && session == _createSession) _showToast(error.toString());
    }
  }

  Future<void> _finishCreation(int session) async {
    if (!mounted || session != _createSession) return;
    unawaited(_saveRecentDownloadDirectory());
    if (widget.onClose != null) {
      widget.onClose!(true);
      return;
    }
    if (widget.windowController != null) {
      // Navigation is best-effort after a successful submission. A navigation
      // failure must not leave a completed form available for resubmission.
      try {
        await ref.read(appCapabilitiesProvider).navigation.showDownloadingTasks();
      } catch (error) {
        debugPrint('Unable to select downloading tasks: $error');
      }
    } else {
      ref.read(taskListNavigationProvider.notifier).showDownloading();
    }
    if (!mounted || session != _createSession) return;
    await _closeWindow();
  }

  Future<void> _loadDefaults() async {
    try {
      final config = await ref.read(gopeedServiceProvider).getConfig();
      if (!mounted) return;
      setState(() {
        _configuredDownloadDirectory = config.downloadDir.trim();
        if (config.downloadDir.isNotEmpty &&
            (_directoryController.text.isEmpty || _directoryController.text == 'C:/Users/levi/Downloads')) {
          _programmaticDirectoryWrite = true;
          _directoryController.text = config.downloadDir;
          _programmaticDirectoryWrite = false;
        }
        if (_asDefaultPath && _sameDirectory(_directoryController.text, _configuredDownloadDirectory)) {
          _asDefaultPath = false;
        }
        final connections = config.protocolConfig.http.connections;
        if (connections > 0 && (_connectionsController.text.isEmpty || _connectionsController.text == '16')) {
          _connectionsController.text = connections.toString();
        }
        _directDownload = config.extra.defaultDirectDownload;
        _downloadCategories = config.categories.where((category) => !category.isDeleted).toList(growable: false);
        _recentDownloadDirectories = normalizeRecentDownloadDirectories(config.extra.recentDownloadDirectories);
      });
      _applyCategoryHighlightNow();
    } catch (_) {
      // Keep local defaults when the backend is not available yet.
    }
  }

  Future<void> _loadClipboardUrl() async {
    try {
      final data = await Clipboard.getData('text/plain');
      final value = data?.text?.trim() ?? '';
      if (!mounted || value.isEmpty || _urlController.text.trim().isNotEmpty) {
        return;
      }
      final protocol = _parseProtocol(value);
      if (protocol != null || _isBtHash(value)) {
        _setUrlText(_normalizeTaskUrl(value));
      }
    } catch (_) {
      // Clipboard access is best-effort and can be denied on some platforms.
    }
  }

  Future<void> _pickTorrentFile() async {
    final file = await FilePicker.pickFile(type: FileType.custom, allowedExtensions: const ['torrent']);
    if (file == null) return;

    await _applyTorrentFile(name: file.name, filePath: file.path, readBytes: file.readAsBytes);
  }

  Future<void> _handleDroppedTorrent(DropDoneDetails details) async {
    if (details.files.isEmpty) {
      return;
    }
    final file = details.files.first;
    try {
      await _applyTorrentFile(name: file.name, filePath: file.path, readBytes: () async => file.readAsBytes());
    } catch (error) {
      if (mounted) {
        _showToast(context.l10n.unableReadTorrent(error.toString()));
      }
    }
  }

  Future<void> _applyTorrentFile({
    required String name,
    String? filePath,
    List<int>? bytes,
    Future<List<int>> Function()? readBytes,
  }) async {
    if (!name.toLowerCase().endsWith('.torrent')) {
      _showToast(context.l10n.torrentOnly);
      return;
    }

    if (kIsWeb) {
      final fileBytes = bytes ?? await readBytes?.call();
      if (!mounted) return;
      if (fileBytes == null || fileBytes.isEmpty) {
        _showToast(context.l10n.torrentDataEmpty);
        return;
      }
      _setUrlText(name, fileDataUri: 'data:application/x-bittorrent;base64,${base64Encode(fileBytes)}');
      return;
    }

    if (filePath == null || filePath.isEmpty) {
      _showToast(context.l10n.torrentPathUnavailable);
      return;
    }
    _setUrlText(filePath);
  }

  Future<void> _confirm() async {
    if (_creating) {
      return;
    }
    final urls = _inputUrls();
    if (urls.isEmpty) {
      _showToast(context.l10n.downloadLinkValid);
      return;
    }
    final occurrences = <String, int>{};
    final pendingUrls = <String>[];
    for (final url in urls) {
      final occurrence = (occurrences[url] ?? 0) + 1;
      occurrences[url] = occurrence;
      if (occurrence > (_completedSubmissionCounts[url] ?? 0)) {
        pendingUrls.add(url);
      }
    }
    if (pendingUrls.isNotEmpty && !_validateAdvancedOptions()) {
      return;
    }
    final session = _createSession;

    setState(() {
      _creating = true;
      _draggingTorrent = false;
    });
    try {
      await _saveDefaultDirectory(session);
      if (!mounted || session != _createSession) return;
      unawaited(
        _saveCreateHistory(urls).catchError((Object error) {
          if (mounted && session == _createSession) _showToast(error.toString());
        }),
      );
      if (pendingUrls.isEmpty) {
        await _finishCreation(session);
        return;
      }
      final sources = [
        for (final entry in pendingUrls.indexed)
          PendingDownload(
            id: 'source-${entry.$1}',
            request: _buildRequest(entry.$2, protocolUrl: _protocolUrlFor(entry.$2)),
            options: _buildOptions(
              url: _protocolUrlFor(entry.$2),
              name: urls.length == 1 ? _renameController.text.trim() : '',
              omitChecksum: urls.length > 1,
            ),
          ),
      ];
      final service = ref.read(gopeedServiceProvider);
      if (_directDownload) {
        await service.createTaskBatch(
          CreateTaskBatch(
            reqs: [for (final source in sources) CreateTaskBatchItem(req: source.request, opts: source.options)],
          ),
        );
        await _finishCreation(session);
        return;
      }
      if (!mounted) return;
      final created = await showResolveDownloadsDialog(
        context,
        sources: sources,
        service: service,
        onBatchCreated: (sources) {
          if (!mounted || session != _createSession) return;
          for (final source in sources) {
            _completedSubmissionCounts.update(source.request.url, (count) => count + 1, ifAbsent: () => 1);
          }
        },
      );
      if (!mounted || session != _createSession || !created) return;
      await _finishCreation(session);
    } catch (error) {
      if (mounted && session == _createSession) _showToast(error.toString());
    } finally {
      if (mounted) setState(() => _creating = false);
    }
  }

  List<String> _inputUrls() {
    return Util.textToLines(
      _submitText().trim(),
    ).map((line) => _normalizeTaskUrl(line.trim())).where((line) => line.isNotEmpty).toList();
  }

  String _submitText() {
    return kIsWeb && _fileDataUri.isNotEmpty ? _fileDataUri : _urlController.text.trim();
  }

  String _protocolUrlFor(String url) {
    return kIsWeb && _fileDataUri.isNotEmpty ? _urlController.text.trim() : url;
  }

  Request _buildRequest(String url, {String? protocolUrl}) {
    final protocol = _parseProtocol(protocolUrl ?? url);
    Object? extra;
    final headers = _httpHeadersController.toMap(requireValue: true);
    switch (protocol) {
      case _TaskProtocol.http:
        if (headers.isNotEmpty || _httpMethod != 'GET' || _httpBody.isNotEmpty) {
          extra = ReqExtraHttp(method: _httpMethod, header: headers, body: _httpBody).toJson();
        }
        break;
      case _TaskProtocol.bt:
        final trackers = Util.textToLines(
          _trackersController.text,
        ).map((line) => line.trim()).where((line) => line.isNotEmpty).toList();
        if (trackers.isNotEmpty) {
          extra = ReqExtraBt(trackers: trackers).toJson();
        }
        break;
      case _TaskProtocol.ftp:
        // ftps:// and ftpes:// fix the TLS mode; only a plain ftp:// link carries one.
        if (_isPlainFtpUrl(protocolUrl ?? url) && _ftpTls != _ftpTlsNone) {
          extra = ReqExtraFtp(tls: _ftpTls).toJson();
        }
        break;
      case _TaskProtocol.ed2k:
      case null:
        break;
    }
    return Request(
      rawUrl: _initialRawUrl,
      url: url,
      extra: extra,
      labels: _initialLabels,
      proxy: _buildProxy(),
      skipVerifyCert: _skipVerifyCert,
    );
  }

  bool _validateAdvancedOptions() {
    if (_protocolTab == 0 && _inputUrls().length <= 1 && !_allLinksFtp) {
      final checksumExpected = _checksumHashController.text.trim();
      if (checksumExpected.isNotEmpty) {
        final expectedLen = switch (_checksumAlgorithm.toLowerCase()) {
          'md5' => 32,
          'sha1' || 'sha-1' => 40,
          'sha256' || 'sha-256' => 64,
          _ => 0,
        };
        if (expectedLen > 0 && checksumExpected.length != expectedLen) {
          _showToast(context.l10n.checksumInvalidLength(_checksumAlgorithm.toUpperCase(), expectedLen.toString()));
          return false;
        }
        if (!RegExp(r'^[0-9a-fA-F]+$').hasMatch(checksumExpected)) {
          _showToast(context.l10n.checksumInvalidHex);
          return false;
        }
      }
    }
    if (_proxyMode != RequestProxyMode.custom) {
      return true;
    }
    if (_proxyServerController.text.trim().isEmpty) {
      _showToast(context.l10n.serverRequired);
      return false;
    }
    final portText = _proxyPortController.text.trim();
    if (portText.isNotEmpty) {
      final port = int.tryParse(portText);
      if (port == null || port < 0 || port > 65535) {
        _showToast(context.l10n.portRangeError);
        return false;
      }
    }
    return true;
  }

  RequestProxy _buildProxy() {
    if (_proxyMode != RequestProxyMode.custom) {
      return RequestProxy(mode: _proxyMode);
    }
    var server = _proxyServerController.text.trim();
    final port = _proxyPortController.text.trim();
    if (server.contains(':') && !server.startsWith('[')) {
      server = '[$server]';
    }
    return RequestProxy(
      mode: RequestProxyMode.custom,
      scheme: _proxyScheme,
      host: port.isEmpty ? server : '$server:$port',
      usr: _proxyUsernameController.text.trim(),
      pwd: _proxyPasswordController.text,
    );
  }

  _TaskProtocol? _parseProtocol(String url) {
    final uppercaseUrl = url.trim().toUpperCase();
    if (uppercaseUrl.startsWith('HTTP:') || uppercaseUrl.startsWith('HTTPS:')) {
      return _TaskProtocol.http;
    }
    // Checked before BitTorrent, so ftp://host/file.torrent downloads the file over FTP.
    if (uppercaseUrl.startsWith('FTP:') || uppercaseUrl.startsWith('FTPS:') || uppercaseUrl.startsWith('FTPES:')) {
      return _TaskProtocol.ftp;
    }
    if (uppercaseUrl.startsWith('MAGNET:') || uppercaseUrl.endsWith('.TORRENT')) {
      return _TaskProtocol.bt;
    }
    if (uppercaseUrl.startsWith('ED2K:')) {
      return _TaskProtocol.ed2k;
    }
    return null;
  }

  /// Whether [url] is a plain `ftp://` link, the only FTP scheme whose TLS mode is chosen by the user.
  bool _isPlainFtpUrl(String url) => url.trim().toUpperCase().startsWith('FTP:');

  String _normalizeTaskUrl(String url) {
    if (_isBtHash(url)) {
      return 'magnet:?xt=urn:btih:$url';
    }
    return url;
  }

  void _recognizeMagnetUri(String text) {
    if (!_isBtHash(text)) {
      return;
    }
    final uri = _normalizeTaskUrl(text);
    if (_urlController.text == uri) {
      return;
    }
    _setUrlText(uri);
  }

  bool _isBtHash(String text) {
    return text.length == 40 && RegExp(r'^[0-9a-fA-F]+$').hasMatch(text);
  }

  /// Builds the task options for [url]. FTP links get the FTP options, with at
  /// most [_ftpMaxConnections] connections; the checksum is HTTP only.
  api_options.Options _buildOptions({
    required String url,
    String? name,
    List<int> selectFiles = const [],
    bool omitChecksum = false,
    bool? skipAutoCategorize,
  }) {
    final urls = _inputUrls();
    final connections = int.tryParse(_connectionsController.text.trim()) ?? 0;
    final Map<String, dynamic> extra;
    if (_parseProtocol(url) == _TaskProtocol.ftp) {
      extra = api_options.OptsExtraFtp(
        connections: connections.clamp(0, _ftpMaxConnections),
        autoTorrent: _autoTorrent,
        deleteTorrentAfterDownload: _deleteTorrentAfterDownload,
        autoExtract: _autoExtract,
        archivePassword: _archivePasswordController.text,
        deleteAfterExtract: _deleteAfterExtract,
      ).toJson();
    } else {
      final checksumExpected = _checksumHashController.text.trim();
      final checksum = (!omitChecksum && urls.length <= 1 && checksumExpected.isNotEmpty)
          ? api_options.ChecksumOption(algorithm: _checksumAlgorithm, expected: checksumExpected)
          : null;
      extra = api_options.OptsExtraHttp(
        connections: connections,
        autoTorrent: _autoTorrent,
        deleteTorrentAfterDownload: _deleteTorrentAfterDownload,
        autoExtract: _autoExtract,
        archivePassword: _archivePasswordController.text,
        deleteAfterExtract: _deleteAfterExtract,
        checksum: checksum,
      ).toJson();
    }
    return api_options.Options(
      size: urls.length == 1 && _parseProtocol(_protocolUrlFor(urls.first)) == _TaskProtocol.http ? _initialSize : 0,
      name: name ?? _renameController.text.trim(),
      path: _directoryController.text.trim(),
      asDefaultPath: _asDefaultPath,
      skipAutoCategorize: skipAutoCategorize ?? _directoryManuallySet,
      selectFiles: selectFiles,
      extra: extra,
    );
  }

  /// Selecting a recent directory or picking one is an explicit directory
  /// choice, so the task skips auto categorize and the field stays editable.
  void _applyPickedDirectory(String pickedDirectory) {
    final directory = pickedDirectory.trim();
    if (directory.isEmpty) return;
    if (_directoryController.text != directory) {
      _directoryController.text = directory;
    }
    setState(() {
      _directoryManuallySet = true;
      _asDefaultPath = !_sameDirectory(directory, _configuredDownloadDirectory);
    });
    _applyCategoryHighlightNow();
  }

  void _selectRecentDirectory(String directory) => _applyPickedDirectory(directory);

  Future<void> _pickDirectoryFromRecentMenu() async {
    final pickedDirectory = await DownloadDirectoryPicker.pick(context, currentPath: _directoryController.text.trim());
    if (!mounted || pickedDirectory == null || pickedDirectory.isEmpty) return;
    _applyPickedDirectory(pickedDirectory);
  }

  /// Records the directory the submitted task actually uses. Storage failures
  /// are ignored because the shortcut list is not part of the task.
  Future<void> _saveRecentDownloadDirectory() async {
    final directory = _directoryController.text.trim();
    if (directory.isEmpty) return;
    if (mounted) {
      setState(() {
        _recentDownloadDirectories = normalizeRecentDownloadDirectories([directory, ..._recentDownloadDirectories]);
      });
    }
    try {
      await ref.read(appStorageServiceProvider).saveRecentDownloadDirectory(directory);
    } catch (_) {
      // The shortcut list is not part of the task, so a storage failure must
      // not break the submission.
    }
  }

  bool _sameDirectory(String left, String right) {
    final normalizedLeft = left.trim();
    final normalizedRight = right.trim();
    if (normalizedLeft.isEmpty || normalizedRight.isEmpty) return false;
    return path.equals(path.normalize(normalizedLeft), path.normalize(normalizedRight));
  }

  /// Index of the category whose path matches [value], or null. Category paths
  /// are resolved through `_renderPathPlaceholders` before comparing, while
  /// [value] is taken verbatim, so a `%year%` pattern only matches once the
  /// directory field already holds the rendered path.
  int? _categoryIndexFor(String value) {
    final target = value.trim();
    if (target.isEmpty) return null;
    for (final entry in _downloadCategories.indexed) {
      if (_sameDirectory(_renderPathPlaceholders(entry.$2.path), target)) return entry.$1;
    }
    return null;
  }

  void _applyCategoryHighlight() {
    final next = _categoryIndexFor(_directoryController.text);
    if (next == _activeCategoryIndex) return;
    setState(() => _activeCategoryIndex = next);
  }

  /// Debounced variant for paths typed into the directory field, so the
  /// highlight does not flicker while the path is still incomplete.
  /// A text change the user typed is an explicit directory choice; one the
  /// page writes itself (initial fill, incoming task) is not. The controller
  /// also notifies on selection changes, e.g. when the caret moves, so only a
  /// changed text counts as a manual choice.
  void _handleDirectoryChanged() {
    final text = _directoryController.text;
    if (text == _lastDirectoryText) {
      return;
    }
    _lastDirectoryText = text;
    if (!_programmaticDirectoryWrite && !_directoryManuallySet) {
      setState(() => _directoryManuallySet = true);
    }
    _scheduleCategoryHighlight();
  }

  void _scheduleCategoryHighlight() {
    _categoryHighlightTimer?.cancel();
    _categoryHighlightTimer = Timer(_categoryHighlightDebounce, () {
      if (!mounted) return;
      _applyCategoryHighlight();
    });
  }

  /// Immediate variant for shortcut clicks and programmatic writes, which
  /// cancels a pending debounce instead of waiting for it.
  void _applyCategoryHighlightNow() {
    _categoryHighlightTimer?.cancel();
    _categoryHighlightTimer = null;
    if (!mounted) return;
    _applyCategoryHighlight();
  }

  Future<void> _showCreateHistory() async {
    List<String> histories;
    try {
      histories = List<String>.of(await ref.read(appStorageServiceProvider).getCreateHistory());
    } catch (_) {
      histories = const [];
    }
    if (!mounted) return;
    final filterController = TextEditingController();
    var filterQuery = '';
    final dialog = showAppDialog<void>(
      context: context,
      builder: (dialogContext) {
        return StatefulBuilder(
          builder: (dialogContext, setDialogState) {
            final palette = AppPalette.of(dialogContext);
            final screenSize = MediaQuery.sizeOf(dialogContext);
            final contentWidth = screenSize.width < 620 ? screenSize.width - 68 : 560.0;
            final normalizedQuery = filterQuery.trim().toLowerCase();
            final visibleHistories = normalizedQuery.isEmpty
                ? histories
                : histories.where((value) => value.toLowerCase().contains(normalizedQuery)).toList(growable: false);
            return AlertDialog(
              barrierColor: Colors.transparent,
              padding: const EdgeInsets.all(18),
              title: SizedBox(
                key: const ValueKey('create-history-title-bar'),
                width: contentWidth,
                child: Row(
                  children: [
                    Expanded(child: Text(dialogContext.l10n.historyLinks)),
                    AppTooltip(
                      message: dialogContext.l10n.clearHistory,
                      child: GhostButton(
                        key: const ValueKey('create-history-clear'),
                        density: ButtonDensity.icon,
                        onPressed: histories.isEmpty
                            ? null
                            : () async {
                                await ref.read(appStorageServiceProvider).clearCreateHistory();
                                if (!dialogContext.mounted) return;
                                filterController.clear();
                                setDialogState(() {
                                  histories = [];
                                  filterQuery = '';
                                });
                              },
                        child: const Icon(Icons.history_toggle_off_rounded, size: 17),
                      ),
                    ),
                    const SizedBox(width: 4),
                    AppTooltip(
                      message: dialogContext.l10n.close,
                      child: GhostButton(
                        key: const ValueKey('create-history-close'),
                        density: ButtonDensity.icon,
                        onPressed: () => closeOverlay(dialogContext),
                        child: const Icon(Icons.close_rounded, size: 18),
                      ),
                    ),
                  ],
                ),
              ),
              content: SizedBox(
                key: const ValueKey('create-history-content'),
                width: contentWidth,
                height: screenSize.height < 560 ? screenSize.height * 0.55 : 360,
                child: Column(
                  children: [
                    HistorySearchField(
                      controller: filterController,
                      onChanged: (value) => setDialogState(() => filterQuery = value),
                    ),
                    const SizedBox(height: 10),
                    Expanded(
                      child: visibleHistories.isEmpty
                          ? Center(
                              child: Text(
                                normalizedQuery.isEmpty
                                    ? dialogContext.l10n.noHistory
                                    : dialogContext.l10n.noHistoryFound,
                                style: TextStyle(color: palette.textMuted, fontSize: 13),
                              ),
                            )
                          : ListView.separated(
                              itemCount: visibleHistories.length,
                              separatorBuilder: (_, _) => Container(height: 1, color: palette.border),
                              itemBuilder: (context, index) {
                                final value = visibleHistories[index];
                                return Row(
                                  children: [
                                    Expanded(
                                      child: GestureDetector(
                                        key: ValueKey('create-history-item-$value'),
                                        behavior: HitTestBehavior.opaque,
                                        onTap: () {
                                          _setUrlText(value);
                                          closeOverlay(dialogContext);
                                        },
                                        child: Padding(
                                          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 10),
                                          child: Text(
                                            softWrapAnywhere(value),
                                            semanticsLabel: value,
                                            style: TextStyle(color: palette.textPrimary, fontSize: 12),
                                          ),
                                        ),
                                      ),
                                    ),
                                    AppTooltip(
                                      message: dialogContext.l10n.delete,
                                      child: GhostButton(
                                        key: ValueKey('create-history-delete-$value'),
                                        density: ButtonDensity.icon,
                                        onPressed: () async {
                                          await ref.read(appStorageServiceProvider).removeCreateHistory(value);
                                          if (!dialogContext.mounted) return;
                                          setDialogState(() => histories.remove(value));
                                        },
                                        child: Icon(Icons.delete_outline_rounded, size: 16, color: palette.textMuted),
                                      ),
                                    ),
                                  ],
                                );
                              },
                            ),
                    ),
                  ],
                ),
              ),
            );
          },
        );
      },
    );
    await dialog.future;
    filterController.dispose();
  }

  void _setUrlText(String value, {String fileDataUri = ''}) {
    _programmaticUrlChange = true;
    _urlController.text = value;
    _urlController.selection = TextSelection.fromPosition(TextPosition(offset: value.length));
    _programmaticUrlChange = false;
    if (!mounted) {
      _fileDataUri = fileDataUri;
      return;
    }
    setState(() {
      _fileDataUri = fileDataUri;
      if (fileDataUri.isNotEmpty || _parseProtocol(value) == _TaskProtocol.bt) {
        _protocolTab = 1;
      }
    });
  }

  void _setDraggingTorrent(bool value) {
    if (!mounted || _draggingTorrent == value) {
      return;
    }
    setState(() => _draggingTorrent = value);
  }

  Future<void> _saveCreateHistory(List<String> urls) async {
    if (kIsWeb && _fileDataUri.isNotEmpty) {
      return;
    }
    await ref.read(appStorageServiceProvider).saveCreateHistory(urls);
  }

  String _categoryDisplayName(BuildContext context, DownloadCategory category) {
    return switch (category.nameKey) {
      'categoryMusic' => context.l10n.categoryMusic,
      'categoryVideo' => context.l10n.categoryVideo,
      'categoryDocument' => context.l10n.categoryDocument,
      'categoryProgram' => context.l10n.categoryProgram,
      _ => category.name,
    };
  }

  String _renderPathPlaceholders(String value) {
    final now = DateTime.now();
    final month = now.month.toString().padLeft(2, '0');
    final day = now.day.toString().padLeft(2, '0');
    return value
        .replaceAll('%year%', now.year.toString())
        .replaceAll('%month%', month)
        .replaceAll('%day%', day)
        .replaceAll('%date%', '${now.year}-$month-$day');
  }

  void _showToast(String message) {
    showAppToast(context, message, type: AppToastType.error);
  }
}

enum _TaskProtocol { http, bt, ed2k, ftp }

/// Chooses how a plain `ftp://` link is encrypted. The values are the
/// `tls` option of an FTP task.
class _FtpTlsSelect extends StatelessWidget {
  const _FtpTlsSelect({super.key, required this.value, required this.onChanged});

  final String value;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    final labels = {
      _ftpTlsNone: context.l10n.ftpTlsNone,
      _ftpTlsExplicit: context.l10n.ftpTlsExplicit,
      _ftpTlsImplicit: context.l10n.ftpTlsImplicit,
    };
    return LayoutBuilder(
      builder: (context, constraints) => Select<String>(
        value: value,
        constraints: BoxConstraints.tightFor(width: constraints.maxWidth),
        itemBuilder: (context, selected) =>
            Text(labels[selected] ?? selected, maxLines: 1, overflow: TextOverflow.ellipsis),
        popup: (context) => SelectPopup<String>(
          items: SelectItemList(
            children: [
              for (final entry in labels.entries)
                SelectItemButton<String>(
                  key: ValueKey('create-task-ftp-tls-${entry.key}'),
                  value: entry.key,
                  child: Text(entry.value),
                ),
            ],
          ),
        ),
        onChanged: (selected) {
          if (selected != null) onChanged(selected);
        },
      ),
    );
  }
}

class _DirectDownloadToggle extends StatelessWidget {
  const _DirectDownloadToggle({required this.value, required this.onChanged});

  final bool value;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    return GestureDetector(
      key: const ValueKey('create-task-direct-download-toggle'),
      behavior: HitTestBehavior.opaque,
      onTap: () => onChanged(!value),
      child: SizedBox(
        height: 38,
        child: Row(
          children: [
            Checkbox(
              key: const ValueKey('create-task-direct-download-checkbox'),
              state: value ? CheckboxState.checked : CheckboxState.unchecked,
              onChanged: (_) => onChanged(!value),
            ),
            const SizedBox(width: AppDesignTokens.checkboxLabelGap),
            Expanded(
              child: Text(
                key: const ValueKey('create-task-direct-download-label'),
                context.l10n.directDownloadDescription,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(color: palette.textMuted, fontSize: 12),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AsDefaultPathToggle extends StatelessWidget {
  const _AsDefaultPathToggle({required this.value, required this.enabled, required this.onChanged});

  final bool value;
  final bool enabled;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    return GestureDetector(
      key: const ValueKey('create-task-remember-download-directory'),
      behavior: HitTestBehavior.opaque,
      onTap: enabled ? () => onChanged(!value) : null,
      child: SizedBox(
        height: 24,
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Checkbox(
              key: const ValueKey('create-task-remember-download-directory-checkbox'),
              state: value ? CheckboxState.checked : CheckboxState.unchecked,
              onChanged: enabled ? (_) => onChanged(!value) : null,
            ),
            const SizedBox(width: AppDesignTokens.checkboxLabelGap),
            Flexible(
              child: Text(
                key: const ValueKey('create-task-remember-download-directory-label'),
                context.l10n.rememberLastDownloadDir,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(color: palette.textMuted, fontSize: 12),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _DirectoryShortcut {
  const _DirectoryShortcut({required this.index, required this.label, required this.path});

  final int index;
  final String label;
  final String path;
}

class _DirectoryOptions extends StatelessWidget {
  const _DirectoryOptions({
    super.key,
    required this.stacked,
    required this.asDefaultPath,
    required this.canSetAsDefaultPath,
    required this.activeIndex,
    required this.onAsDefaultPathChanged,
    required this.shortcuts,
    required this.onShortcutSelected,
  });

  final bool stacked;
  final bool asDefaultPath;

  /// The global default download directory is only saved for a directory the
  /// user named explicitly, so the toggle stays disabled until then.
  final bool canSetAsDefaultPath;
  final int? activeIndex;
  final ValueChanged<bool> onAsDefaultPathChanged;
  final List<_DirectoryShortcut> shortcuts;
  final ValueChanged<_DirectoryShortcut> onShortcutSelected;

  @override
  Widget build(BuildContext context) {
    final toggle = _AsDefaultPathToggle(
      value: asDefaultPath,
      enabled: canSetAsDefaultPath,
      onChanged: onAsDefaultPathChanged,
    );
    final shortcutList = _DirectoryShortcuts(
      shortcuts: shortcuts,
      activeIndex: activeIndex,
      alignEnd: !stacked,
      onSelected: onShortcutSelected,
    );

    if (stacked) {
      return Column(
        key: const ValueKey('create-task-directory-options-layout'),
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SizedBox(
            height: 30,
            child: Align(alignment: Alignment.centerLeft, child: toggle),
          ),
          const SizedBox(height: 8),
          shortcutList,
        ],
      );
    }

    return SizedBox(
      height: 30,
      child: flutter.Row(
        key: const ValueKey('create-task-directory-options-layout'),
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          toggle,
          if (shortcuts.isNotEmpty)
            flutter.Flexible(
              child: Padding(padding: const EdgeInsetsDirectional.only(start: 16), child: shortcutList),
            ),
        ],
      ),
    );
  }
}

class _DirectoryShortcuts extends StatelessWidget {
  const _DirectoryShortcuts({
    required this.shortcuts,
    required this.activeIndex,
    required this.alignEnd,
    required this.onSelected,
  });

  final List<_DirectoryShortcut> shortcuts;
  final int? activeIndex;
  final bool alignEnd;
  final ValueChanged<_DirectoryShortcut> onSelected;

  @override
  Widget build(BuildContext context) {
    if (!alignEnd) {
      return Wrap(
        key: const ValueKey('create-task-directory-shortcuts'),
        spacing: AppDesignTokens.space8,
        runSpacing: AppDesignTokens.space8,
        children: [
          for (final shortcut in shortcuts)
            _DirectoryShortcutButton(
              key: ValueKey('create-task-category-${shortcut.index}'),
              shortcut: shortcut,
              active: shortcut.index == activeIndex,
              onPressed: () => onSelected(shortcut),
            ),
        ],
      );
    }
    return SizedBox(
      key: const ValueKey('create-task-directory-shortcuts'),
      height: 28,
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        reverse: alignEnd,
        child: Row(
          key: const ValueKey('create-task-directory-shortcuts-content'),
          mainAxisSize: MainAxisSize.min,
          children: [
            for (final shortcut in shortcuts) ...[
              if (shortcut.index != shortcuts.first.index) const SizedBox(width: 6),
              _DirectoryShortcutButton(
                key: ValueKey('create-task-category-${shortcut.index}'),
                shortcut: shortcut,
                active: shortcut.index == activeIndex,
                onPressed: () => onSelected(shortcut),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _DirectoryShortcutButton extends StatefulWidget {
  const _DirectoryShortcutButton({super.key, required this.shortcut, required this.active, required this.onPressed});

  final _DirectoryShortcut shortcut;
  final bool active;
  final VoidCallback onPressed;

  @override
  State<_DirectoryShortcutButton> createState() => _DirectoryShortcutButtonState();
}

class _DirectoryShortcutButtonState extends State<_DirectoryShortcutButton> {
  bool _hovered = false;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final active = widget.active;
    return AppTooltip(
      message: widget.shortcut.path,
      child: Semantics(
        button: true,
        selected: active,
        label: widget.shortcut.label,
        child: MouseRegion(
          cursor: SystemMouseCursors.click,
          onEnter: (_) => setState(() => _hovered = true),
          onExit: (_) => setState(() => _hovered = false),
          child: GestureDetector(
            behavior: HitTestBehavior.opaque,
            onTap: widget.onPressed,
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 140),
              curve: Curves.easeOutCubic,
              height: 28,
              constraints: const BoxConstraints(maxWidth: 168),
              padding: const EdgeInsets.symmetric(horizontal: 9),
              decoration: BoxDecoration(
                color: active ? palette.brandSoft : (_hovered ? palette.surfaceSoft : palette.cardBg),
                borderRadius: BorderRadius.circular(AppDesignTokens.controlRadius),
                border: Border.all(color: active ? palette.brand.withValues(alpha: 0.45) : palette.border),
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(Icons.folder_outlined, size: 14, color: active ? palette.brand : palette.textMuted),
                  const SizedBox(width: 5),
                  Flexible(
                    child: Text(
                      widget.shortcut.label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: active ? palette.textPrimary : palette.textSecondary,
                        fontSize: 11.5,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _WindowTextField extends StatelessWidget {
  const _WindowTextField({
    super.key,
    required this.controller,
    required this.hintText,
    this.keyboardType,
    this.inputFormatters,
    this.obscureText = false,
  });

  final TextEditingController controller;
  final String hintText;
  final TextInputType? keyboardType;
  final List<TextInputFormatter>? inputFormatters;
  final bool obscureText;

  @override
  Widget build(BuildContext context) {
    return AppTextField(
      controller: controller,
      hintText: hintText,
      keyboardType: keyboardType,
      inputFormatters: inputFormatters,
      obscureText: obscureText,
    );
  }
}

class _OptionSwitch extends StatelessWidget {
  const _OptionSwitch({super.key, required this.value, required this.onChanged});

  final bool value;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 38,
      child: Align(
        alignment: Alignment.centerLeft,
        child: Switch(value: value, onChanged: onChanged),
      ),
    );
  }
}

class _MiniInputAction extends StatelessWidget {
  const _MiniInputAction({required this.icon, this.onPressed});

  final IconData icon;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    return GhostButton(
      density: ButtonDensity.icon,
      onPressed: onPressed,
      child: Icon(icon, size: 14, color: palette.textSecondary),
    );
  }
}

class _SegmentButton extends StatelessWidget {
  const _SegmentButton({required this.label, required this.active, required this.onTap});

  final String label;
  final bool active;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    return GestureDetector(
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 140),
        padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 8),
        decoration: BoxDecoration(
          color: active ? palette.cardBg : const Color(0x00000000),
          borderRadius: BorderRadius.circular(999),
        ),
        child: Text(
          label,
          style: TextStyle(
            color: active ? palette.textPrimary : palette.textSecondary,
            fontSize: 12,
            fontWeight: FontWeight.w600,
          ),
        ),
      ),
    );
  }
}

const _categoryHighlightDebounce = Duration(milliseconds: 300);

const _advancedExpandDuration = Duration(milliseconds: 220);
const _advancedScrollDelay = Duration(milliseconds: 90);
const _advancedScrollDuration = Duration(milliseconds: 260);
const _advancedScrollExtentRetryDelay = Duration(milliseconds: 40);
const _advancedScrollExtentChecks = 4;
const _advancedScrollDistance = 112.0;

/// The highest number of parallel logins offered for FTP links. FTP servers
/// usually allow only a few logins per user.
const _ftpMaxConnections = 32;
const _ftpTlsNone = 'none';
const _ftpTlsExplicit = 'explicit';
const _ftpTlsImplicit = 'implicit';
const _ftpTlsModes = {_ftpTlsNone, _ftpTlsExplicit, _ftpTlsImplicit};
