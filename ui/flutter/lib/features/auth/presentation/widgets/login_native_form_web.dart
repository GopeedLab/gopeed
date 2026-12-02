import 'dart:js_interop';
import 'dart:ui' show Color;

import 'package:flutter/widgets.dart';
import 'package:web/web.dart' as web;

import 'login_native_form_config.dart';

const _styleElementId = 'gopeed-login-form-style';
const _fontFamily = '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, '
    '"PingFang SC", "Microsoft YaHei", sans-serif';

Widget buildLoginNativeForm({
  required LoginNativeFormConfig config,
  required LoginNativeFormSubmit onSubmit,
  required VoidCallback onChanged,
}) {
  return _NativeLoginFormWeb(config: config, onSubmit: onSubmit, onChanged: onChanged);
}

/// Keeps the credential fields in the DOM so password managers can see them.
///
/// The layout mirrors the Flutter form: label, field, label, field, an error
/// slot and the submit button, all inside one `<form>` so browsers treat the
/// submit as a real sign-in.
class _NativeLoginFormWeb extends StatefulWidget {
  const _NativeLoginFormWeb({required this.config, required this.onSubmit, required this.onChanged});

  final LoginNativeFormConfig config;
  final LoginNativeFormSubmit onSubmit;
  final VoidCallback onChanged;

  @override
  State<_NativeLoginFormWeb> createState() => _NativeLoginFormWebState();
}

class _NativeLoginFormWebState extends State<_NativeLoginFormWeb> {
  web.HTMLFormElement? _form;
  web.HTMLInputElement? _username;
  web.HTMLInputElement? _password;
  web.HTMLButtonElement? _submitButton;
  web.HTMLParagraphElement? _error;
  final _labels = <web.HTMLLabelElement>[];
  JSFunction? _submitListener;
  JSFunction? _inputListener;
  bool _submitting = false;

  @override
  void initState() {
    super.initState();
    _ensureStyleSheet();
  }

  @override
  void didUpdateWidget(covariant _NativeLoginFormWeb oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.config.enabled) _submitting = false;
    _applyConfig();
  }

  @override
  void dispose() {
    final form = _form;
    if (form != null) {
      if (_submitListener != null) form.removeEventListener('submit', _submitListener);
      if (_inputListener != null) form.removeEventListener('input', _inputListener);
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: widget.config.height,
      width: double.infinity,
      child: HtmlElementView.fromTagName(tagName: 'form', onElementCreated: _handleCreated),
    );
  }

  void _handleCreated(Object element) {
    final form = element as web.HTMLFormElement;
    _form = form;
    form.className = 'gopeed-login-form';
    form.setAttribute('method', 'post');
    // An action pointing at the page itself is what makes browsers treat this as
    // a sign-in form; the submit itself is handled in Dart.
    form.setAttribute('action', '');
    form.setAttribute('novalidate', 'true');

    _username = _addField(
      form,
      label: widget.config.usernameLabel,
      id: 'gopeed-login-username',
      name: 'username',
      autocomplete: 'username',
      type: 'text',
      topMargin: '0',
    );
    _password = _addField(
      form,
      label: widget.config.passwordLabel,
      id: 'gopeed-login-password',
      name: 'password',
      autocomplete: 'current-password',
      type: 'password',
      topMargin: '16px',
    );

    final error = web.document.createElement('p') as web.HTMLParagraphElement;
    error.setAttribute('role', 'alert');
    form.appendChild(error);
    _error = error;

    final button = web.document.createElement('button') as web.HTMLButtonElement;
    button.setAttribute('type', 'submit');
    form.appendChild(button);
    _submitButton = button;

    _submitListener = _handleSubmit.toJS;
    form.addEventListener('submit', _submitListener);
    _inputListener = _handleInput.toJS;
    form.addEventListener('input', _inputListener);

    _applyConfig();

    if (widget.config.enabled) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _username?.focus();
      });
    }
  }

  web.HTMLInputElement _addField(
    web.HTMLFormElement form, {
    required String label,
    required String id,
    required String name,
    required String autocomplete,
    required String type,
    required String topMargin,
  }) {
    final labelElement = web.document.createElement('label') as web.HTMLLabelElement;
    labelElement.setAttribute('for', id);
    labelElement.textContent = label;
    form.appendChild(labelElement);
    _labels.add(labelElement);

    final input = web.document.createElement('input') as web.HTMLInputElement;
    input.id = id;
    input.name = name;
    input.setAttribute('type', type);
    input.setAttribute('autocomplete', autocomplete);
    input.setAttribute('spellcheck', 'false');
    input.setAttribute('autocapitalize', 'off');
    input.setAttribute('autocorrect', 'off');
    _style(labelElement, {
      'display': 'block',
      'height': '16px',
      'line-height': '16px',
      'margin': '$topMargin 0 8px',
      'font-size': '13px',
      'font-weight': '600',
    });
    form.appendChild(input);
    return input;
  }

  void _applyConfig() {
    final config = widget.config;
    final form = _form;
    if (form == null) return;

    _style(form, {
      'display': 'flex',
      'flex-direction': 'column',
      'width': '100%',
      'height': '100%',
      'margin': '0',
      'padding': '0',
      'box-sizing': 'border-box',
      'overflow': 'hidden',
      'font-family': _fontFamily,
      '--gopeed-input-bg': _cssColor(config.inputBackground),
      '--gopeed-text': _cssColor(config.textColor),
      '--gopeed-focus': _cssColor(config.focusColor),
    });

    for (final label in _labels) {
      label.style.setProperty('color', _cssColor(config.labelColor));
    }

    final disabled = !config.enabled;
    for (final input in [_username, _password]) {
      if (input == null) continue;
      input.disabled = disabled;
      _style(input, {
        'box-sizing': 'border-box',
        'width': '100%',
        'height': '41px',
        'padding': '0 12px',
        'font-size': '14px',
        'font-family': _fontFamily,
        'outline': 'none',
        'border-radius': '${config.radius}px',
        'border': '1px solid ${_cssColor(config.borderColor)}',
        'background-color': _cssColor(config.inputBackground),
        'color': _cssColor(config.textColor),
      });
    }

    final error = _error;
    if (error != null) {
      error.textContent = config.errorText;
      _style(error, {
        'margin': '0',
        'height': '40px',
        'padding': '12px 0',
        'box-sizing': 'border-box',
        'font-size': '12px',
        'line-height': '16px',
        'font-family': _fontFamily,
        'color': _cssColor(config.errorColor),
      });
    }

    final button = _submitButton;
    if (button != null) {
      button.textContent = config.submitLabel;
      button.disabled = disabled;
      _style(button, {
        'box-sizing': 'border-box',
        'width': '148px',
        'height': '40px',
        'margin': '0 auto',
        'padding': '0',
        'border': 'none',
        'cursor': disabled ? 'default' : 'pointer',
        'opacity': disabled ? '0.6' : '1',
        'font-size': '14px',
        'font-weight': '600',
        'font-family': _fontFamily,
        'border-radius': '${config.radius}px',
        'background-color': _cssColor(config.buttonBackground),
        'color': _cssColor(config.buttonForeground),
      });
    }
  }

  void _handleSubmit(web.Event event) {
    event.preventDefault();
    if (!widget.config.enabled || _submitting) return;
    _submitting = true;
    widget.onSubmit(_username?.value.trim() ?? '', _password?.value ?? '');
  }

  void _handleInput(web.Event event) {
    _submitting = false;
    widget.onChanged();
  }
}

void _style(web.HTMLElement element, Map<String, String> properties) {
  properties.forEach((name, value) => element.style.setProperty(name, value));
}

String _cssColor(Color color) {
  final argb = color.toARGB32();
  final alpha = (argb >> 24) & 0xFF;
  final red = (argb >> 16) & 0xFF;
  final green = (argb >> 8) & 0xFF;
  final blue = argb & 0xFF;
  if (alpha == 0xFF) {
    return '#${_hex(red)}${_hex(green)}${_hex(blue)}';
  }
  return 'rgba($red, $green, $blue, ${(alpha / 255).toStringAsFixed(3)})';
}

String _hex(int value) => value.toRadixString(16).padLeft(2, '0');

/// Chrome paints autofilled inputs with its own background; keep the card's.
void _ensureStyleSheet() {
  if (web.document.getElementById(_styleElementId) != null) return;
  final style = web.document.createElement('style') as web.HTMLStyleElement;
  style.id = _styleElementId;
  style.textContent = '''
.gopeed-login-form input:focus {
  border-color: var(--gopeed-focus) !important;
}
.gopeed-login-form input:-webkit-autofill,
.gopeed-login-form input:-webkit-autofill:hover,
.gopeed-login-form input:-webkit-autofill:focus {
  -webkit-box-shadow: 0 0 0 1000px var(--gopeed-input-bg) inset;
  -webkit-text-fill-color: var(--gopeed-text);
  caret-color: var(--gopeed-text);
}
''';
  web.document.head?.appendChild(style);
}
