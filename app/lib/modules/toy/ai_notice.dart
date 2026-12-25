import 'package:material_ui/material_ui.dart';

import '../../core/theme/tokens.dart';
import 'toy_strings.dart';

/// The notice that answers come from a model. Shown wherever the toy talks.
class AiNotice extends StatelessWidget {
  const AiNotice({super.key});

  @override
  Widget build(BuildContext context) => Text(
    ToyStrings.of(context).aiNotice,
    style: context.text.tiny,
    textAlign: TextAlign.center,
  );
}
