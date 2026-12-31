import '../../../api/model/resource.dart';
import '../../../core/capabilities/gopeed_capability.dart';

class LazyNode {
  LazyNode(this.name, {this.folderId, this.file, this.index, this.parent, this.levels = 0});
  final String name;
  final String? folderId;
  final FileInfo? file;
  final int? index;
  final LazyNode? parent;
  // Remaining initial levels, including this directory's first page.
  final int levels;
  final children = <LazyNode>[];
  bool loaded = false, busy = false;
  String? cursor, error;
  bool? rule;

  bool get selected => rule ?? parent?.selected ?? false;
  bool get unread => folderId != null && (!loaded || cursor != null);

  // A rule covers future pages. Once a folder is complete, the checkbox
  // follows its files even if they were selected one at a time.
  bool? get checked {
    if (file != null) return selected;
    bool? value;
    for (final node in descendants) {
      if (node.file == null && !node.unread) continue;
      final next = node.selected;
      if (value != null && value != next) return null;
      value = next;
    }
    return value ?? false;
  }

  bool get canExpand => folderId != null && (!loaded || children.isNotEmpty || cursor != null);
  void check(bool? value) {
    rule = value == (parent?.selected ?? false) ? null : value;
    for (final child in children) {
      child.check(null);
    }
  }

  Iterable<LazyNode> get descendants sync* {
    yield this;
    for (final n in children) {
      yield* n.descendants;
    }
  }

  // Validate the entire page before publishing any node or consuming an index.
  void append(Map<String, dynamic> page, int Function(int, FileInfo) register) {
    final next = page['nextCursor'] as String?;
    if (next != null && (next.isEmpty || next == cursor)) throw const FormatException('Invalid directory cursor');
    final entries = (page['items'] as List).cast<Map<String, dynamic>>().map((item) {
      final name = item['name'] as String;
      final folder = item['folderId'] as String?;
      if (name.isEmpty || (folder != null && (folder.isEmpty || item['index'] != null || item['req'] != null))) {
        throw const FormatException('Invalid directory entry');
      }
      return (name: name, folder: folder, file: folder == null ? _previewFile(item) : null);
    }).toList();
    for (final entry in entries) {
      final file = entry.file;
      children.add(
        LazyNode(
          entry.name,
          parent: this,
          levels: !loaded && levels > 1 ? levels - 1 : 0,
          folderId: entry.folder,
          index: file == null ? null : register(file.index, file.value),
          file: file?.value,
        ),
      );
    }
    loaded = true;
    error = null;
    cursor = next;
  }
}

({int index, FileInfo value}) _previewFile(Map<String, dynamic> item) {
  final index = item['index'] as int;
  final file = FileInfo.fromJson(item);
  if (index < 0 || file.name.isEmpty || file.req?.url.isNotEmpty != true) {
    throw const FormatException('Invalid preview file');
  }
  return (index: index, value: file);
}

class LazyTree {
  LazyTree(this.service, this.previewId, String name, Map<String, dynamic> page, {int initialLevel = 1})
    : root = LazyNode(name, folderId: '', levels: initialLevel) {
    root.append(page, _register);
  }

  // Display order can differ from the host's indexes after concurrent reads
  // or a cancelled walk. Keep the dense list used by the options UI separate.
  final loadedFiles = <FileInfo>[];
  final previewIndexes = <int>[];

  int _register(int index, FileInfo file) {
    final slot = loadedFiles.length;
    loadedFiles.add(file);
    previewIndexes.add(index);
    return slot;
  }

  final GopeedService service;
  final String previewId;
  final LazyNode root;
  bool get multiple => root.cursor != null || root.children.length != 1 || root.children.first.file == null;
  bool get hasSelection => root.descendants.any((n) => n.selected && (n.file != null || n.unread));

  Future<void> onLoadFiles(LazyNode dir) async {
    if (dir.busy || (dir.loaded && dir.cursor == null)) return;
    dir.busy = true;
    dir.error = null;
    try {
      dir.append(
        await service.loadFiles({
          'previewId': previewId,
          if (dir != root) 'folderId': dir.folderId,
          if (dir.cursor != null) 'cursor': dir.cursor,
        }),
        _register,
      );
    } catch (e) {
      dir.error = e.toString();
    } finally {
      dir.busy = false;
    }
  }

  Future<List<FileInfo>> collect(bool Function(int) progress) async {
    final rules = root.descendants.where((n) => n != root && n.rule != null).toList();
    if (!root.selected && !rules.any((n) => n.folderId != null && n.selected)) {
      return [
        for (final n in rules)
          if (n.file != null && n.selected) n.file!,
      ];
    }
    final selection = {
      'root': root.selected,
      'folders': [
        for (final n in rules)
          if (n.folderId != null) {'folderId': n.folderId, 'selected': n.selected},
      ],
      'files': [
        for (final n in rules)
          if (n.index != null) {'index': previewIndexes[n.index!], 'selected': n.selected},
      ],
    };
    String? cursor;
    final result = <int, FileInfo>{};
    final cursors = <String>{};
    do {
      final page = await service.loadSelection({
        'previewId': previewId,
        if (cursor == null) 'selection': selection else 'cursor': cursor,
      });
      for (final row in (page['files'] as List).cast<Map<String, dynamic>>()) {
        final file = _previewFile(row);
        result[file.index] = file.value;
      }
      cursor = page['nextCursor'];
      if (cursor != null && (cursor.isEmpty || !cursors.add(cursor))) {
        throw const FormatException('Invalid selection cursor');
      }
      if (!progress(result.length)) return [];
    } while (cursor != null);
    return result.values.toList();
  }
}
