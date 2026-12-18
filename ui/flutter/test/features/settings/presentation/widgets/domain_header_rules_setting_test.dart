import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/features/settings/presentation/widgets/domain_header_rules_setting.dart';
import 'package:gopeed/shared/theme/app_component_themes.dart';
import 'package:gopeed/shared/theme/app_theme.dart';

void _noop(List<DomainHeaderRule> _) {}

Widget _wrap(Widget child) => shad.ShadcnApp(
  theme: AppTheme.light(),
  materialTheme: AppTheme.materialLight(),
  home: AppComponentThemes(child: Center(child: child)),
);

void main() {
  testWidgets('adds a domain header rule with multiple headers', (WidgetTester tester) async {
    var rules = const <DomainHeaderRule>[];
    await tester.pumpWidget(_wrap(DomainHeaderRulesControl(rules: rules, onChanged: (next) => rules = next)));
    expect(find.byKey(const ValueKey('domain-header-rules-empty')), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('add-domain-header-rule')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const ValueKey('domain-header-rule-domain')), '*.example.org');
    await tester.enterText(find.byKey(const ValueKey('domain-header-rule-header-name-0')), 'User-Agent');
    await tester.enterText(find.byKey(const ValueKey('domain-header-rule-header-value-0')), 'UA/1.0');
    await tester.tap(find.byKey(const ValueKey('add-domain-header-rule-header')));
    await tester.pump();
    await tester.enterText(find.byKey(const ValueKey('domain-header-rule-header-name-1')), 'Referer');
    await tester.enterText(find.byKey(const ValueKey('domain-header-rule-header-value-1')), 'https://example.org');
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();

    expect(rules, hasLength(1));
    expect(rules.single.domain, '*.example.org');
    expect(rules.single.headers, {'User-Agent': 'UA/1.0', 'Referer': 'https://example.org'});
  });

  testWidgets('rejects a malformed domain without emitting a rule', (WidgetTester tester) async {
    var changed = false;
    await tester.pumpWidget(_wrap(DomainHeaderRulesControl(rules: const [], onChanged: (_) => changed = true)));
    await tester.tap(find.byKey(const ValueKey('add-domain-header-rule')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const ValueKey('domain-header-rule-domain')), 'https://example.org/path');
    await tester.tap(find.text('Save'));
    await tester.pump();

    expect(find.text('Enter a domain like example.com or *.example.org'), findsOneWidget);
    expect(changed, isFalse);
  });

  testWidgets('rejects a wildcard IP and a control character in header values', (WidgetTester tester) async {
    var rules = const <DomainHeaderRule>[];
    await tester.pumpWidget(_wrap(DomainHeaderRulesControl(rules: rules, onChanged: (next) => rules = next)));
    await tester.tap(find.byKey(const ValueKey('add-domain-header-rule')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const ValueKey('domain-header-rule-domain')), '*.1.2.3.4');
    await tester.enterText(find.byKey(const ValueKey('domain-header-rule-header-name-0')), 'Referer');
    await tester.enterText(find.byKey(const ValueKey('domain-header-rule-header-value-0')), 'https://example.org');
    await tester.tap(find.text('Save'));
    await tester.pump();
    expect(find.text('Enter a domain like example.com or *.example.org'), findsOneWidget);
    expect(rules, isEmpty);

    await tester.enterText(find.byKey(const ValueKey('domain-header-rule-domain')), 'example.org');
    await tester.enterText(
      find.byKey(const ValueKey('domain-header-rule-header-value-0')),
      'https://example.org\u0001',
    );
    await tester.tap(find.text('Save'));
    await tester.pump();
    expect(find.text('Header value must be a single line'), findsOneWidget);
    expect(rules, isEmpty);
  });

  testWidgets('duplicate domains render without colliding row keys', (WidgetTester tester) async {
    final rules = [
      DomainHeaderRule(domain: 'example.org', headers: {'Referer': 'https://a.example.org'}),
      DomainHeaderRule(domain: 'example.org', headers: {'Referer': 'https://b.example.org'}),
    ];
    await tester.pumpWidget(_wrap(DomainHeaderRulesControl(rules: rules, onChanged: _noop)));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.byKey(const ValueKey('domain-header-rule-0-example.org')), findsOneWidget);
    expect(find.byKey(const ValueKey('domain-header-rule-1-example.org')), findsOneWidget);
  });

  test('config json round trip keeps domain header rules', () {
    final config = DownloaderConfig(
      domainHeaderRules: [
        DomainHeaderRule(domain: 'example.com', headers: {'Authorization': 'Bearer token'}),
      ],
    );
    final decoded = DownloaderConfig.fromJson(config.toJson());
    expect(decoded.domainHeaderRules, hasLength(1));
    expect(decoded.domainHeaderRules.single.domain, 'example.com');
    expect(decoded.domainHeaderRules.single.headers, {'Authorization': 'Bearer token'});
  });
}
