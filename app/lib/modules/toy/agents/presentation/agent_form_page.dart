import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/audio/clip_player.dart';
import '../../../../core/avatar/avatar_picker.dart';
import '../../../../core/avatar/avatar_strings.dart';
import '../../../../core/brand/brand_config.dart';
import '../../../../core/brand/brand_controller.dart';
import '../../../../core/errors/error_messages.dart';
import '../../../../core/i18n/core_strings.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/uploads/image_uploader.dart';
import '../../../../core/widgets/app_scaffold.dart';
import '../../../../core/widgets/buttons.dart';
import '../../../../core/widgets/cards.dart';
import '../../../../core/widgets/controls.dart';
import '../../../../core/widgets/inputs.dart';
import '../../../../core/widgets/message_view.dart';
import '../../../../core/widgets/overlays.dart';
import '../../toy_paths.dart';
import '../agents_strings.dart';
import '../data/agents_repository_provider.dart';
import '../domain/agent_rules.dart';
import 'agent_widgets.dart';
import 'agents_providers.dart';

/// Creates an agent, or edits the one with [agentId]. A new one opened with
/// `?from=<id>` starts as a copy of that character.
///
/// Pops with `deleted` after deleting.
class AgentFormPage extends ConsumerStatefulWidget {
  const AgentFormPage({this.agentId, super.key});

  final String? agentId;

  @override
  ConsumerState<AgentFormPage> createState() => _AgentFormPageState();
}

class _AgentFormPageState extends ConsumerState<AgentFormPage> {
  final _name = TextEditingController();
  final _description = TextEditingController();
  final _persona = TextEditingController();
  final _greeting = TextEditingController();
  final _scroll = ScrollController();

  /// Empty follows the language the toy reports.
  String _language = '';

  /// Empty for the default voice.
  String _voiceId = '';
  bool _memory = true;

  /// The stored picture, a newly cropped one, or neither.
  String? _avatarUrl;
  Uint8List? _newAvatar;

  /// Where [_newAvatar] was uploaded, so that saving again does not repeat it.
  String? _uploadedUrl;

  /// The character being edited.
  Agent? _original;
  String? _templateId;
  bool _started = false;
  bool _ready = false;
  Object? _loadError;
  List<Object?> _clean = const [];

  bool _submitted = false;
  bool _saving = false;
  bool _deleting = false;
  FormError? _error;

  bool get _editing => widget.agentId != null;
  bool get _busy => _saving || _deleting;

  List<Object?> get _values => [
    _name.text,
    _description.text,
    _persona.text,
    _greeting.text,
    _language,
    _voiceId,
    _memory,
    _avatarUrl,
    _newAvatar,
  ];

  bool get _dirty => _ready && !listEquals(_values, _clean);

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_started) return;
    _started = true;
    _templateId = _editing
        ? null
        : GoRouterState.of(context).uri.queryParameters['from'];
    unawaited(_load());
  }

  @override
  void dispose() {
    _name.dispose();
    _description.dispose();
    _persona.dispose();
    _greeting.dispose();
    _scroll.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    final id = widget.agentId ?? _templateId;
    if (id == null) {
      _clean = _values;
      _ready = true;
      return;
    }
    try {
      final agent = await ref.read(agentsRepositoryProvider).get(id);
      if (!mounted) return;
      final copyName = AgentsStrings.of(context).copyName(agent.name);
      setState(() {
        _original = _editing ? agent : null;
        _name.text = _editing
            ? agent.name
            : copyName.characters.take(AgentLimits.name).toString();
        _description.text = agent.description;
        _persona.text = agent.personaPrompt ?? '';
        _greeting.text = agent.greeting;
        _language = agent.language;
        _voiceId = agent.voiceId ?? '';
        _memory = agent.memoryEnabled;
        _avatarUrl = _editing ? agent.avatarUrl : null;
        _clean = _values;
        _ready = true;
      });
    } on ApiException catch (error) {
      if (mounted) setState(() => _loadError = error);
    }
  }

  void _changed([Object? _]) => setState(() => _error = null);

  void _leave([Object? result]) {
    context.canPop() ? context.pop(result) : context.go(ToyPaths.agents);
  }

  Future<void> _confirmLeave() async {
    if (_busy) return;
    final strings = AgentsStrings.of(context);
    final discard = await showConfirmDialog(
      context,
      title: strings.discardTitle,
      message: strings.discardMessage,
      confirmLabel: strings.discard,
      destructive: true,
    );
    if (discard && mounted) _leave();
  }

  Future<void> _pickAvatar() async {
    final choice = await pickAvatar(
      context,
      ref,
      removable: _newAvatar != null || (_avatarUrl ?? '').isNotEmpty,
    );
    if (!mounted || choice == null) return;
    setState(() {
      _uploadedUrl = null;
      switch (choice) {
        case NewAvatar(:final bytes):
          _newAvatar = bytes;
        case RemoveAvatar():
          _newAvatar = null;
          _avatarUrl = null;
      }
    });
  }

  Future<void> _chooseLanguage() async {
    final strings = AgentsStrings.of(context);
    final voices = ref.read(voicesProvider(null)).value ?? const [];
    final languages = <String>{
      '',
      ...baseAgentLanguages,
      for (final voice in voices) voice.language,
      _language,
    };
    final chosen = await showAppSheet<String>(
      context,
      title: strings.language,
      builder: (context) => Column(
        children: [
          for (final language in languages)
            ListRow(
              key: ValueKey(
                'language.${language.isEmpty ? 'follow' : language}',
              ),
              title: language.isEmpty
                  ? strings.followsToy
                  : languageName(language),
              selected: language == _language,
              onTap: () => Navigator.of(context).pop(language),
            ),
        ],
      ),
    );
    if (chosen == null || chosen == _language || !mounted) return;
    final voice = voices.where((v) => v.id == _voiceId).firstOrNull;
    final reset =
        voice != null && chosen.isNotEmpty && voice.language != chosen;
    setState(() {
      _language = chosen;
      if (reset) _voiceId = '';
    });
    if (reset) showMessage(context, strings.voiceReset);
  }

  Future<void> _chooseVoice() async {
    unawaited(ref.read(clipPlayerProvider.notifier).stop());
    final chosen = await context.push<String>(
      AgentLocations.voices(language: _language, voiceId: _voiceId),
    );
    if (!mounted) return;
    if (chosen != null) {
      setState(() {
        _voiceId = chosen;
        _error = null;
      });
    }
    // "My voices" opens from there, and one in use may have been deleted: the
    // server then gives this character the default voice.
    ref.invalidate(voicesProvider);
    try {
      final voices = await ref.read(voicesProvider(null).future);
      if (!mounted || _voiceId.isEmpty) return;
      if (!voices.any((voice) => voice.id == _voiceId)) {
        setState(() {
          final saved = _clean.length > 5 && _clean[5] == _voiceId;
          _voiceId = '';
          if (saved) _clean = [..._clean]..[5] = '';
        });
      }
    } on ApiException catch (error) {
      debugPrint('Could not reload the voices: $error');
    }
  }

  Future<void> _save() async {
    if (_busy) return;
    setState(() {
      _submitted = true;
      _error = null;
    });
    final name = _name.text.trim();
    final persona = _persona.text.trim();
    if (name.isEmpty || persona.isEmpty) {
      // The messages are near the top.
      if (_scroll.hasClients) _scroll.jumpTo(0);
      return;
    }
    final original = _original;
    if (original != null && !_dirty) return _leave();
    FocusScope.of(context).unfocus();
    setState(() => _saving = true);
    final strings = AgentsStrings.of(context);
    final overlay = Overlay.of(context, rootOverlay: true);
    try {
      final picked = _newAvatar;
      if (picked != null) {
        _uploadedUrl ??= await ref
            .read(imageUploaderProvider)
            .upload(picked, fileName: 'avatar.png');
      }
      final description = _description.text.trim();
      final greeting = _greeting.text.trim();
      final repository = ref.read(agentsRepositoryProvider);
      if (original == null) {
        await repository.create(
          AgentCreate(
            name: name,
            personaPrompt: persona,
            avatarUrl: _uploadedUrl,
            description: description,
            greeting: greeting,
            language: _language,
            voiceId: _voiceId.isEmpty ? null : _voiceId,
            memoryEnabled: _memory,
          ),
        );
      } else {
        // Only what changed; an empty string clears.
        T? changed<T>(T next, T previous) => next == previous ? null : next;
        final changes = AgentUpdate(
          name: changed(name, original.name),
          personaPrompt: changed(persona, original.personaPrompt ?? ''),
          avatarUrl:
              _uploadedUrl ??
              changed(_avatarUrl ?? '', original.avatarUrl ?? ''),
          description: changed(description, original.description),
          greeting: changed(greeting, original.greeting),
          language: changed(_language, original.language),
          voiceId: changed(_voiceId, original.voiceId ?? ''),
          memoryEnabled: changed(_memory, original.memoryEnabled),
        );
        // The server refuses an empty change.
        if (changes != const AgentUpdate()) {
          await repository.update(original.id, changes);
        }
      }
      showMessageOn(overlay, strings.saved);
      if (mounted) _leave();
    } on ApiException catch (error) {
      if (!mounted) return;
      if (error.matches(ErrorCode.agentCustomizationDisabled)) {
        // The brand switched it off since the app last asked.
        showMessageOn(overlay, errorMessage(context, error));
        unawaited(ref.read(brandProvider.notifier).refresh());
        return _leave('disabled');
      }
      setState(() {
        _saving = false;
        _error = (c) => error.code == ApiException.timeout
            ? CoreStrings.of(c).resultUncertain
            : errorMessage(c, error);
      });
    }
  }

  Future<void> _delete() async {
    if (_busy) return;
    final strings = AgentsStrings.of(context);
    final core = CoreStrings.of(context);
    final confirmed = await showConfirmDialog(
      context,
      title: strings.deleteTitle,
      message: strings.deleteMessage,
      confirmLabel: core.delete,
      destructive: true,
    );
    if (!confirmed || !mounted) return;
    setState(() {
      _deleting = true;
      _error = null;
    });
    final overlay = Overlay.of(context, rootOverlay: true);
    try {
      await ref.read(agentsRepositoryProvider).delete(widget.agentId!);
      showMessageOn(overlay, strings.deleted);
      if (mounted) _leave('deleted');
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _deleting = false;
        _error = (c) => error.code == ApiException.timeout
            ? CoreStrings.of(c).resultUncertain
            : errorMessage(c, error);
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AgentsStrings.of(context);
    if (!ref.watch(customAgentsProvider) && !_saving) {
      // Reached by address only: nothing leads here without the feature.
      return AppScaffold(
        header: SubPageBar(
          title: _editing ? strings.editTitle : strings.create,
        ),
        body: MessageView(
          message: errorMessage(
            context,
            ApiException.known(ErrorCode.agentCustomizationDisabled, 403),
          ),
        ),
      );
    }
    // Loaded here so that the language sheet and the voice row have them.
    ref.watch(voicesProvider(null));
    return PopScope(
      canPop: !_dirty && !_busy,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) unawaited(_confirmLeave());
      },
      child: AppScaffold(
        header: SubPageBar(
          title: _editing ? strings.editTitle : strings.create,
        ),
        body: _ready
            ? _form(context)
            : _loadError == null
            ? const LoadingView()
            : ErrorView(
                message: (_loadError! as ApiException).status == 404
                    ? errorMessage(context, _loadError!)
                    : null,
                onRetry: () {
                  setState(() => _loadError = null);
                  unawaited(_load());
                },
              ),
        bottom: _ready
            ? AppButton(
                key: const Key('agent.save'),
                label: CoreStrings.of(context).save,
                busy: _saving,
                onPressed: _deleting ? null : () => unawaited(_save()),
              )
            : null,
      ),
    );
  }

  Widget _form(BuildContext context) {
    final strings = AgentsStrings.of(context);
    final voices = ref.watch(voicesProvider(null));
    final cloning = ref.watch(brandProvider).has(BrandFeature.voiceClone);
    final voice = voices.value
        ?.where((v) => v.id == _voiceId && usableVoice(v, cloning: cloning))
        .firstOrNull;
    final gone = _voiceId.isNotEmpty && voices.hasValue && voice == null;
    final picked = _newAvatar;
    // Not a lazy list: every field stays alive while scrolled away.
    return SingleChildScrollView(
      controller: _scroll,
      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const SizedBox(height: AppSpacing.s),
          Center(
            child: Column(
              children: [
                if (picked == null)
                  UserAvatar(url: _avatarUrl, name: _name.text, size: 84)
                else
                  ClipOval(
                    child: Image.memory(
                      picked,
                      width: 84,
                      height: 84,
                      fit: BoxFit.cover,
                    ),
                  ),
                TextLink(
                  label: AvatarStrings.of(context).change,
                  onPressed: _busy ? null : () => unawaited(_pickAvatar()),
                ),
              ],
            ),
          ),
          LabeledField(
            key: const Key('agent.name'),
            label: strings.name,
            hint: strings.nameHint,
            controller: _name,
            maxLength: AgentLimits.name,
            enabled: !_busy,
            textInputAction: TextInputAction.next,
            onChanged: _changed,
          ),
          if (_submitted && _name.text.trim().isEmpty)
            FormErrorText(strings.nameRequired),
          LabeledField(
            key: const Key('agent.description'),
            label: strings.description,
            hint: strings.descriptionHint,
            controller: _description,
            maxLength: AgentLimits.description,
            maxLines: 3,
            enabled: !_busy,
            onChanged: _changed,
          ),
          LabeledField(
            key: const Key('agent.persona'),
            label: strings.persona,
            hint: strings.personaHint,
            controller: _persona,
            maxLength: AgentLimits.persona,
            minLines: 4,
            maxLines: 10,
            keyboardType: TextInputType.multiline,
            enabled: !_busy,
            onChanged: _changed,
          ),
          if (_submitted && _persona.text.trim().isEmpty)
            FormErrorText(strings.personaRequired)
          else if (_templateId != null)
            Padding(
              padding: const EdgeInsets.fromLTRB(
                AppSpacing.note,
                AppSpacing.xs,
                AppSpacing.note,
                0,
              ),
              child: Text(strings.templatePersona, style: context.text.small),
            ),
          LabeledField(
            key: const Key('agent.greeting'),
            label: strings.greeting,
            hint: strings.greetingHint,
            controller: _greeting,
            maxLength: AgentLimits.greeting,
            minLines: 2,
            maxLines: 5,
            keyboardType: TextInputType.multiline,
            enabled: !_busy,
            onChanged: _changed,
          ),
          const SizedBox(height: AppSpacing.l),
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              ListRow(
                key: const Key('agent.language'),
                title: strings.language,
                value: _language.isEmpty
                    ? strings.followsToy
                    : languageName(_language),
                onTap: _busy ? null : () => unawaited(_chooseLanguage()),
              ),
              ListRow(
                title: strings.voice,
                value: _voiceId.isEmpty
                    ? strings.defaultVoice
                    : voice?.name ?? (gone ? strings.unavailableVoice : ''),
                trailingAction: true,
                trailing: voice == null
                    ? null
                    : voiceSampleButton(context, voice),
                onTap: _busy ? null : () => unawaited(_chooseVoice()),
              ),
              ListRow(
                title: strings.memory,
                subtitle: strings.memoryHelp,
                trailing: AppSwitch(
                  value: _memory,
                  semanticLabel: strings.memory,
                  onChanged: _busy
                      ? null
                      : (value) => setState(() => _memory = value),
                ),
              ),
            ],
          ),
          if (gone) FormErrorText(strings.voiceGone),
          FormErrorText(_error?.call(context)),
          if (_editing)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
              child: AppButton(
                key: const Key('agent.delete'),
                label: strings.delete,
                kind: AppButtonKind.dangerText,
                busy: _deleting,
                onPressed: _saving ? null : () => unawaited(_delete()),
              ),
            ),
        ],
      ),
    );
  }
}
