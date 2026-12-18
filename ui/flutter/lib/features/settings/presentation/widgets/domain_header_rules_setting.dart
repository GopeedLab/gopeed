import 'package:flutter/material.dart' show Divider, Icons;
import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import '../../../../api/model/downloader_config.dart';
import '../../../../core/utils/breakpoints.dart';
import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_dialog.dart';
import '../../../../shared/widgets/app_primary_button.dart';
import '../../../../shared/widgets/app_text_field.dart';

final _domainLabelPattern = RegExp(r'^[a-z0-9_-]+$');
final _headerNamePattern = RegExp(r"^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$");

bool _isIpv4Literal(String domain) {
  final parts = domain.split('.');
  if (parts.length != 4) return false;
  for (final part in parts) {
    if (!RegExp(r'^(0|[1-9]\d{0,2})$').hasMatch(part)) return false;
    if (int.parse(part) > 255) return false;
  }
  return true;
}

bool _isIpv6Literal(String domain) {
  try {
    Uri.parse('http://[$domain]/');
    return true;
  } on FormatException {
    return false;
  }
}

bool _isValidHeaderValue(String value) {
  for (final unit in value.codeUnits) {
    if (unit == 0x09) continue;
    if (unit < 0x20 || unit == 0x7f) return false;
  }
  return true;
}

bool _isValidDomainRule(String raw) {
  var domain = raw.trim().toLowerCase();
  if (domain.endsWith('.')) {
    domain = domain.substring(0, domain.length - 1);
  }
  if (domain.isEmpty) return false;
  var wildcard = false;
  if (domain.startsWith('*.')) {
    wildcard = true;
    domain = domain.substring(2);
  }
  if (domain.isEmpty || domain.contains(RegExp(r'[\s/*?#@\[\]]'))) return false;
  if (domain.contains(':')) {
    return !wildcard && _isIpv6Literal(domain);
  }
  if (_isIpv4Literal(domain)) return !wildcard;
  if (domain.length > 253) return false;
  for (final label in domain.split('.')) {
    if (label.isEmpty || label.length > 63) return false;
    if (label.startsWith('-') || label.endsWith('-')) return false;
    if (!_domainLabelPattern.hasMatch(label)) return false;
  }
  return true;
}

class DomainHeaderRulesControl extends StatelessWidget {
  const DomainHeaderRulesControl({super.key, required this.rules, required this.onChanged});

  final List<DomainHeaderRule> rules;
  final ValueChanged<List<DomainHeaderRule>> onChanged;

  @override
  Widget build(BuildContext context) {
    final desktop = MediaQuery.sizeOf(context).width >= Breakpoints.mobile;
    final palette = AppPalette.of(context);

    Future<void> edit([DomainHeaderRule? rule]) async {
      final result = await showDomainHeaderRuleDialog(context, rule: rule);
      if (result == null) return;
      final next = List<DomainHeaderRule>.from(rules);
      if (rule == null) {
        next.add(result);
      } else {
        final index = next.indexOf(rule);
        if (index < 0) return;
        next[index] = result;
      }
      onChanged(next);
    }

    Future<void> remove(DomainHeaderRule rule) async {
      final confirmed = await _confirmDeleteDomainHeaderRule(context, rule.domain);
      if (!confirmed) return;
      onChanged(List<DomainHeaderRule>.from(rules)..remove(rule));
    }

    return SizedBox(
      key: const ValueKey('domain-header-rules-editor'),
      width: desktop ? AppDesignTokens.settingsFormControlWidth : double.infinity,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (rules.isEmpty)
            Text(
              context.l10n.domainHeaderRulesEmpty,
              key: const ValueKey('domain-header-rules-empty'),
              style: TextStyle(color: palette.textSecondary, fontSize: 12),
            ),
          for (var index = 0; index < rules.length; index++) ...[
            if (index > 0)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Divider(color: palette.border),
              ),
            _DomainHeaderRuleRow(
              index: index,
              rule: rules[index],
              onEdit: () => edit(rules[index]),
              onDelete: () => remove(rules[index]),
            ),
          ],
          if (rules.isNotEmpty) const SizedBox(height: 10),
          Align(
            alignment: desktop ? Alignment.centerRight : Alignment.centerLeft,
            child: shad.SecondaryButton(
              key: const ValueKey('add-domain-header-rule'),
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

class _DomainHeaderRuleRow extends StatelessWidget {
  const _DomainHeaderRuleRow({required this.index, required this.rule, required this.onEdit, required this.onDelete});

  final int index;
  final DomainHeaderRule rule;
  final VoidCallback onEdit;
  final VoidCallback onDelete;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final entries = rule.headers.entries.toList()..sort((a, b) => a.key.compareTo(b.key));
    final summary = entries.map((entry) => '${entry.key}: ${entry.value}').join('; ');
    return Row(
      key: ValueKey('domain-header-rule-$index-${rule.domain}'),
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                rule.domain,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(color: palette.textPrimary, fontSize: 13, fontWeight: FontWeight.w700),
              ),
              if (summary.isNotEmpty) ...[
                const SizedBox(height: 3),
                Text(
                  summary,
                  key: const ValueKey('domain-header-rule-summary'),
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
          key: ValueKey('edit-domain-header-rule-$index-${rule.domain}'),
          density: shad.ButtonDensity.icon,
          onPressed: onEdit,
          child: const Icon(Icons.edit_outlined, size: 17),
        ),
        shad.GhostButton(
          key: ValueKey('delete-domain-header-rule-$index-${rule.domain}'),
          density: shad.ButtonDensity.icon,
          onPressed: onDelete,
          child: const Icon(Icons.delete_outline, size: 17),
        ),
      ],
    );
  }
}

class _HeaderDraft {
  _HeaderDraft({String key = '', String value = ''})
    : keyController = TextEditingController(text: key),
      valueController = TextEditingController(text: value);

  final TextEditingController keyController;
  final TextEditingController valueController;

  void dispose() {
    keyController.dispose();
    valueController.dispose();
  }
}

Future<DomainHeaderRule?> showDomainHeaderRuleDialog(BuildContext context, {DomainHeaderRule? rule}) async {
  final domainController = TextEditingController(text: rule?.domain ?? '');
  final entries = (rule?.headers.entries.toList() ?? <MapEntry<String, String>>[])
    ..sort((a, b) => a.key.compareTo(b.key));
  final drafts = entries.isEmpty
      ? [_HeaderDraft()]
      : [for (final entry in entries) _HeaderDraft(key: entry.key, value: entry.value)];
  final retiredDrafts = <_HeaderDraft>[];
  String? validationMessage;

  final overlay = showAppDialog<DomainHeaderRule?>(
    context: context,
    barrierDismissable: false,
    builder: (dialogContext) => StatefulBuilder(
      builder: (dialogContext, setDialogState) {
        final palette = AppPalette.of(dialogContext);

        void submit() {
          final domain = domainController.text.trim().toLowerCase();
          if (domain.isEmpty) {
            setDialogState(
              () => validationMessage = dialogContext.l10n.fieldRequired(dialogContext.l10n.domainHeaderDomain),
            );
            return;
          }
          if (!_isValidDomainRule(domain)) {
            setDialogState(() => validationMessage = dialogContext.l10n.domainHeaderInvalidDomain);
            return;
          }
          final headers = <String, String>{};
          final seen = <String>{};
          for (final draft in drafts) {
            final key = draft.keyController.text.trim();
            final value = draft.valueController.text.trim();
            if (key.isEmpty && value.isEmpty) continue;
            if (key.isEmpty) {
              setDialogState(
                () => validationMessage = dialogContext.l10n.fieldRequired(dialogContext.l10n.httpHeaderName),
              );
              return;
            }
            if (!_headerNamePattern.hasMatch(key)) {
              setDialogState(() => validationMessage = dialogContext.l10n.domainHeaderNameInvalid);
              return;
            }
            if (!_isValidHeaderValue(value)) {
              setDialogState(() => validationMessage = dialogContext.l10n.domainHeaderValueInvalid);
              return;
            }
            if (!seen.add(key.toLowerCase())) {
              setDialogState(() => validationMessage = dialogContext.l10n.domainHeaderDuplicateName);
              return;
            }
            headers[key] = value;
          }
          if (headers.isEmpty) {
            setDialogState(() => validationMessage = dialogContext.l10n.fieldRequired(dialogContext.l10n.httpHeaders));
            return;
          }
          shad.closeOverlay(dialogContext, DomainHeaderRule(domain: domain, headers: headers));
        }

        return shad.AlertDialog(
          barrierColor: shad.Colors.transparent,
          title: Text(rule == null ? dialogContext.l10n.addDomainHeaderRule : dialogContext.l10n.editDomainHeaderRule),
          content: SizedBox(
            key: const ValueKey('domain-header-rule-dialog'),
            width: (MediaQuery.sizeOf(dialogContext).width - 64).clamp(260.0, 460.0),
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    dialogContext.l10n.domainHeaderDomain,
                    style: TextStyle(color: palette.textSecondary, fontSize: 12),
                  ),
                  const SizedBox(height: 6),
                  AppTextField(
                    key: const ValueKey('domain-header-rule-domain'),
                    controller: domainController,
                    hintText: dialogContext.l10n.domainHeaderDomainHint,
                  ),
                  const SizedBox(height: 14),
                  Text(dialogContext.l10n.httpHeaders, style: TextStyle(color: palette.textSecondary, fontSize: 12)),
                  const SizedBox(height: 6),
                  for (var index = 0; index < drafts.length; index++) ...[
                    if (index > 0) const SizedBox(height: 8),
                    Row(
                      key: ValueKey('domain-header-rule-header-$index'),
                      children: [
                        Expanded(
                          child: AppTextField(
                            key: ValueKey('domain-header-rule-header-name-$index'),
                            controller: drafts[index].keyController,
                            hintText: dialogContext.l10n.httpHeaderName,
                          ),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: AppTextField(
                            key: ValueKey('domain-header-rule-header-value-$index'),
                            controller: drafts[index].valueController,
                            hintText: dialogContext.l10n.httpHeaderValue,
                          ),
                        ),
                        const SizedBox(width: 4),
                        shad.GhostButton(
                          key: ValueKey('remove-domain-header-rule-header-$index'),
                          density: shad.ButtonDensity.icon,
                          onPressed: () {
                            setDialogState(() {
                              retiredDrafts.add(drafts.removeAt(index));
                              if (drafts.isEmpty) drafts.add(_HeaderDraft());
                            });
                          },
                          child: const Icon(Icons.close, size: 16),
                        ),
                      ],
                    ),
                  ],
                  const SizedBox(height: 8),
                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: shad.SecondaryButton(
                      key: const ValueKey('add-domain-header-rule-header'),
                      onPressed: () => setDialogState(() => drafts.add(_HeaderDraft())),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          const Icon(Icons.add, size: 16),
                          const SizedBox(width: AppDesignTokens.space8),
                          Text(dialogContext.l10n.addHeader),
                        ],
                      ),
                    ),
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
    domainController.dispose();
    for (final draft in drafts) {
      draft.dispose();
    }
    for (final draft in retiredDrafts) {
      draft.dispose();
    }
  }
}

Future<bool> _confirmDeleteDomainHeaderRule(BuildContext context, String domain) async {
  final overlay = showAppDialog<bool>(
    context: context,
    barrierDismissable: false,
    builder: (dialogContext) => shad.AlertDialog(
      barrierColor: shad.Colors.transparent,
      title: Text(dialogContext.l10n.delete),
      content: Text(dialogContext.l10n.confirmDeleteNamed(domain)),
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
