import 'dart:async';

import 'package:shadcn_flutter/shadcn_flutter.dart';
import 'package:flutter/widgets.dart' as flutter show Flexible;
import 'package:path/path.dart' as path;

import '../../../../core/capabilities/gopeed_capability.dart';
import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/widgets/app_text_field.dart';
import '../../../../shared/widgets/app_tooltip.dart';
import '../../application/pending_download.dart';
import 'create_task_action_buttons.dart';
import 'resolve_file_tree.dart';
import 'download_option_picker.dart';
import '../../../../shared/widgets/app_dialog.dart';

Future<bool> showResolveDownloadsDialog(
  BuildContext context, {
  required List<PendingDownload> sources,
  required GopeedService service,
  ValueChanged<List<PendingDownload>>? onBatchCreated,
  FutureOr<void> Function(List<DownloadSubmission>)? onSubmissionCompleted,
}) async {
  final dialog = showAppDialog<bool>(
    context: context,
    barrierDismissable: false,
    // A dialog can run in its own desktop window or outside the page Scaffold.
    builder: (_) => DrawerOverlay(
      child: _ResolveDownloadsDialog(
        sources: sources,
        service: service,
        onBatchCreated: onBatchCreated,
        onSubmissionCompleted: onSubmissionCompleted,
      ),
    ),
  );
  return await dialog.future == true;
}

class _ResolveDownloadsDialog extends StatefulWidget {
  const _ResolveDownloadsDialog({
    required this.sources,
    required this.service,
    required this.onBatchCreated,
    required this.onSubmissionCompleted,
  });

  final List<PendingDownload> sources;
  final GopeedService service;
  final ValueChanged<List<PendingDownload>>? onBatchCreated;
  final FutureOr<void> Function(List<DownloadSubmission>)? onSubmissionCompleted;

  @override
  State<_ResolveDownloadsDialog> createState() => _ResolveDownloadsDialogState();
}

class _ResolveDownloadsDialogState extends State<_ResolveDownloadsDialog> {
  final _renameController = TextEditingController();
  final _renameFocus = FocusNode();
  String? _originalFileName;
  bool _renameStarted = false;
  bool _cancelled = false;
  bool _submitting = false;
  int? _collecting;
  String? _errorText;
  List<DownloadSubmission>? _plan;

  @override
  void initState() {
    super.initState();
    _renameFocus.addListener(_selectRenameStem);
    WidgetsBinding.instance.addPostFrameCallback((_) => _resolveAll());
  }

  @override
  void dispose() {
    _cancelled = true;
    _releasePreviews();
    _renameFocus.dispose();
    _renameController.dispose();
    super.dispose();
  }

  Future<void> _resolveAll() async {
    for (final source in widget.sources) {
      if (_cancelled || !mounted) return;
      if (source.result != null || source.resolveError != null) continue;
      final resolving = source.resolve(widget.service);
      setState(() {});
      await resolving;
      if (_cancelled || !mounted) return;
      if (widget.sources.length == 1) _prepareRename(source);
      setState(() {});
    }
  }

  void _prepareRename(PendingDownload source) {
    if (source.tree != null ||
        source.files.length != 1 ||
        source.isBt ||
        (source.isFtp && source.result!.res.name.isNotEmpty)) {
      return;
    }
    final original = source.fileName(0);
    if (original.isEmpty) return;
    _originalFileName = original;
    var draft = source.options.name;
    if (draft.isEmpty) {
      draft = original;
    } else if (path.extension(draft).isEmpty) {
      draft += path.extension(original);
    }
    _renameController.text = draft;
  }

  void _selectRenameStem() {
    if (!_renameFocus.hasFocus || _renameStarted) return;
    _renameStarted = true;
    final name = _renameController.text;
    _renameController.selection = TextSelection(baseOffset: 0, extentOffset: name.length - path.extension(name).length);
  }

  void _releasePreviews() {
    for (final source in widget.sources) {
      unawaited(source.cancel(widget.service));
    }
  }

  void _cancel() {
    _cancelled = true;
    _releasePreviews();
    closeOverlay(context, false);
  }

  Future<void> _submit() async {
    if (_submitting || widget.sources.any((source) => source.loading || source.invalidSelection)) {
      return;
    }
    if (_originalFileName != null) {
      final name = _renameController.text.trim();
      widget.sources.single.options.name = name == _originalFileName ? '' : name;
    }
    if (_collecting != null) return;
    final lazy = widget.sources.where((s) => s.tree != null && s.hasSelection).toList();
    if (lazy.isNotEmpty) {
      setState(() {
        _collecting = 0;
        _errorText = null;
        _plan = null;
      });
      try {
        for (final source in lazy) {
          final result = await source.tree!.collect((count) {
            if (_cancelled || !mounted) return false;
            setState(() => _collecting = count);
            return true;
          });
          if (_cancelled || !mounted) return;
          if (result.isEmpty) {
            setState(() => _errorText = context.l10n.noFiles);
            return;
          }
          source.collected = result;
        }
      } catch (e) {
        if (mounted && !_cancelled) setState(() => _errorText = e.toString());
        return;
      } finally {
        if (mounted && !_cancelled) setState(() => _collecting = null);
      }
    }
    final List<DownloadSubmission> plan;
    try {
      plan = _plan ??= planDownloads(widget.sources);
      if (plan.isEmpty) return;
      for (final batch in plan) {
        batch.refreshRequest();
      }
    } catch (error) {
      setState(() => _errorText = error.toString());
      return;
    }
    setState(() {
      _submitting = true;
      _errorText = null;
      for (final source in widget.sources) {
        source.createError = null;
      }
    });
    for (final batch in plan.where((batch) => !batch.created)) {
      await batch.submit(widget.service);
      if (!mounted) return;
      if (batch.created) {
        widget.onBatchCreated?.call(batch.sources);
      }
    }
    final errors = widget.sources.map((source) => source.createError).whereType<String>().toSet();
    if (errors.isEmpty) {
      try {
        await widget.onSubmissionCompleted?.call(plan);
      } catch (error) {
        debugPrint('Unable to open download progress window: $error');
      }
      if (!mounted) return;
      await closeOverlay(context, true);
    } else {
      setState(() {
        _submitting = false;
        _errorText = errors.join('\n');
      });
    }
  }

  Future<void> _refreshOptions() async {
    final refresh = Future.wait(widget.sources.map((source) => source.refreshOptions(widget.service)));
    setState(() => _errorText = null);
    await refresh;
    if (!mounted || _cancelled) return;
    setState(() {
      _errorText = widget.sources.map((s) => s.previewError).whereType<String>().firstOrNull;
      if (widget.sources.length != 1) return;
      final source = widget.sources.single;
      if (source.tree != null || source.files.length != 1) {
        _originalFileName = null;
        return;
      }
      if (_originalFileName == null) {
        _prepareRename(source);
        return;
      }
      final next = widget.sources.single.fileName(0);
      if (_renameController.text == _originalFileName) _renameController.text = next;
      _originalFileName = next;
    });
  }

  @override
  Widget build(BuildContext context) {
    final screen = MediaQuery.sizeOf(context);
    final hasLazyTree = widget.sources.any((s) => s.tree != null);
    final canCreate =
        _collecting == null &&
        !_submitting &&
        !widget.sources.any((source) => source.loading || source.invalidSelection) &&
        widget.sources.any((source) => source.hasSelection);
    final compact = screen.width < 480;
    final options = IgnorePointer(
      ignoring: _submitting || _collecting != null || widget.sources.any((s) => s.updating || s.loading),
      child: ResourceOptionBar(sources: widget.sources, onChanged: _refreshOptions),
    );
    return AlertDialog(
      barrierColor: Colors.transparent,
      padding: EdgeInsets.symmetric(horizontal: screen.width < 360 ? 8 : 18, vertical: 18),
      title: Row(
        children: [
          Text(context.l10n.resolvedFiles, maxLines: 1, overflow: TextOverflow.ellipsis),
          Expanded(child: compact ? const SizedBox.shrink() : options),
          AppTooltip(
            message: context.l10n.close,
            child: GhostButton(
              key: const ValueKey('resolve-close-button'),
              onPressed: _submitting ? null : _cancel,
              child: const Icon(Icons.close, size: 18),
            ),
          ),
        ],
      ),
      content: SizedBox(
        width: double.infinity,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (compact) options,
            SizedBox(
              height: (screen.height * 0.48).clamp(120.0, 440.0),
              child: IgnorePointer(
                ignoring: _submitting || _collecting != null || widget.sources.any((s) => s.updating),
                child: ResolveFileTree(
                  sources: widget.sources,
                  onOptionsChanged: _refreshOptions,
                  onSelectionChanged: (selection) {
                    final selectedBySource = <String, List<int>>{};
                    for (final (sourceId, index) in selection) {
                      selectedBySource.putIfAbsent(sourceId, () => []).add(index);
                    }
                    setState(() {
                      if (hasLazyTree) {
                        _errorText = null;
                        _plan = null;
                      }
                      for (final source in widget.sources) {
                        if (source.result == null || source.created) continue;
                        source.selected
                          ..clear()
                          ..addAll(selectedBySource[source.id] ?? const []);
                      }
                    });
                  },
                ),
              ),
            ),
            if (_collecting != null)
              Text('${context.l10n.resolvingResource} · ${context.l10n.resolvedFileCount(_collecting!)}'),
            if (_originalFileName != null) ...[
              const SizedBox(height: AppDesignTokens.space16),
              Row(
                children: [
                  Icon(Icons.edit_outlined, size: 16, color: AppPalette.of(context).textSecondary),
                  const SizedBox(width: AppDesignTokens.space8),
                  ConstrainedBox(
                    constraints: BoxConstraints(maxWidth: screen.width * 0.25),
                    child: Text(
                      context.l10n.rename,
                      style: TextStyle(color: AppPalette.of(context).textSecondary, fontSize: 13),
                    ),
                  ),
                  const SizedBox(width: AppDesignTokens.space12),
                  Expanded(
                    child: AppTextField(
                      key: const ValueKey('resolve-rename-input'),
                      controller: _renameController,
                      focusNode: _renameFocus,
                      hintText: context.l10n.keepOriginalName,
                      padding: const EdgeInsets.symmetric(
                        horizontal: AppDesignTokens.space12,
                        vertical: AppDesignTokens.space8,
                      ),
                      enabled: !_submitting,
                    ),
                  ),
                ],
              ),
            ],
            if (_errorText != null)
              ConstrainedBox(
                constraints: BoxConstraints(maxHeight: screen.height * 0.15),
                child: SingleChildScrollView(
                  child: Text(_errorText!, style: TextStyle(color: AppPalette.of(context).error, fontSize: 12)),
                ),
              ),
          ],
        ),
      ),
      actions: [
        flutter.Flexible(
          child: CreateTaskActionButtons(
            submitting: _submitting,
            onCancel: _cancel,
            onSubmit: canCreate ? _submit : null,
            cancelLabel: context.l10n.cancel,
            submitLabel: hasLazyTree ? context.l10n.download : context.l10n.createAction,
            cancelButtonKey: const ValueKey('resolve-cancel-button'),
            submitButtonKey: const ValueKey('resolve-create-button'),
          ),
        ),
      ],
    );
  }
}
