import 'dart:convert';
import 'dart:developer' as developer;
import 'package:uuid/uuid.dart';
import 'package:path/path.dart' as path;

import '../../../api/model/create_task_batch.dart';
import '../../../api/model/options.dart';
import '../../../api/model/request.dart';
import '../../../api/model/extension.dart' show Setting;
import '../../../api/model/resource.dart';
import '../../../api/model/resolve_result.dart';
import '../../../api/model/resolve_task.dart';
import '../../../core/capabilities/gopeed_capability.dart';
import 'download_options.dart';
import 'lazy_tree.dart';
import 'download_progress_submission.dart';

/// IDs identify sources within one preview and are never sent as group IDs.
class PendingDownload {
  PendingDownload({required this.id, required this.request, required this.options});

  final String id;
  final Request request;
  final Options options;
  ResolveResult? result;
  String? _resolveID;
  bool _cancelled = false;
  String? resolveError;
  String? createError;
  final Set<int> selected = {};
  LazyTree? tree;
  List<FileInfo>? collected;
  String? _lastLazyBatch;
  final downloadOptions = DownloadOptions();
  bool get hasBatchOptions => result?.id.isEmpty == true && result?.res.options?.isNotEmpty == true;
  bool hasFileOptions(int index) =>
      result?.id.isEmpty == true && files.isNotEmpty && files[index].options?.isNotEmpty == true;
  FileChoices choices(int index) => downloadOptions.evaluate(result!.res, index);
  String fileName(int index) => hasFileOptions(index) ? choices(index).fileName : files[index].name;
  bool get invalidSelection =>
      hasSelection &&
      (updating ||
          previewError != null ||
          selected.any((index) => rowErrors.containsKey(index) || (hasFileOptions(index) && !choices(index).valid)));
  bool updating = false;
  String? previewError;
  final rowErrors = <int, String>{};
  final _configured = <int>{};
  int _generation = 0;
  final _confirmed = <int, String>{};

  void _replacePreview(Map<String, dynamic> output) {
    final res = Resource.fromJson(output['res'] as Map<String, dynamic>);
    final previous = (output['previousIndexes'] as List).cast<int>();
    if (res.files.isEmpty || previous.length != res.files.length || previous.any((i) => i < -1 || i >= files.length)) {
      throw StateError('Invalid preview mapping');
    }
    final checked = Set.of(selected);
    final edits = Map.of(downloadOptions.overrides);
    result!.res = res;
    downloadOptions.batch.clear();
    downloadOptions.overrides.clear();
    selected.clear();
    _configured.clear();
    _confirmed.clear();
    final batch = {
      for (final field in res.options ?? const <Setting>[])
        if (field.value != null) field.name: field.value,
    };
    for (final (index, old) in previous.indexed) {
      if (old < 0 || checked.contains(old)) selected.add(index);
      if (edits.containsKey(old)) downloadOptions.overrides[index] = edits[old]!;
      if (hasFileOptions(index)) _configured.add(index);
      _confirmed[index] = jsonEncode([batch, downloadOptions.overrides[index] ?? {}]);
    }
  }

  Future<void> refreshOptions(GopeedService service) async {
    final id = result?.previewId;
    if (id == null || created || _cancelled) return;
    final generation = ++_generation;
    final batch = <String, Object?>{
      for (final field in result!.res.options ?? [])
        if (field.value != null) field.name: field.value,
      ...downloadOptions.batch,
    };
    rowErrors.clear();
    final changes = <Map<String, dynamic>>[];
    final keys = <int, String>{};
    final displayIndexes = <int, int>{};
    for (final index in files.asMap().keys) {
      final overrides = Map<String, Object?>.of(downloadOptions.overrides[index] ?? {});
      final key = jsonEncode([batch, overrides]);
      if ((_confirmed[index] ?? '[{},{}]') == key) continue;
      keys[index] = key;
      final previewIndex = tree?.previewIndexes[index] ?? index;
      displayIndexes[previewIndex] = index;
      changes.add({'index': previewIndex, 'overrides': overrides});
    }
    previewError = null;
    updating = changes.isNotEmpty || (tree != null && _lastLazyBatch != jsonEncode(batch));
    if (!updating) return;
    try {
      await Future<void>.delayed(const Duration(milliseconds: 100));
      if (generation != _generation || _cancelled) return;
      final output = await service.updateResolveOptions({'previewId': id, 'batch': batch, 'files': changes});
      if (generation != _generation || _cancelled) return;
      if (output['res'] != null) {
        _replacePreview(output);
        return;
      }
      final updates = <int, FileInfo>{};
      final errors = <int, String>{};
      for (final row in (output['files'] as List).cast<Map<String, dynamic>>()) {
        final index = displayIndexes[row['index']];
        if (index == null) throw StateError('Invalid preview index');

        if (!keys.containsKey(index) || updates.containsKey(index) || errors.containsKey(index)) {
          throw StateError('Invalid preview index');
        }
        if (row['error'] != null) {
          errors[index] = row['error'] as String;
          continue;
        }
        updates[index] = FileInfo.fromJson({...row, 'path': files[index].path});
      }
      if (updates.length + errors.length != changes.length) throw StateError('Incomplete preview');
      updates.forEach((index, row) {
        files[index]
          ..name = row.name
          ..options = row.options
          ..thumbnail = row.thumbnail
          ..sizeEstimated = row.sizeEstimated
          ..size = row.size;
      });
      for (final index in updates.keys) {
        _confirmed[index] = keys[index]!;
        if (hasFileOptions(index)) _configured.add(index);
      }
      rowErrors.addAll(errors);
      if (tree != null) _lastLazyBatch = jsonEncode(batch);
    } catch (error) {
      if (generation == _generation && !_cancelled) previewError = error.toString();
    } finally {
      if (generation == _generation) updating = false;
    }
  }

  Future<void> _releasePreview(GopeedService service) async {
    final id = result?.previewId;
    if (id == null) return;
    result!.previewId = null;
    _generation++;
    try {
      await service.releasePreview(id);
    } catch (error, stack) {
      developer.log('Failed to release preview', name: 'gopeed.resolve', error: error, stackTrace: stack);
    }
  }

  bool created = false;
  bool resolving = false;

  bool get loading => result == null && resolveError == null;
  bool get isGroup =>
      result != null &&
      result!.id.isEmpty &&
      result!.res.name.trim().isNotEmpty &&
      (tree?.multiple ?? (files.length > 1));
  bool get isFtp => RegExp(r'^(ftps?|ftpes):', caseSensitive: false).hasMatch(request.url.trim());
  bool get isBt {
    if (result?.id.isEmpty == true) return false;
    final url = request.url.trim().toLowerCase();
    if (url.startsWith('http:') || url.startsWith('https:') || isFtp) return false;
    return url.startsWith('magnet:') ||
        url.startsWith('data:application/x-bittorrent;base64,') ||
        url.split(RegExp(r'[?#]')).first.endsWith('.torrent');
  }

  String get name {
    if (!isBt &&
        (!isFtp || result?.res.name.trim().isEmpty == true) &&
        result?.id.isNotEmpty == true &&
        files.length == 1 &&
        files.single.name.isNotEmpty) {
      return files.single.name;
    }
    if (result?.res.name.trim().isNotEmpty == true) return result!.res.name;
    return request.url;
  }

  List<FileInfo> get files => result?.res.files ?? const [];
  bool get hasSelection => !created && result != null && (tree?.hasSelection ?? selected.isNotEmpty);

  Future<void> resolve(GopeedService service) async {
    if (_cancelled || result != null || resolving) return;
    resolving = true;
    resolveError = null;
    try {
      _resolveID = const Uuid().v4();
      result = await service.resolve(ResolveTask(req: request, id: _resolveID));
      if (_cancelled) {
        await _releasePreview(service);
        await _release(service, result!.id);
        return;
      }
      final page = result!.res.lazyFiles;
      if (page != null) {
        final preview = result!.previewId;
        if (preview == null || preview.isEmpty || result!.id.isNotEmpty) {
          throw const FormatException('Invalid lazy preview');
        }
        tree = LazyTree(service, preview, name, page, initialLevel: result!.res.initialLevel ?? 1);
        result!.res.files = tree!.loadedFiles;
      }
      downloadOptions.confirmed = result!.previewId != null;
      if (downloadOptions.confirmed) {
        final batch = {
          for (final field in result!.res.options ?? const <Setting>[])
            if (field.value != null) field.name: field.value,
        };
        if (tree != null) _lastLazyBatch = jsonEncode(batch);
        for (final i in files.asMap().keys) {
          _confirmed[i] = jsonEncode([batch, {}]);
          if (hasFileOptions(i)) _configured.add(i);
        }
      }
      if (tree != null) return;
      selected.addAll(List.generate(files.isEmpty ? 1 : files.length, (index) => index));
    } catch (error) {
      if (result != null) {
        await _releasePreview(service);
        await _release(service, result!.id);
        result = null;
        tree = null;
      }
      resolveError = error.toString();
    } finally {
      resolving = false;
    }
  }

  /// Stop an outstanding preview and release any resource it already owns.
  /// A response arriving after cancellation is released by resolve() as well.
  Future<void> cancel(GopeedService service) async {
    if (_cancelled || created) return;
    _cancelled = true;
    await _releasePreview(service);
    await _release(service, result?.id.isNotEmpty == true ? result!.id : _resolveID);
  }

  Future<void> _release(GopeedService service, String? id) async {
    if (id == null || id.isEmpty) return;
    try {
      await service.releaseResolve(id);
    } catch (error, stack) {
      developer.log('Failed to release resolved resource', name: 'gopeed.resolve', error: error, stackTrace: stack);
    }
  }

  List<CreateTaskBatchItem> creationItems() {
    if (updating || previewError != null || selected.any(rowErrors.containsKey)) {
      throw StateError('Preview is not ready');
    }
    // Collection may include files that have never appeared in the tree. Do
    // not replace the visible rows or reinterpret their per-file overrides.
    if (tree != null && (collected == null || collected!.isEmpty)) {
      throw StateError('Incomplete file selection');
    }
    final files = collected ?? this.files;
    final resolved = collected == null ? null : Resource(files: files, options: result!.res.options);
    final indexes = resolved == null ? (selected.toList()..sort()) : List.generate(files.length, (i) => i);
    if (result!.id.isNotEmpty || files.isEmpty) {
      final opts = Options.fromJson(options.toJson());
      if (files.isNotEmpty) opts.selectFiles = indexes;
      if (indexes.length > 1) _omitChecksum(opts);
      return [
        CreateTaskBatchItem(
          rid: result!.id.isEmpty ? null : result!.id,
          req: result!.id.isEmpty ? request : null,
          opts: opts,
        ),
      ];
    }
    final group = isGroup;
    final resourceName = result!.res.name;
    final parentSegments = [
      if (!group && options.path.isNotEmpty) options.path,
      if (!group && resourceName.trim().isNotEmpty) resourceName,
    ];
    final skipAutoCategorize = options.skipAutoCategorize || resourceName.isNotEmpty || files.length > 1;
    final httpUrl = RegExp(r'^https?:', caseSensitive: false);
    return indexes.map((index) {
      final file = files[index];
      final member = Options.fromJson(options.toJson());
      FileChoices? selection;
      if (result!.id.isEmpty && file.options?.isNotEmpty == true) {
        selection = downloadOptions.evaluate(resolved ?? result!.res, index);
      }
      if (selection != null && !selection.valid) throw StateError('Invalid extension download options');
      member.name = !group && files.length == 1 && options.name.isNotEmpty
          ? options.name
          : selection?.fileName ?? file.name;
      final segments = [...parentSegments, if (file.path.isNotEmpty) file.path];
      member.path = segments.isEmpty ? '' : path.joinAll(segments);
      // The selected parent directory is persisted separately from members.
      member.asDefaultPath = false;
      member.skipAutoCategorize = skipAutoCategorize;
      final req = Request.fromJson((file.req ?? request).toJson());
      if (selection != null || (resolved == null && _configured.contains(index))) {
        (req.extension ??= RequestExtension()).options = selection?.values ?? {};
      }
      member.size = file.size > 0 && httpUrl.hasMatch(req.url) ? file.size : 0;
      if (RegExp(r'^(ftps?|ftpes):', caseSensitive: false).hasMatch(req.url)) {
        final extra = OptsExtraFtp.fromJson(Map<String, dynamic>.from(member.extra as Map? ?? const {}));
        extra.connections = extra.connections.clamp(0, 32);
        member.extra = extra.toJson();
      }
      if (indexes.length > 1) _omitChecksum(member);
      return CreateTaskBatchItem(req: req, opts: member);
    }).toList();
  }

  void _omitChecksum(Options opts) {
    if (opts.extra is Map) opts.extra = Map<String, dynamic>.from(opts.extra! as Map)..remove('checksum');
  }
}

/// A successful response completes the entire batch, including partial success.
class DownloadSubmission {
  DownloadSubmission({required this.sources, required this.request});

  final List<PendingDownload> sources;
  CreateTaskBatch request;
  CreateTaskBatchResult? result;

  bool get created => sources.every((source) => source.created);

  DownloadProgressSubmission get progressSubmission =>
      DownloadProgressSubmission(group: request.group, topLevelCount: request.reqs?.length ?? 0, result: result);

  /// Rebuilds the request from the current form while keeping the initial
  /// batch/single decision and results that were already created.
  void refreshRequest() {
    if (created) return;
    final group = request.group;
    if (group) {
      final source = sources.single;
      request = CreateTaskBatch(
        group: true,
        groupName: source.options.name.isNotEmpty ? source.options.name : source.result!.res.name.trim(),
        opts: source.options,
        reqs: source.creationItems(),
      );
    } else {
      request = CreateTaskBatch(reqs: [for (final source in sources) ...source.creationItems()]);
    }
  }

  Future<void> submit(GopeedService service) async {
    result = null;
    for (final source in sources) {
      source.createError = null;
    }
    try {
      result = await service.createTaskBatch(request);
      for (final source in sources) {
        source.created = true;
        await source._releasePreview(service);
      }
    } catch (error) {
      for (final source in sources) {
        source.createError = error.toString();
      }
    }
  }
}

List<DownloadSubmission> planDownloads(List<PendingDownload> sources) {
  final groups = <DownloadSubmission>[];
  final independent = <PendingDownload>[];
  for (final source in sources.where((source) => source.hasSelection)) {
    if (source.isGroup) {
      groups.add(
        DownloadSubmission(
          sources: [source],
          request: CreateTaskBatch(
            group: true,
            groupName: source.options.name.isNotEmpty ? source.options.name : source.result!.res.name.trim(),
            opts: source.options,
            reqs: source.creationItems(),
          ),
        ),
      );
    } else {
      independent.add(source);
    }
  }
  return [
    ...groups,
    if (independent.isNotEmpty)
      DownloadSubmission(
        sources: independent,
        request: CreateTaskBatch(reqs: [for (final source in independent) ...source.creationItems()]),
      ),
  ];
}
