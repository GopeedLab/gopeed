import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/gestures.dart' show PointerDeviceKind;
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/create_task_batch.dart';
import 'package:gopeed/api/model/extension.dart';
import 'package:gopeed/api/model/resolve_result.dart';
import 'package:gopeed/core/capabilities/app_capabilities.dart';
import 'package:gopeed/core/capabilities/capability_rpc.dart';
import 'package:gopeed/core/capabilities/gopeed_capability.dart';
import 'package:gopeed/features/tasks/application/pending_download.dart';
import 'package:gopeed/shared/widgets/app_tooltip.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' show AlertDialog, Icons, Select, Switch;

import 'resolve_download_dialog_test.dart' show open, pending;

ResolveResult example({int count = 2}) {
  Map<String, dynamic> quality(int part) => {
    'name': 'quality',
    'title': 'Quality',
    'type': 'number',
    if (part > 0) 'required': true,
    'options': [
      for (final number in [480, if (part != 3) 360])
        {'value': number, 'label': '${number}P', if (part > 0) 'fileName': 'P$part.${number}p.mp4'},
    ],
  };
  return ResolveResult.fromJson({
    'res': {
      if (count > 1) 'name': 'Course',
      if (count > 1) 'options': [quality(0)],
      'files': [
        for (var part = 1; part <= count; part++)
          {
            'name': 'P$part.480p.mp4',
            'size': 123,
            'thumbnail': 'data:image/png;base64,invalid',
            'options': [quality(part)],
            'req': {
              'url': 'https://example.com/media/$part',
              'rawUrl': 'https://example.com/watch',
              'extension': {
                'options': {'quality': 480},
              },
              'labels': {'provider': '1'},
              'extra': {
                'header': {'User-Agent': 'UA'},
              },
            },
          },
      ],
    },
  });
}

Future<void> choose(WidgetTester tester, String node, String label) async {
  final picker = find.byKey(ValueKey('resolve-options-$node'));
  final more = find.descendant(of: picker, matching: find.byKey(const ValueKey('more-options')));
  final inDialog = more.evaluate().isNotEmpty;
  if (inDialog) {
    await tester.tap(more);
    await tester.pumpAndSettle();
    await tester.tap(find.byType(Select<int>).last);
  } else {
    await tester.tap(picker);
  }
  // Desktop popovers track their anchor and schedule frames until closed.
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 500));
  await tester.pump();
  expect(find.text('Follow Settings'), findsNothing);
  expect(find.text('File defaults'), findsNothing);
  await tester.tap(find.text(inDialog ? label.split(' (').first : label).last);
  await tester.pumpAndSettle();
  if (inDialog) {
    await tester.tap(find.text('Save').last);
    await tester.pumpAndSettle();
  }
}

const _inlineThumbnail =
    'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=';

void main() {
  for (final width in [320.0, 1024.0]) {
    testWidgets('group global controls by provider and keep single videos flat at $width', (tester) async {
      final sources = [pending('a'), pending('b'), pending('c')];
      final calls = <String>[];
      final registry = CapabilityRegistry(createAppCapabilityCodecs())
        ..bind(GopeedMethods.resolve, (input) {
          final id = input.req!.url.split('/').last;
          final result = example(count: 1)
            ..previewId = id
            ..extensionIdentity = id == 'c' ? 'other' : 'bili'
            ..extensionTitle = id == 'c' ? 'Other' : 'Bilibili';
          result.res.files.single.name = '$id.mp4';
          result.res.options = [Setting(name: 'dm', title: 'Danmaku', type: SettingType.boolean, value: false)];
          return result;
        })
        ..bind(GopeedMethods.updateResolveOptions, (input) {
          calls.add(input['previewId'] as String);
          expect(input['batch'], {'dm': true});
          return <String, dynamic>{
            'files': [
              <String, dynamic>{'index': 0, 'name': 'updated.mp4', 'size': 456},
            ],
          };
        });
      await open(tester, sources, registry, width: width);
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('resolve-check-folder:a')), findsNothing);
      expect(find.byKey(const ValueKey('resolve-tree-expand-toggle')), findsNothing);
      expect(find.text('Bilibili'), findsOneWidget);
      final toggle = find.byType(Switch);
      final picker = find.byKey(const ValueKey('resolve-options-folder:a'));
      expect(tester.getTopRight(toggle).dx, closeTo(tester.getTopRight(picker).dx, 1));
      expect(find.text('Danmaku'), findsOneWidget);
      expect(
        tester.getCenter(find.text('Danmaku')).dy,
        lessThan(tester.getCenter(find.byKey(const ValueKey('resolve-check-file:a:0'))).dy),
      );
      await tester.tap(find.text('Danmaku'));
      await tester.pump(const Duration(milliseconds: 200));
      await tester.pumpAndSettle();
      expect(calls, ['a', 'b']);
      expect(sources.last.downloadOptions.batch, isEmpty);
      await tester.tap(find.byKey(const ValueKey('resolve-option-provider')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 500));
      await tester.pump();
      await tester.tap(find.text('Other').last);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Danmaku'));
      await tester.pump(const Duration(milliseconds: 200));
      await tester.pumpAndSettle();
      expect(calls, ['a', 'b', 'c']);
    });
  }

  testWidgets(
    'a rejected batch keeps the selected quality and can be retried in place',
    (tester) async {
      final source = pending('video');
      final attempts = <CreateTaskBatch>[];
      final registry = CapabilityRegistry(createAppCapabilityCodecs())
        ..bind(GopeedMethods.resolve, (_) => example())
        ..bind(GopeedMethods.createTaskBatch, (batch) {
          attempts.add(batch);
          if (attempts.length == 1) throw StateError('directory unavailable');
          return CreateTaskBatchResult(taskIds: ['first', 'second']);
        });
      await open(tester, [source], registry, width: 1024);
      await tester.pumpAndSettle();
      await choose(tester, 'folder:video', '360P (2/2)');
      await choose(tester, 'file:video:1', '480P');
      final create = find.byKey(const ValueKey('resolve-create-button'));
      await tester.tap(create);
      await tester.pumpAndSettle();
      expect(source.createError, contains('directory unavailable'));
      expect(source.selected, {0, 1});
      expect(source.fileName(0), 'P1.360p.mp4');
      expect(source.fileName(1), 'P2.480p.mp4');
      await tester.tap(create);
      await tester.pumpAndSettle();
      expect(attempts, hasLength(2));
      expect(attempts.last.reqs!.map((item) => item.req!.extension!.options!['quality']), [360, 480]);
      expect(source.created, isTrue);
      expect(create, findsNothing);
    },
    variant: TargetPlatformVariant.only(TargetPlatform.macOS),
  );

  for (final width in [320.0, 390.0, 700.0]) {
    testWidgets(
      'edit video, HDR and audio together at $width',
      (tester) async {
        final source = pending('video');
        final result = example();
        final mode = Setting(
          name: 'mode',
          title: 'Content',
          type: SettingType.string,
          options: [
            Option(label: 'Video', value: 'video'),
            Option(label: 'Audio only', value: 'audio'),
          ],
        );
        final range = Setting(
          name: 'range',
          title: 'Dynamic range',
          type: SettingType.string,
          options: [
            Option(label: 'SDR', value: 'sdr'),
            Option(label: 'HDR 4K', value: 'hdr'),
          ],
        );
        result.res.options!.insertAll(0, [mode, range]);
        for (final (index, file) in result.res.files.indexed) {
          final video = Setting.fromJson(mode.toJson())..value = 'video';
          video.options!.last.fileName = 'P${index + 1}.m4a';
          final dynamicRange = Setting.fromJson(range.toJson())
            ..value = 'sdr'
            ..enabledWhen = {
              'mode': ['video'],
            };
          dynamicRange.options!.last.fileName = 'P${index + 1}.HDR.mp4';
          file.options!.single.enabledWhen = {
            'mode': ['video'],
            'range': ['sdr'],
          };
          file.options!.insertAll(0, [video, dynamicRange]);
        }
        final registry = CapabilityRegistry(createAppCapabilityCodecs())..bind(GopeedMethods.resolve, (_) => result);
        await open(tester, [source], registry, width: width);
        await tester.pumpAndSettle();
        Future<void> edit(String node, int control, String choice) async {
          final picker = find.byKey(ValueKey('resolve-options-$node'));
          await tester.tap(find.descendant(of: picker, matching: find.byKey(const ValueKey('more-options'))));
          await tester.pumpAndSettle();
          await tester.tap(find.byType(Select<int>).at(control));
          await tester.pump();
          await tester.pump(const Duration(milliseconds: 500));
          await tester.pump();
          await tester.tap(find.text(choice).last);
          await tester.pumpAndSettle();
        }

        await edit('folder:video', 0, 'Audio only');
        expect(find.byType(Select<int>), findsOneWidget);
        await tester.tap(find.text('Cancel').last);
        await tester.pumpAndSettle();
        expect(source.downloadOptions.batch, isEmpty);
        await edit('file:video:0', 1, 'HDR 4K');
        expect(find.byType(Select<int>), findsNWidgets(2));
        await tester.tap(find.text('Save'));
        await tester.pumpAndSettle();
        await edit('file:video:1', 0, 'Audio only');
        expect(find.byType(Select<int>), findsOneWidget);
        await tester.tap(find.text('Save'));
        await tester.pumpAndSettle();
        expect(source.fileName(1), 'P2.m4a');
        final items = source.creationItems();
        expect(items.first.req!.extension!.options, {'mode': 'video', 'range': 'hdr'});
        expect(items.last.req!.extension!.options, {'mode': 'audio'});
        expect(items.map((item) => item.opts!.name), ['P1.HDR.mp4', 'P2.m4a']);
        expect(tester.takeException(), isNull);
      },
      variant: TargetPlatformVariant.only(width < 600 ? TargetPlatform.android : TargetPlatform.macOS),
    );
  }

  testWidgets('desktop edits batch quality, per-file HDR and audio directly without selecting the row', (tester) async {
    final source = pending('video');
    final result = example();
    final audio = Setting(name: 'audioOnly', type: SettingType.boolean, title: 'Audio only', required: true);
    final range = Setting(
      name: 'range',
      type: SettingType.string,
      title: 'Dynamic range',
      options: [
        Option(label: 'SDR', value: 'sdr'),
        Option(label: 'HDR 4K', value: 'hdr'),
      ],
    );
    result.res.options!.insertAll(0, [audio, range]);
    for (final (i, file) in result.res.files.indexed) {
      final toggle = Setting.fromJson(audio.toJson())
        ..value = false
        ..options = [
          Option(label: 'Video', value: false),
          Option(label: 'Audio only', value: true, fileName: 'P${i + 1}.m4a'),
        ];
      final hdr = Setting.fromJson(range.toJson())
        ..value = 'sdr'
        ..enabledWhen = {
          'audioOnly': [false],
        };
      hdr.options!.last.fileName = 'P${i + 1}.HDR.mp4';
      file.options!.single.enabledWhen = {
        'range': ['sdr'],
        'audioOnly': [false],
      };
      file.options!.insertAll(0, [toggle, hdr]);
    }
    final registry = CapabilityRegistry(createAppCapabilityCodecs())..bind(GopeedMethods.resolve, (_) => result);
    await open(tester, [source], registry, width: 1024);
    await tester.pumpAndSettle();
    Finder controls(String row, Type type) => find.descendant(
      of: find.byKey(ValueKey('resolve-options-$row:video${row == "folder" ? "" : ":1"}')),
      matching: find.byType(type),
    );
    Future<void> select(Finder control, String label) async {
      await tester.tap(control);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 500));
      await tester.pump();
      expect(find.text('Follow Settings'), findsNothing);
      expect(find.text('File defaults'), findsNothing);
      await tester.tap(find.text(label).last);
      await tester.pumpAndSettle();
    }

    final selectors = controls('file', Select<int>);
    final toggle = controls('file', Switch);
    expect(selectors, findsNWidgets(2));
    expect(toggle, findsOneWidget);
    final position = tester.getRect(toggle).right;
    await select(controls('folder', Select<int>).last, '360P (2/2)');
    expect(source.fileName(0), 'P1.360p.mp4');
    await select(selectors.first, 'HDR 4K');
    expect(selectors, findsOneWidget);
    expect(source.fileName(1), 'P2.HDR.mp4');
    await tester.tap(toggle);
    await tester.pumpAndSettle();
    expect(selectors, findsNothing);
    expect(tester.getRect(toggle).right, position);
    expect(source.selected, {0, 1});
    expect(source.creationItems().last.req!.extension!.options, {'audioOnly': true});
    expect(source.fileName(1), 'P2.m4a');
    await tester.tap(toggle);
    await tester.pumpAndSettle();
    expect(source.fileName(1), 'P2.HDR.mp4');
    await select(selectors.first, 'SDR');
    expect(source.fileName(1), 'P2.360p.mp4');
    expect(tester.takeException(), isNull);
  });

  test('thumbnail strings round-trip in resolve results and stay out of download requests', () {
    const covers = ['https://example.org/poster.webp', _inlineThumbnail];
    final source = pending('video')
      ..result = example()
      ..selected.addAll([0, 1]);
    for (var i = 0; i < covers.length; i++) {
      source.files[i].thumbnail = covers[i];
    }
    final raw = source.result!.toJson();
    expect(raw['res']['files'][0]['thumbnail'], covers.first);
    expect(raw['res']['files'][1]['thumbnail'], covers.last);
    final files = ResolveResult.fromJson(raw).res.files;
    expect(files.map((file) => file.thumbnail), covers);
    expect(source.creationItems().map((item) => item.toJson()).toString(), isNot(contains('thumbnail')));
  });

  testWidgets('cover opens on hover or tap without changing selection and closes on scroll', (tester) async {
    final source = pending('video');
    final preview = example(count: 24);
    preview.res.files.first.thumbnail = _inlineThumbnail;
    final registry = CapabilityRegistry(createAppCapabilityCodecs())..bind(GopeedMethods.resolve, (_) => preview);
    await open(tester, [source], registry, width: 700);
    await tester.pumpAndSettle();
    final thumbnail = find.byType(Image).first;
    final provider = tester.widget<Image>(thumbnail).image;
    await tester.runAsync(() => precacheImage(provider, tester.element(thumbnail)));
    await tester.pumpAndSettle();
    final point = tester.getCenter(thumbnail);
    final panel = find.byKey(const ValueKey('resolve-cover-preview'));
    final mouse = await tester.createGesture(kind: PointerDeviceKind.mouse);
    await mouse.addPointer(location: Offset.zero);
    addTearDown(mouse.removePointer);
    await mouse.moveTo(point);
    await tester.pump(const Duration(milliseconds: 200));
    expect(panel, findsNothing);
    await tester.pump(const Duration(milliseconds: 30));
    expect(panel, findsOneWidget);
    expect(tester.getSize(panel).width, 320);
    expect(tester.getTopLeft(panel).dx, greaterThanOrEqualTo(12));
    await mouse.moveTo(Offset.zero);
    await tester.pump();
    expect(panel, findsNothing);
    await tester.tapAt(point);
    await tester.pump();
    expect(panel, findsOneWidget);
    expect(source.selected, hasLength(24));
    await tester.dragFrom(point, const Offset(0, -180));
    await tester.pumpAndSettle();
    expect(panel, findsNothing);
    expect(source.selected, hasLength(24));
  });

  testWidgets('a large inline thumbnail renders while a broken one leaves its file selectable', (tester) async {
    final source = pending('video');
    final preview = example();
    final png = Uint8List(256 * 1024)..setAll(0, base64Decode(_inlineThumbnail.split(',').last));
    preview.res.files.first.thumbnail = 'data:image/png;base64,${base64Encode(png)}';
    preview.res.files.last.thumbnail = 'data:image/png;base64,!';
    final registry = CapabilityRegistry(createAppCapabilityCodecs())..bind(GopeedMethods.resolve, (_) => preview);
    await open(tester, [source], registry, width: 700);
    await tester.pumpAndSettle();
    final images = tester.widgetList<Image>(find.byType(Image));
    expect(
      images.where((image) {
        final provider = image.image;
        return provider is ResizeImage && provider.imageProvider is MemoryImage;
      }),
      hasLength(1),
    );
    expect(source.selected, {0, 1});
    expect(source.creationItems(), hasLength(2));
    expect(tester.takeException(), isNull);
  });

  test('batch values, overrides and fallback create independent requests without mutating the preview', () {
    final source = pending('video')
      ..result = example(count: 3)
      ..selected.addAll([0, 1, 2]);
    source.downloadOptions.batch['quality'] = 360;
    source.downloadOptions.overrides[1] = {'quality': 480};
    expect(source.choices(2).fields.single.unavailable, isTrue);
    final items = planDownloads([source]).single.request.reqs!;
    expect(items.map((item) => item.opts!.name), ['P1.360p.mp4', 'P2.480p.mp4', 'P3.480p.mp4']);
    expect(items.map((item) => item.req!.extension!.options!['quality']), [360, 480, 480]);
    expect(items.first.opts!.size, 123);
    expect(items.first.req!.labels, {'provider': '1'});
    expect(items.first.req!.extra, {
      'header': {'User-Agent': 'UA'},
    });
    expect(items.first.req!.rawUrl, 'https://example.com/watch');
    expect(source.files.first.req!.extension!.options, {'quality': 480});
    expect(source.result!.toJson()['res']['files'][0]['options'][0]['options'][1]['fileName'], 'P1.360p.mp4');
    source.downloadOptions.overrides[0] = {'quality': '360'};
    expect(source.invalidSelection, isTrue);
    expect(() => source.creationItems(), throwsStateError);
    source.selected.remove(0);
    expect(source.invalidSelection, isFalse);
  });

  test('boolean changes keep the original file name and submit both true and false', () {
    final source = pending('video')
      ..result = example(count: 1)
      ..selected.add(0);
    final file = source.files.single;
    file.options = [Setting(name: 'subtitles', title: 'Include subtitles', type: SettingType.boolean, value: true)];
    file.req!.extension!.options = {'subtitles': true};
    for (final enabled in [false, true]) {
      source.downloadOptions.overrides[0] = {'subtitles': enabled};
      final task = source.creationItems().single;
      expect(task.opts!.name, file.name);
      expect(task.req!.extension!.options, {'subtitles': enabled});
    }
  });

  test('empty, false, zero and conditional multiselect values use the original JSON types', () {
    final source = pending('video')
      ..result = example(count: 1)
      ..selected.add(0);
    source.files.single.options!.addAll([
      Setting(name: 'amount', title: 'Amount', type: SettingType.number, value: 0),
      Setting(name: 'subs', title: 'Subtitles', type: SettingType.boolean, value: false),
      Setting(
        name: 'tracks',
        title: 'Tracks',
        type: SettingType.string,
        required: true,
        multiple: true,
        enabledWhen: {
          'subs': [true],
        },
        options: [
          Option(label: 'English', value: 'en'),
          Option(
            label: 'French',
            value: 'fr',
            enabledWhen: {
              'quality': [480],
            },
          ),
        ],
      ),
    ]);
    final input = source.downloadOptions.overrides[0] = {};
    expect(source.choices(0).values, {'quality': 480, 'amount': 0, 'subs': false});
    input['subs'] = true;
    expect(source.invalidSelection, isTrue);
    input['tracks'] = ['fr', 'fr'];
    expect(source.invalidSelection, isTrue);
    input['tracks'] = ['en', 'fr'];
    expect(source.creationItems().single.req!.extension!.options!['tracks'], ['en', 'fr']);
    input['quality'] = 360;
    expect(source.invalidSelection, isTrue);
    input['subs'] = false;
    expect(source.creationItems().single.req!.extension!.options!.containsKey('tracks'), isFalse);
  });

  for (final width in [320.0, 390.0, 700.0, 1024.0]) {
    testWidgets(
      'choose batch and per-file quality from the file tree at $width',
      (tester) async {
        final source = pending('video');
        CreateTaskBatch? submitted;
        final registry = CapabilityRegistry(createAppCapabilityCodecs())
          ..bind(GopeedMethods.resolve, (_) => example())
          ..bind(GopeedMethods.createTaskBatch, (batch) {
            submitted = batch;
            return CreateTaskBatchResult(taskIds: ['first', 'second']);
          });
        await open(tester, [source], registry, width: width);
        await tester.pumpAndSettle();
        expect(find.textContaining('123 B'), findsNWidgets(2));
        expect(tester.widget<Text>(find.byKey(const ValueKey('resolve-tree-selected-size'))).data, '246 B');
        await choose(tester, 'folder:video', '360P (2/2)');
        expect(source.fileName(0), 'P1.360p.mp4');
        expect(source.fileName(1), 'P2.360p.mp4');
        await choose(tester, 'file:video:1', '480P');
        expect(source.selected, {0, 1});
        final name = find.byKey(const ValueKey('resolve-tree-name-scroll-file:video:1'));
        final tooltip = tester.widget<AppTooltip>(find.descendant(of: name, matching: find.byType(AppTooltip)));
        expect(tooltip.message, 'P2.480p.mp4');
        await tester.tap(name);
        await tester.pumpAndSettle();
        expect(source.selected, {0});
        expect(find.byKey(const ValueKey('resolve-options-file:video:1')), findsNothing);
        await tester.tap(name);
        await tester.pumpAndSettle();
        expect(source.fileName(1), 'P2.480p.mp4');
        await choose(tester, 'file:video:1', '360P');
        expect(source.fileName(1), 'P2.360p.mp4');
        await choose(tester, 'file:video:1', '480P');
        await tester.tap(find.byKey(const ValueKey('resolve-create-button')));
        await tester.pumpAndSettle();
        expect(submitted!.reqs!.map((item) => item.req!.extension!.options!['quality']), [360, 480]);
        expect(submitted!.reqs!.last.opts!.name, 'P2.480p.mp4');
      },
      variant: TargetPlatformVariant.only(width < 600 ? TargetPlatform.android : TargetPlatform.macOS),
    );
  }

  testWidgets('resource-only toggle adds an XML download and preserves video selection on reorder', (tester) async {
    final source = pending('video');
    final result = example()..previewId = 'dm';
    result.res.options = [Setting(name: 'danmaku', title: 'Danmaku', type: SettingType.boolean, value: false)];
    for (final f in result.res.files) {
      f.options!.first.value = 480;
    }
    final original = result.res.files.map((f) => f.toJson()).toList();
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (_) => result)
      ..bind(GopeedMethods.updateResolveOptions, (input) {
        final enabled = input['batch']['danmaku'] as bool;
        return <String, dynamic>{
          'files': [],
          'previousIndexes': enabled ? [-1, 0, 1] : [1, 2],
          'res': <String, dynamic>{
            'name': 'Course',
            'options': [
              <String, dynamic>{'name': 'danmaku', 'title': 'Danmaku', 'type': 'boolean', 'value': enabled},
            ],
            'files': [
              if (enabled)
                <String, dynamic>{
                  'name': 'chat.xml',
                  'req': <String, dynamic>{'url': 'https://example.org/dm'},
                },
              ...original,
            ],
          },
        };
      });
    await open(tester, [source], registry, width: 1024);
    await tester.pumpAndSettle();
    await tester.tap(find.text('P2.480p.mp4'));
    await tester.pumpAndSettle();
    for (final enabled in [true, false]) {
      await tester.tap(find.text('Danmaku'));
      await tester.pump(const Duration(milliseconds: 200));
      await tester.pumpAndSettle();
      expect(source.previewError, isNull);
      expect(find.text('chat.xml'), enabled ? findsOneWidget : findsNothing);
      expect(source.selected, enabled ? {0, 1} : {0});
      expect(source.creationItems().last.req!.extension!.options!.containsKey('danmaku'), false);
    }
  });

  testWidgets('a refreshed preview updates the filename, size cell and selected total', (tester) async {
    final source = pending('video');
    final result = example()..previewId = 'session';
    result.res.files.last.options!.first.value = 480;
    for (final choice in result.res.files.first.options!.first.options!) {
      choice.fileName = null;
    }
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (_) => result)
      ..bind(
        GopeedMethods.updateResolveOptions,
        (input) => <String, dynamic>{
          'files': [
            <String, dynamic>{
              'index': 0,
              'name': 'preview.mp4',
              'size': 456,
              'sizeEstimated': true,
              'options': [
                <String, dynamic>{...result.res.files.first.options!.first.toJson(), 'value': 360},
              ],
            },
          ],
        },
      );
    await open(tester, [source], registry, width: 1024);
    await tester.pumpAndSettle();
    await choose(tester, 'file:video:0', '360P');
    await tester.pump(const Duration(milliseconds: 200));
    await tester.pumpAndSettle();
    expect(source.previewError, isNull);
    expect(source.files.first.size, 456);
    expect(source.creationItems().first.opts!.size, 456);
    expect(find.byKey(const ValueKey('resolve-tree-expand-toggle')), findsOneWidget);
    expect(find.byKey(const ValueKey('resolve-check-folder:video')), findsOneWidget);
    expect(find.text('preview.mp4'), findsOneWidget);
    expect(find.text('456 B'), findsOneWidget);
    expect(tester.widget<Text>(find.byKey(const ValueKey('resolve-tree-selected-size'))).data, '579 B');
  });

  testWidgets('a single file follows the quality unless it has been renamed manually', (tester) async {
    final source = pending('video');
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (_) => example(count: 1));
    await open(tester, [source], registry);
    await tester.pumpAndSettle();
    await choose(tester, 'file:video:0', '360P');
    final input = find.byKey(const ValueKey('resolve-rename-input'));
    String name() =>
        tester.widget<EditableText>(find.descendant(of: input, matching: find.byType(EditableText))).controller.text;
    expect(name(), 'P1.360p.mp4');
    await tester.enterText(input, 'mine.mp4');
    await choose(tester, 'file:video:0', '480P');
    expect(name(), 'mine.mp4');
  });

  testWidgets(
    'desktop keeps dropdowns visible and moves extra fields to More',
    (tester) async {
      final source = pending('video');
      final result = example();
      final languages = Setting(
        name: 'captions',
        title: 'Subtitles',
        type: SettingType.string,
        multiple: true,
        options: [
          Option(label: 'English', value: 'en'),
          Option(label: 'French', value: 'fr'),
        ],
      );
      result.res.options!.add(languages);
      for (final file in result.res.files) {
        file.options!.addAll([
          languages,
          Setting(name: 'prefix', title: 'Prefix', type: SettingType.string, value: 'Lesson'),
          Setting(name: 'start', title: 'Start', type: SettingType.number, value: 1),
        ]);
      }
      final registry = CapabilityRegistry(createAppCapabilityCodecs())..bind(GopeedMethods.resolve, (_) => result);
      await open(tester, [source], registry, width: 1200);
      await tester.pumpAndSettle();
      final row = find.byKey(const ValueKey('resolve-options-file:video:0'));
      final folder = find.byKey(const ValueKey('resolve-options-folder:video'));
      Finder dropdown(Finder parent) => find.descendant(of: parent, matching: find.byType(Select<List<Object>>));
      final more = find.descendant(of: row, matching: find.byKey(const ValueKey('more-options')));
      expect(tester.getSize(row).width, lessThanOrEqualTo(400));
      expect(find.descendant(of: row, matching: find.byIcon(Icons.tune)), findsOneWidget);
      expect(find.descendant(of: row, matching: find.byType(EditableText)), findsNothing);
      final height = tester.getSize(row).height;
      Future<void> tap(Finder item) async {
        await tester.tap(item);
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 500));
        await tester.pump();
      }

      Future<void> dismiss() async {
        await tester.tapAt(const Offset(8, 8));
        await tester.pumpAndSettle();
      }

      await tap(dropdown(folder));
      await tap(find.text('English (2/2)').last);
      await dismiss();
      await tap(dropdown(row));
      await tap(find.text('French').last);
      await tap(find.text('French').last);
      await tap(find.text('French').last);
      await dismiss();
      expect(source.selected, {0, 1});
      expect(source.choices(0).values['captions'], ['en', 'fr']);
      expect(source.choices(1).values['captions'], ['en']);
      expect(tester.getSize(row).height, height);
      await tester.tap(more);
      await tester.pumpAndSettle();
      final editor = find.byType(AlertDialog).last;
      expect(find.descendant(of: editor, matching: find.text('Prefix')), findsOneWidget);
      expect(find.descendant(of: editor, matching: find.text('Subtitles')), findsNothing);
      expect(find.descendant(of: editor, matching: find.text('Quality')), findsNothing);
      await tester.enterText(find.descendant(of: editor, matching: find.byType(EditableText)).last, '8');
      await tester.tap(find.text('Save').last);
      await tester.pumpAndSettle();
      expect(source.choices(0).values['start'], 8);
      expect(source.choices(1).values['start'], 1);
      await tap(dropdown(row));
      expect(find.text('Follow Settings'), findsNothing);
      await tap(find.text('French').last);
      await dismiss();
      expect(source.choices(0).values['captions'], ['en']);
      expect(tester.takeException(), isNull);
    },
    variant: TargetPlatformVariant.only(TargetPlatform.macOS),
  );

  testWidgets('edit dependent multi-select fields without toggling file selection', (tester) async {
    final source = pending('video');
    final result = example(count: 1);
    result.res.files.single.options!.addAll([
      Setting(name: 'subs', title: 'Subtitles', type: SettingType.boolean, value: true),
      Setting(
        name: 'languages',
        title: 'Languages',
        type: SettingType.string,
        multiple: true,
        required: true,
        enabledWhen: {
          'subs': [true],
        },
        options: [Option(label: 'English', value: 'en')],
      ),
    ]);
    final registry = CapabilityRegistry(createAppCapabilityCodecs())..bind(GopeedMethods.resolve, (_) => result);
    await open(tester, [source], registry, width: 390);
    await tester.pumpAndSettle();
    expect(source.invalidSelection, isTrue);
    await tester.tap(find.byKey(const ValueKey('resolve-options-file:video:0')));
    await tester.pumpAndSettle();
    await tester.tap(find.byType(Select<List<Object>>));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pump();
    await tester.tap(find.text('English').last);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    await tester.tapAt(const Offset(8, 8));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    expect(source.invalidSelection, isFalse);
    expect(source.creationItems().single.req!.extension!.options!['languages'], ['en']);
  });
}
