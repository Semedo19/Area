import 'package:area_api/api.dart';

/// The names of the catalogue (`GET /about.json`, ADR 0012), read in the
/// language of the app. The mobile client never holds a catalogue of its own:
/// what the server does not describe is shown by its raw identifier.
class Catalogue {
  Catalogue(About about, this.language)
    : _services = {for (final s in about.services) s.id: s},
      _languages = about.languages,
      _operators = about.conditionOperators;

  /// The major version of the format this build reads (ADR 0012). A minor
  /// version only adds fields or values, which the catalogue ignores.
  static const supportedMajor = 1;

  /// Whether this build can read [about]: its `schema_version`,
  /// `major.minor`, has [supportedMajor]. Otherwise the app asks for its
  /// update (ADR 0012).
  static bool readable(About about) {
    final match = RegExp(r'^(\d+)\.\d+$').firstMatch(about.schemaVersion);
    return match != null && int.parse(match.group(1)!) == supportedMajor;
  }

  /// Language of the app, such as `fr`.
  final String language;

  final Map<String, AboutService> _services;
  final List<String> _languages;
  final Map<String, List<ConditionOperator>> _operators;

  /// [text] in [language], else in the first other language of the
  /// catalogue that it has, else in any of its languages.
  String text(Map<String, String> text) {
    final own = text[language];
    if (own != null) return own;
    for (final other in _languages) {
      final value = text[other];
      if (value != null) return value;
    }
    return text.values.firstOrNull ?? '';
  }

  /// Name of the service of the node type [typeId] (`service.name`).
  String serviceName(String typeId) {
    final id = _serviceId(typeId);
    final service = _services[id];
    return service == null ? id : _named(service.name, id);
  }

  /// Name of the Action or REAction [typeId].
  String nodeTypeName(String typeId) {
    final type = _nodeType(typeId);
    return type == null ? typeId : _named(type.name, typeId);
  }

  /// Name of the parameter [paramId] of the node type [typeId].
  String paramName(String typeId, String paramId) {
    final params = _nodeType(typeId)?.params ?? const <AboutParam>[];
    for (final param in params) {
      if (param.id == paramId) return _named(param.name, paramId);
    }
    return paramId;
  }

  /// Identifiers of the parameters of the node type [typeId], in the order of
  /// the catalogue, which is the order of the builder; empty when unknown.
  List<String> paramOrder(String typeId) => [
    for (final param in _nodeType(typeId)?.params ?? const <AboutParam>[])
      param.id,
  ];

  /// Type of the key [key] published by the node type [typeId], or null when
  /// the catalogue does not declare it.
  String? outputType(String typeId, String key) {
    final outputs = _nodeType(typeId)?.outputs ?? const <AboutOutput>[];
    for (final output in outputs) {
      if (output.id == key) return output.type;
    }
    return null;
  }

  /// Name of the key [key] published by the node type [typeId], or [key]
  /// itself when the catalogue does not declare it.
  String outputName(String typeId, String key) {
    final outputs = _nodeType(typeId)?.outputs ?? const <AboutOutput>[];
    for (final output in outputs) {
      if (output.id == key) return _named(output.name, key);
    }
    return key;
  }

  /// Name of the operator [operatorId] for a value of [valueType]. Without a
  /// known type, the first operator of that id in the catalogue names it.
  String operatorName(String? valueType, String operatorId) {
    final candidates = [
      ...?_operators[valueType],
      for (final list in _operators.values) ...list,
    ];
    for (final operator in candidates) {
      if (operator.id == operatorId) return _named(operator.name, operatorId);
    }
    return operatorId;
  }

  AboutNodeType? _nodeType(String typeId) {
    final service = _services[_serviceId(typeId)];
    if (service == null) return null;
    for (final type in [...service.actions, ...service.reactions]) {
      if (type.id == typeId) return type;
    }
    return null;
  }

  String _serviceId(String typeId) => typeId.split('.').first;

  /// [names] in the language of the app, or [id] when it has none at all.
  String _named(Map<String, String> names, String id) {
    final name = text(names);
    return name.isEmpty ? id : name;
  }
}
