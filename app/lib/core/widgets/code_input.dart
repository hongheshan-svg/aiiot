import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

/// Six boxes for a six-digit code, backed by one text field so that paste,
/// autofill and screen readers work.
class CodeInput extends StatefulWidget {
  const CodeInput({
    required this.controller,
    required this.label,
    this.length = 6,
    this.hasError = false,
    this.enabled = true,
    this.onCompleted,
    super.key,
  });

  final TextEditingController controller;

  /// Read by screen readers.
  final String label;
  final int length;
  final bool hasError;
  final bool enabled;
  final ValueChanged<String>? onCompleted;

  @override
  State<CodeInput> createState() => _CodeInputState();
}

class _CodeInputState extends State<CodeInput> {
  final _focus = FocusNode();

  @override
  void initState() {
    super.initState();
    widget.controller.addListener(_keepCaretAtEnd);
  }

  /// The caret is invisible, so a tap must not leave it between two digits.
  ///
  /// Runs after the current change: the platform's text input ignores a
  /// correction made while it is still reporting its own.
  void _keepCaretAtEnd() => scheduleMicrotask(() {
    if (!mounted) return;
    final value = widget.controller.value;
    final end = TextSelection.collapsed(offset: value.text.length);
    if (value.selection.isValid && value.selection != end) {
      widget.controller.selection = end;
    }
  });

  @override
  void dispose() {
    widget.controller.removeListener(_keepCaretAtEnd);
    _focus.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Stack(
    children: [
      ExcludeSemantics(
        child: ListenableBuilder(
          listenable: Listenable.merge([widget.controller, _focus]),
          builder: (context, _) => Row(
            spacing: 8,
            children: [
              for (var index = 0; index < widget.length; index++)
                Expanded(child: _box(context, index)),
            ],
          ),
        ),
      ),
      Positioned.fill(
        child: Opacity(
          opacity: 0,
          alwaysIncludeSemantics: true,
          child: TextField(
            controller: widget.controller,
            focusNode: _focus,
            // Not `enabled`: that would close the keyboard on every attempt.
            readOnly: !widget.enabled,
            autofocus: true,
            showCursor: false,
            enableInteractiveSelection: false,
            keyboardType: TextInputType.number,
            inputFormatters: [
              FilteringTextInputFormatter.digitsOnly,
              LengthLimitingTextInputFormatter(widget.length),
            ],
            decoration: InputDecoration(labelText: widget.label),
            onChanged: (value) {
              if (value.length == widget.length) {
                widget.onCompleted?.call(value);
              }
            },
          ),
        ),
      ),
    ],
  );

  Widget _box(BuildContext context, int index) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final text = widget.controller.text;
    final active =
        _focus.hasFocus && index == text.length.clamp(0, widget.length - 1);
    return AnimatedContainer(
      duration: const Duration(milliseconds: 120),
      height: 64,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: widget.hasError
            ? colors.errorContainer
            : colors.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(
          width: 2,
          color: widget.hasError
              ? colors.error
              : active
              ? colors.primary
              : Colors.transparent,
        ),
      ),
      child: Text(
        index < text.length ? text[index] : '',
        style: theme.textTheme.headlineSmall?.copyWith(
          color: widget.hasError ? colors.onErrorContainer : colors.onSurface,
        ),
      ),
    );
  }
}
