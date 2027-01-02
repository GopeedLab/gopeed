import 'dart:async';

/// Serializes native updates and coalesces task snapshots received in flight.
class TaskbarProgress {
  TaskbarProgress({
    required Future<void> Function(double) setProgress,
    required void Function(Object, StackTrace) onError,
  }) : _setProgress = setProgress,
       _onError = onError;

  final Future<void> Function(double) _setProgress;
  final void Function(Object, StackTrace) _onError;
  double? _applied;
  double _requested = -1;
  Future<void>? _pending;
  bool _disposed = false;

  Future<void> update(double? progress) {
    if (_disposed) return _pending ?? Future<void>.value();
    return _request(progress ?? -1);
  }

  Future<void> dispose() {
    _disposed = true;
    return _request(-1);
  }

  Future<void> _request(double progress) {
    _requested = progress;
    if (_pending == null && _applied == _requested) return Future<void>.value();
    return _pending ??= Future<void>.microtask(_flush);
  }

  Future<void> _flush() async {
    try {
      while (_applied != _requested) {
        final progress = _requested;
        try {
          await _setProgress(progress);
          _applied = progress;
        } catch (error, stackTrace) {
          _onError(error, stackTrace);
          // A later snapshot can retry. Still apply a newer request, including
          // clearing the indicator during disposal, if one arrived meanwhile.
          if (progress == _requested) break;
        }
      }
    } finally {
      _pending = null;
    }
  }
}
