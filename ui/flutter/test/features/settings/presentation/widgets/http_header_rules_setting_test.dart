import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/features/settings/presentation/widgets/http_header_rules_setting.dart';
import 'package:gopeed/shared/theme/app_component_themes.dart';
import 'package:gopeed/shared/theme/app_theme.dart';

void _noop(List<HttpHeaderRule> _) {}

Widget _wrap(Widget child) => shad.ShadcnApp(
  theme: AppTheme.light(),
  materialTheme: AppTheme.materialLight(),
  home: AppComponentThemes(child: Center(child: child)),
);

void main() {
  testWidgets('adds an HTTP header rule with multiple headers', (WidgetTester tester) async {
    var rules = const <HttpHeaderRule>[];
    await tester.pumpWidget(_wrap(HttpHeaderRulesControl(rules: rules, onChanged: (next) => rules = next)));
    expect(find.byKey(const ValueKey('http-header-rules-empty')), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('add-http-header-rule')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-pattern')), '*.example.org');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-name-0')), 'User-Agent');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-value-0')), 'UA/1.0');
    await tester.tap(find.byKey(const ValueKey('http-header-rule-header-add')));
    await tester.pump();
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-name-1')), 'Referer');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-value-1')), 'https://example.org');
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();

    expect(rules, hasLength(1));
    expect(rules.single.pattern, '*.example.org');
    expect(rules.single.headers, {'User-Agent': 'UA/1.0', 'Referer': 'https://example.org'});
  });

  testWidgets('accepts shorthand origin and full patterns', (WidgetTester tester) async {
    var rules = const <HttpHeaderRule>[];
    await tester.pumpWidget(
      _wrap(
        StatefulBuilder(
          builder: (context, setState) =>
              HttpHeaderRulesControl(rules: rules, onChanged: (next) => setState(() => rules = next)),
        ),
      ),
    );

    Future<void> addRule(String pattern, String value) async {
      await tester.tap(find.byKey(const ValueKey('add-http-header-rule')));
      await tester.pumpAndSettle();
      await tester.enterText(find.byKey(const ValueKey('http-header-rule-pattern')), pattern);
      await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-name-0')), 'X-Test');
      await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-value-0')), value);
      await tester.tap(find.text('Save'));
      await tester.pumpAndSettle();
    }

    await addRule('example.org', '1');
    await addRule('https://example.org', '2');
    await addRule('https://example.org:8443/files/*.zip', '3');

    expect(rules.map((rule) => rule.pattern).toList(), [
      'example.org',
      'https://example.org',
      'https://example.org:8443/files/*.zip',
    ]);
  });

  testWidgets('rejects a malformed match pattern without emitting a rule', (WidgetTester tester) async {
    var changed = false;
    await tester.pumpWidget(_wrap(HttpHeaderRulesControl(rules: const [], onChanged: (_) => changed = true)));
    await tester.tap(find.byKey(const ValueKey('add-http-header-rule')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-pattern')), 'example.org/path');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-name-0')), 'Referer');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-value-0')), 'https://example.org');
    await tester.tap(find.text('Save'));
    await tester.pump();

    expect(find.text('Enter a pattern like example.com, *.example.com or https://example.com'), findsOneWidget);
    expect(changed, isFalse);
  });

  testWidgets('rejects a wildcard IP and a control character in header values', (WidgetTester tester) async {
    var rules = const <HttpHeaderRule>[];
    await tester.pumpWidget(_wrap(HttpHeaderRulesControl(rules: rules, onChanged: (next) => rules = next)));
    await tester.tap(find.byKey(const ValueKey('add-http-header-rule')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-pattern')), '*.1.2.3.4');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-name-0')), 'Referer');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-value-0')), 'https://example.org');
    await tester.tap(find.text('Save'));
    await tester.pump();
    expect(find.text('Enter a pattern like example.com, *.example.com or https://example.com'), findsOneWidget);
    expect(rules, isEmpty);

    await tester.enterText(find.byKey(const ValueKey('http-header-rule-pattern')), 'example.org');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-value-0')), 'https://example.org\u0001');
    await tester.tap(find.text('Save'));
    await tester.pump();
    expect(find.text('Header value must be a single line'), findsOneWidget);
    expect(rules, isEmpty);
  });

  testWidgets('rejects case-insensitive duplicate header names before mapping rows', (WidgetTester tester) async {
    var changed = false;
    await tester.pumpWidget(_wrap(HttpHeaderRulesControl(rules: const [], onChanged: (_) => changed = true)));
    await tester.tap(find.byKey(const ValueKey('add-http-header-rule')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-pattern')), 'example.org');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-name-0')), 'Cookie');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-value-0')), 'a=1');
    await tester.tap(find.byKey(const ValueKey('http-header-rule-header-add')));
    await tester.pump();
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-name-1')), 'cookie');
    await tester.enterText(find.byKey(const ValueKey('http-header-rule-header-value-1')), 'b=2');
    await tester.tap(find.text('Save'));
    await tester.pump();

    expect(find.text('Duplicate header name'), findsOneWidget);
    expect(changed, isFalse);
  });

  testWidgets('list summary shows header names without values', (WidgetTester tester) async {
    final rules = [
      HttpHeaderRule(
        pattern: '*.example.org',
        headers: {'Cookie': 'session=secret-cookie', 'Authorization': 'Bearer secret-token'},
      ),
    ];
    await tester.pumpWidget(_wrap(HttpHeaderRulesControl(rules: rules, onChanged: _noop)));
    await tester.pumpAndSettle();

    expect(find.text('Authorization, Cookie'), findsOneWidget);
    expect(find.textContaining('secret-cookie'), findsNothing);
    expect(find.textContaining('secret-token'), findsNothing);
  });

  testWidgets('rules can be reordered from the list', (WidgetTester tester) async {
    var rules = [
      HttpHeaderRule(pattern: 'first.example.org', headers: {'X-First': '1'}),
      HttpHeaderRule(pattern: 'second.example.org', headers: {'X-Second': '2'}),
    ];
    await tester.pumpWidget(
      _wrap(
        StatefulBuilder(
          builder: (context, setState) =>
              HttpHeaderRulesControl(rules: rules, onChanged: (next) => setState(() => rules = next)),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('http-header-rules-order-hint')), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('move-down-http-header-rule-0-first.example.org')));
    await tester.pumpAndSettle();
    expect(rules.map((rule) => rule.pattern).toList(), ['second.example.org', 'first.example.org']);

    await tester.tap(find.byKey(const ValueKey('move-up-http-header-rule-1-first.example.org')));
    await tester.pumpAndSettle();
    expect(rules.map((rule) => rule.pattern).toList(), ['first.example.org', 'second.example.org']);
  });

  testWidgets('duplicate patterns render without colliding row keys', (WidgetTester tester) async {
    final rules = [
      HttpHeaderRule(pattern: 'example.org', headers: {'Referer': 'https://a.example.org'}),
      HttpHeaderRule(pattern: 'example.org', headers: {'Referer': 'https://b.example.org'}),
    ];
    await tester.pumpWidget(_wrap(HttpHeaderRulesControl(rules: rules, onChanged: _noop)));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.byKey(const ValueKey('http-header-rule-0-example.org')), findsOneWidget);
    expect(find.byKey(const ValueKey('http-header-rule-1-example.org')), findsOneWidget);
  });

  test('config json round trip keeps HTTP header rules', () {
    final config = DownloaderConfig(
      httpHeaderRules: [
        HttpHeaderRule(pattern: 'https://example.com/files/*', headers: {'Authorization': 'Bearer token'}),
      ],
    );
    final decoded = DownloaderConfig.fromJson(config.toJson());
    expect(decoded.httpHeaderRules, hasLength(1));
    expect(decoded.httpHeaderRules.single.pattern, 'https://example.com/files/*');
    expect(decoded.httpHeaderRules.single.headers, {'Authorization': 'Bearer token'});
  });
}
