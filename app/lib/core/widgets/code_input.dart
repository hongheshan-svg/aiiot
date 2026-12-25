import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../theme/tokens.dart';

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
    this.onSubmitted,
    super.key,
  });

  final TextEditingController controller;

  /// Read by screen readers.
  final String label;
  final int length;
  final bool hasError;
  final bool enabled;
  final ValueChanged<String>? onCompleted;

  /// The keyboard's done key, whatever the number of digits.
  final ValueChanged<String>? onSubmitted;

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
            onSubmitted: widget.onSubmitted,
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
    final colors = context.colors;
    final text = widget.controller.text;
    final active =
        _focus.hasFocus && index == text.length.clamp(0, widget.length - 1);
    return AnimatedContainer(
      duration: AppMotion.press,
      constraints: const BoxConstraints(minHeight: 56),
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: colors.surface,
        borderRadius: BorderRadius.circular(AppRadii.code),
        border: Border.all(
          width: 1.5,
          color: widget.hasError
              ? colors.danger
              : active
              ? colors.primary
              : colors.hairline,
        ),
      ),
      child: Text(
        index < text.length ? text[index] : '',
        style: context.text.loginTitle.copyWith(fontSize: 24),
      ),
    );
  }
}
