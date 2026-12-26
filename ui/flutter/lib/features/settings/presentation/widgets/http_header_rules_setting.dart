import 'package:flutter/material.dart' show Divider, Icons;
import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import '../../../../api/model/downloader_config.dart';
import '../../../../core/utils/breakpoints.dart';
import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_dialog.dart';
import '../../../../shared/widgets/app_http_headers_editor.dart';
import '../../../../shared/widgets/app_primary_button.dart';
import '../../../../shared/widgets/app_text_field.dart';

final _hostLabelPattern = RegExp(r'^[a-z0-9_-]+$');
final _headerNamePattern = RegExp(r"^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$");
final _portDigitsPattern = RegExp(r'^\d+$');

bool _hasControlOrSpace(String value) {
  for (final unit in value.codeUnits) {
    if (unit <= 0x20 || unit == 0x7f) return true;
  }
  return false;
}

bool _isIpv4Literal(String host) {
  final parts = host.split('.');
  if (parts.length != 4) return false;
  for (final part in parts) {
    if (!RegExp(r'^(0|[1-9]\d{0,2})$').hasMatch(part)) return false;
    if (int.parse(part) > 255) return false;
  }
  return true;
}

bool _isIpv6Literal(String host) {
  if (!host.contains(':') || !RegExp(r'^[0-9a-fA-F:.]+$').hasMatch(host)) return false;
  try {
    Uri.parse('http://[$host]/');
    return true;
  } on FormatException {
    return false;
  }
}

bool _isValidPort(String port) {
  if (port == '*') return true;
  if (!_portDigitsPattern.hasMatch(port)) return false;
  final value = int.tryParse(port);
  return value != null && value >= 1 && value <= 65535;
}

bool _isValidHostname(String host) {
  if (host.isEmpty || host.length > 253) return false;
  for (final label in host.split('.')) {
    if (label.isEmpty || label.length > 63) return false;
    if (label.startsWith('-') || label.endsWith('-')) return false;
    if (!_hostLabelPattern.hasMatch(label)) return false;
  }
  return true;
}

bool _isValidPatternAuthority(String authority, {required bool allowCatchAll}) {
  if (authority.isEmpty || _hasControlOrSpace(authority)) return false;
  var host = authority;
  String? port;
  if (host.startsWith('[')) {
    final close = host.indexOf(']');
    if (close < 0) return false;
    final rest = host.substring(close + 1);
    if (rest.isNotEmpty) {
      if (!rest.startsWith(':')) return false;
      port = rest.substring(1);
    }
    host = host.substring(1, close);
  } else {
    final colon = host.indexOf(':');
    if (colon >= 0) {
      if (host.indexOf(':', colon + 1) >= 0) return false;
      port = host.substring(colon + 1);
      host = host.substring(0, colon);
    }
  }
  if (port != null && !_isValidPort(port)) return false;
  host = host.toLowerCase();
  if (host == '*') return allowCatchAll;
  if (host.startsWith('*.')) {
    final base = host.substring(2);
    if (base.isEmpty || _isIpv4Literal(base) || _isIpv6Literal(base)) return false;
    return _isValidHostname(base);
  }
  if (host.contains('*')) return false;
  if (_isIpv4Literal(host) || _isIpv6Literal(host)) return true;
  return _isValidHostname(host);
}

bool _isValidHeaderValue(String value) {
  for (final unit in value.codeUnits) {
    if (unit == 0x09) continue;
    if (unit < 0x20 || unit == 0x7f) return false;
  }
  return true;
}

bool _isValidHTTPMatchPattern(String raw) {
  final pattern = raw.trim();
  if (pattern.isEmpty) return false;
  final schemeIndex = pattern.indexOf('://');
  if (schemeIndex >= 0) {
    final scheme = pattern.substring(0, schemeIndex).toLowerCase();
    if (scheme != '*' && scheme != 'http' && scheme != 'https') return false;
    final rest = pattern.substring(schemeIndex + 3);
    if (rest.isEmpty) return false;
    final slash = rest.indexOf('/');
    final authority = slash < 0 ? rest : rest.substring(0, slash);
    final path = slash < 0 ? '' : rest.substring(slash + 1);
    if (!_isValidPatternAuthority(authority, allowCatchAll: true)) return false;
    return !_hasControlOrSpace(path);
  }
  if (pattern.contains(RegExp(r'[/?#@]')) || _hasControlOrSpace(pattern)) return false;
  return _isValidPatternAuthority(pattern, allowCatchAll: false);
}

class HttpHeaderRulesControl extends StatelessWidget {
  const HttpHeaderRulesControl({super.key, required this.rules, required this.onChanged});

  final List<HttpHeaderRule> rules;
  final ValueChanged<List<HttpHeaderRule>> onChanged;

  @override
  Widget build(BuildContext context) {
    final desktop = MediaQuery.sizeOf(context).width >= Breakpoints.mobile;
    final palette = AppPalette.of(context);

    Future<void> edit([HttpHeaderRule? rule]) async {
      final result = await showHttpHeaderRuleDialog(context, rule: rule);
      if (result == null) return;
      final next = List<HttpHeaderRule>.from(rules);
      if (rule == null) {
        next.add(result);
      } else {
        final index = next.indexOf(rule);
        if (index < 0) return;
        next[index] = result;
      }
      onChanged(next);
    }

    Future<void> remove(HttpHeaderRule rule) async {
      final confirmed = await _confirmDeleteHttpHeaderRule(context, rule.pattern);
      if (!confirmed) return;
      onChanged(List<HttpHeaderRule>.from(rules)..remove(rule));
    }

    void move(int index, int offset) {
      final target = index + offset;
      if (target < 0 || target >= rules.length) return;
      final next = List<HttpHeaderRule>.from(rules);
      final rule = next.removeAt(index);
      next.insert(target, rule);
      onChanged(next);
    }

    return SizedBox(
      key: const ValueKey('http-header-rules-editor'),
      width: desktop ? AppDesignTokens.settingsFormControlWidth : double.infinity,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (rules.isEmpty)
            Text(
              context.l10n.httpHeaderRulesEmpty,
              key: const ValueKey('http-header-rules-empty'),
              style: TextStyle(color: palette.textSecondary, fontSize: 12),
            )
          else
            Text(
              context.l10n.httpHeaderRulesOrderHint,
              key: const ValueKey('http-header-rules-order-hint'),
              style: TextStyle(color: palette.textSecondary, fontSize: 12),
            ),
          for (var index = 0; index < rules.length; index++) ...[
            if (index > 0)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Divider(color: palette.border),
              ),
            _HttpHeaderRuleRow(
              index: index,
              rule: rules[index],
              canMoveUp: index > 0,
              canMoveDown: index < rules.length - 1,
              onMoveUp: () => move(index, -1),
              onMoveDown: () => move(index, 1),
              onEdit: () => edit(rules[index]),
              onDelete: () => remove(rules[index]),
            ),
          ],
          if (rules.isNotEmpty) const SizedBox(height: 10),
          Align(
            alignment: desktop ? Alignment.centerRight : Alignment.centerLeft,
            child: shad.SecondaryButton(
              key: const ValueKey('add-http-header-rule'),
              onPressed: () => edit(),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Icon(Icons.add, size: 17),
                  const SizedBox(width: AppDesignTokens.space8),
                  Flexible(child: Text(context.l10n.add)),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _HttpHeaderRuleRow extends StatelessWidget {
  const _HttpHeaderRuleRow({
    required this.index,
    required this.rule,
    required this.canMoveUp,
    required this.canMoveDown,
    required this.onMoveUp,
    required this.onMoveDown,
    required this.onEdit,
    required this.onDelete,
  });

  final int index;
  final HttpHeaderRule rule;
  final bool canMoveUp;
  final bool canMoveDown;
  final VoidCallback onMoveUp;
  final VoidCallback onMoveDown;
  final VoidCallback onEdit;
  final VoidCallback onDelete;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final names = rule.headers.keys.toList()..sort((a, b) => a.toLowerCase().compareTo(b.toLowerCase()));
    final summary = names.join(', ');
    return Row(
      key: ValueKey('http-header-rule-$index-${rule.pattern}'),
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                rule.pattern,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(color: palette.textPrimary, fontSize: 13, fontWeight: FontWeight.w700),
              ),
              if (summary.isNotEmpty) ...[
                const SizedBox(height: 3),
                Text(
                  summary,
                  key: const ValueKey('http-header-rule-summary'),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: palette.textSecondary, fontSize: 12),
                ),
              ],
            ],
          ),
        ),
        const SizedBox(width: 8),
        shad.GhostButton(
          key: ValueKey('move-up-http-header-rule-$index-${rule.pattern}'),
          density: shad.ButtonDensity.icon,
          onPressed: canMoveUp ? onMoveUp : null,
          child: Icon(Icons.arrow_upward, size: 17, semanticLabel: context.l10n.moveRuleUp),
        ),
        shad.GhostButton(
          key: ValueKey('move-down-http-header-rule-$index-${rule.pattern}'),
          density: shad.ButtonDensity.icon,
          onPressed: canMoveDown ? onMoveDown : null,
          child: Icon(Icons.arrow_downward, size: 17, semanticLabel: context.l10n.moveRuleDown),
        ),
        shad.GhostButton(
          key: ValueKey('edit-http-header-rule-$index-${rule.pattern}'),
          density: shad.ButtonDensity.icon,
          onPressed: onEdit,
          child: const Icon(Icons.edit_outlined, size: 17),
        ),
        shad.GhostButton(
          key: ValueKey('delete-http-header-rule-$index-${rule.pattern}'),
          density: shad.ButtonDensity.icon,
          onPressed: onDelete,
          child: const Icon(Icons.delete_outline, size: 17),
        ),
      ],
    );
  }
}

Future<HttpHeaderRule?> showHttpHeaderRuleDialog(BuildContext context, {HttpHeaderRule? rule}) async {
  final patternController = TextEditingController(text: rule?.pattern ?? '');
  final headersController = AppHttpHeadersController(headers: rule?.headers);
  String? validationMessage;

  final overlay = showAppDialog<HttpHeaderRule?>(
    context: context,
    barrierDismissable: false,
    builder: (dialogContext) => StatefulBuilder(
      builder: (dialogContext, setDialogState) {
        final palette = AppPalette.of(dialogContext);

        void submit() {
          final pattern = patternController.text.trim();
          if (pattern.isEmpty) {
            setDialogState(
              () => validationMessage = dialogContext.l10n.fieldRequired(dialogContext.l10n.httpHeaderMatchPattern),
            );
            return;
          }
          if (!_isValidHTTPMatchPattern(pattern)) {
            setDialogState(() => validationMessage = dialogContext.l10n.httpHeaderRuleInvalidPattern);
            return;
          }
          final headers = <String, String>{};
          final seen = <String>{};
          for (final entry in headersController.toEntries()) {
            final name = entry.key;
            final value = entry.value;
            if (name.isEmpty) {
              setDialogState(
                () => validationMessage = dialogContext.l10n.fieldRequired(dialogContext.l10n.httpHeaderName),
              );
              return;
            }
            if (!_headerNamePattern.hasMatch(name)) {
              setDialogState(() => validationMessage = dialogContext.l10n.httpHeaderRuleNameInvalid);
              return;
            }
            if (!_isValidHeaderValue(value)) {
              setDialogState(() => validationMessage = dialogContext.l10n.httpHeaderRuleValueInvalid);
              return;
            }
            if (!seen.add(name.toLowerCase())) {
              setDialogState(() => validationMessage = dialogContext.l10n.httpHeaderRuleDuplicateName);
              return;
            }
            headers[name] = value;
          }
          if (headers.isEmpty) {
            setDialogState(() => validationMessage = dialogContext.l10n.fieldRequired(dialogContext.l10n.httpHeaders));
            return;
          }
          shad.closeOverlay(dialogContext, HttpHeaderRule(pattern: pattern, headers: headers));
        }

        return shad.AlertDialog(
          barrierColor: shad.Colors.transparent,
          title: Text(rule == null ? dialogContext.l10n.addHttpHeaderRule : dialogContext.l10n.editHttpHeaderRule),
          content: SizedBox(
            key: const ValueKey('http-header-rule-dialog'),
            width: (MediaQuery.sizeOf(dialogContext).width - 64).clamp(260.0, 460.0),
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    dialogContext.l10n.httpHeaderMatchPattern,
                    style: TextStyle(color: palette.textSecondary, fontSize: 12),
                  ),
                  const SizedBox(height: 6),
                  AppTextField(
                    key: const ValueKey('http-header-rule-pattern'),
                    controller: patternController,
                    hintText: dialogContext.l10n.httpHeaderMatchPatternHint,
                  ),
                  const SizedBox(height: 14),
                  AppHttpHeadersEditor(
                    controller: headersController,
                    label: dialogContext.l10n.httpHeaders,
                    keyPrefix: 'http-header-rule-header',
                    stacked: true,
                  ),
                  if (validationMessage != null) ...[
                    const SizedBox(height: 8),
                    Text(validationMessage!, style: TextStyle(color: palette.error, fontSize: 12)),
                  ],
                ],
              ),
            ),
          ),
          actions: [
            shad.SecondaryButton(
              onPressed: () => shad.closeOverlay(dialogContext),
              child: Text(dialogContext.l10n.cancel),
            ),
            AppPrimaryButton(onPressed: submit, child: Text(dialogContext.l10n.save)),
          ],
        );
      },
    ),
  );

  try {
    return await overlay.future;
  } finally {
    await WidgetsBinding.instance.endOfFrame;
    patternController.dispose();
    headersController.dispose();
  }
}

Future<bool> _confirmDeleteHttpHeaderRule(BuildContext context, String pattern) async {
  final overlay = showAppDialog<bool>(
    context: context,
    barrierDismissable: false,
    builder: (dialogContext) => shad.AlertDialog(
      barrierColor: shad.Colors.transparent,
      title: Text(dialogContext.l10n.delete),
      content: Text(dialogContext.l10n.confirmDeleteNamed(pattern)),
      actions: [
        shad.SecondaryButton(
          onPressed: () => shad.closeOverlay(dialogContext, false),
          child: Text(dialogContext.l10n.cancel),
        ),
        shad.DestructiveButton(
          onPressed: () => shad.closeOverlay(dialogContext, true),
          child: Text(dialogContext.l10n.delete),
        ),
      ],
    ),
  );
  return await overlay.future ?? false;
}
