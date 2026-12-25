/// Limits of the contract's `AgentCreate`.
abstract final class AgentLimits {
  static const name = 24;
  static const description = 100;
  static const persona = 2000;
  static const greeting = 200;
}

/// Languages a character can always be set to; those of the voices are added.
const baseAgentLanguages = ['zh-CN', 'en-US'];

/// A language's name in itself, as shown where one is picked. An unknown tag is
/// shown as it is.
String languageName(String tag) =>
    const {'zh-CN': '中文', 'en-US': 'English'}[tag] ?? tag;
