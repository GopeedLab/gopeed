import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/core/window/taskbar_progress.dart';

void main() {
  test('deduplicates successful updates and clears idle progress', () async {
    final calls = <double>[];
    final progress = TaskbarProgress(
      setProgress: (value) async => calls.add(value),
      onError: (_, _) => fail('native error'),
    );
    await progress.update(0.25);
    await progress.update(0.25);
    await progress.update(0.5);
    await progress.update(null);
    await progress.update(null);
    expect(calls, [0.25, 0.5, -1]);
  });

  test('coalesces queued updates and clears after the in-flight update', () async {
    final firstUpdate = Completer<void>();
    final calls = <double>[];
    final progress = TaskbarProgress(
      setProgress: (value) {
        calls.add(value);
        return calls.length == 1 ? firstUpdate.future : Future<void>.value();
      },
      onError: (_, _) => fail('native error'),
    );
    final pending = progress.update(0.1);
    await Future<void>.delayed(Duration.zero);
    unawaited(progress.update(0.2));
    unawaited(progress.update(0.3));
    final disposed = progress.dispose();
    unawaited(progress.update(0.9));
    firstUpdate.complete();
    await pending;
    await disposed;
    expect(calls, [0.1, -1]);
  });

  test('an unchanged later snapshot retries a failed native update', () async {
    final calls = <double>[];
    final errors = <Object>[];
    final progress = TaskbarProgress(
      setProgress: (value) async {
        calls.add(value);
        if (calls.length == 1) throw StateError('native call failed');
      },
      onError: (error, _) => errors.add(error),
    );
    await progress.update(0.5);
    await progress.update(0.5);
    expect(calls, [0.5, 0.5]);
    expect(errors, hasLength(1));
  });

  test('disposal still clears when an in-flight update fails', () async {
    final firstUpdate = Completer<void>();
    final calls = <double>[];
    final errors = <Object>[];
    final progress = TaskbarProgress(
      setProgress: (value) {
        calls.add(value);
        return calls.length == 1 ? firstUpdate.future : Future<void>.value();
      },
      onError: (error, _) => errors.add(error),
    );
    unawaited(progress.update(0.5));
    await Future<void>.delayed(Duration.zero);
    final disposed = progress.dispose();
    firstUpdate.completeError(StateError('native call failed'));
    await disposed;
    expect(calls, [0.5, -1]);
    expect(errors, hasLength(1));
  });
}
