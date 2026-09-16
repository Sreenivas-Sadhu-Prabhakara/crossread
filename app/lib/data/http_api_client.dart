import 'dart:convert';

import 'package:http/http.dart' as http;

import '../domain/models.dart';
import 'api_client.dart';

/// Talks to the Go service on localhost.
///
/// Every failure that is not a 2xx comes back as an [ApiException] carrying the
/// service's own field-keyed body, so a form can put each message against the
/// input that caused it. A request that never reached the service at all is
/// reported as unreachable rather than as a failure of any one field.
class HttpApiClient implements ApiClient {
  HttpApiClient({String? baseUrl, http.Client? client})
      : _base = _normalise(baseUrl ?? defaultBaseUrl),
        _client = client ?? http.Client();

  /// Where the service is when nobody says otherwise. The Flutter build is
  /// served by the same binary, so a relative base is the right default.
  static const String defaultBaseUrl = '';

  final String _base;
  final http.Client _client;

  static String _normalise(String base) =>
      base.endsWith('/') ? base.substring(0, base.length - 1) : base;

  Uri _uri(String path) => Uri.parse('$_base$path');

  Future<dynamic> _send(String method, String path, [Object? body]) async {
    http.Response response;
    try {
      final headers = {'Content-Type': 'application/json'};
      final encoded = body == null ? null : jsonEncode(body);
      switch (method) {
        case 'GET':
          response = await _client.get(_uri(path), headers: headers);
        case 'POST':
          response = await _client.post(_uri(path), headers: headers, body: encoded);
        case 'PUT':
          response = await _client.put(_uri(path), headers: headers, body: encoded);
        default:
          throw ArgumentError('unsupported method $method');
      }
    } catch (error) {
      throw ApiException.unreachable(
          'the service could not be reached: $error');
    }
    if (response.statusCode >= 200 && response.statusCode < 300) {
      if (response.body.isEmpty) return null;
      return jsonDecode(response.body);
    }
    throw ApiException(response.statusCode, _errorsOf(response.body));
  }

  Map<String, String> _errorsOf(String body) {
    try {
      final decoded = jsonDecode(body);
      if (decoded is Map && decoded['errors'] is Map) {
        return {
          for (final entry in (decoded['errors'] as Map).entries)
            entry.key.toString(): entry.value.toString(),
        };
      }
    } catch (_) {
      // A body that is not the envelope is reported as it stands rather than
      // swallowed: a client that showed nothing would be worse.
    }
    return {'request': body.isEmpty ? 'the service said nothing' : body};
  }

  @override
  Future<List<Consumer>> listConsumers({bool includeRetired = false}) async {
    final body = await _send('GET',
        '/api/consumers${includeRetired ? '?includeRetired=true' : ''}');
    return [
      for (final c in (body as Map)['consumers'] as List)
        Consumer.fromJson(c as Map<String, dynamic>),
    ];
  }

  @override
  Future<Consumer> updateConsumer(String code, ConsumerUpdate update) async {
    final body = await _send('PUT', '/api/consumers/${Uri.encodeComponent(code)}',
        update.toJson());
    return Consumer.fromJson((body as Map)['consumer'] as Map<String, dynamic>);
  }

  @override
  Future<Consumer> setConsumerActive(String code, {required bool active}) async {
    final body = await _send('PUT',
        '/api/consumers/${Uri.encodeComponent(code)}/active', {'active': active});
    return Consumer.fromJson((body as Map)['consumer'] as Map<String, dynamic>);
  }

  @override
  Future<List<Rule>> listRules({bool includeRetired = false}) async {
    final body = await _send(
        'GET', '/api/rules${includeRetired ? '?includeRetired=true' : ''}');
    return [
      for (final r in (body as Map)['rules'] as List)
        Rule.fromJson(r as Map<String, dynamic>),
    ];
  }

  @override
  Future<Rule> setRuleActive(String code, {required bool active}) async {
    final body = await _send('PUT',
        '/api/rules/${Uri.encodeComponent(code)}/active', {'active': active});
    return Rule.fromJson((body as Map)['rule'] as Map<String, dynamic>);
  }

  @override
  Future<List<Setting>> listSettings() async {
    final body = await _send('GET', '/api/settings');
    return [
      for (final s in (body as Map)['settings'] as List)
        Setting.fromJson(s as Map<String, dynamic>),
    ];
  }

  @override
  Future<Setting> updateSetting(String key, int valueInt) async {
    final body = await _send('PUT', '/api/settings/${Uri.encodeComponent(key)}',
        {'valueInt': valueInt});
    return Setting.fromJson((body as Map)['setting'] as Map<String, dynamic>);
  }

  @override
  Future<Report> read({
    required String filename,
    required String source,
    String keyColumn = '',
    String delimiter = '',
    PageConfig page = const PageConfig(),
  }) async {
    final body = await _send('POST', '/api/reads', {
      'filename': filename,
      'source': source,
      'keyColumn': keyColumn,
      'delimiter': delimiter,
      'pageMode': page.mode,
      'pageSize': page.size,
      'sortConsumer': page.sortConsumer,
      'cursorConsumer': page.cursorConsumer,
    });
    return Report.fromJson((body as Map)['report'] as Map<String, dynamic>);
  }

  @override
  Future<List<Run>> listRuns({int limit = 0}) async {
    final body =
        await _send('GET', '/api/runs${limit > 0 ? '?limit=$limit' : ''}');
    return [
      for (final r in (body as Map)['runs'] as List)
        Run.fromJson(r as Map<String, dynamic>),
    ];
  }

  @override
  Future<Run> getRun(int id) async {
    final body = await _send('GET', '/api/runs/$id');
    return Run.fromJson(body as Map<String, dynamic>);
  }

  @override
  Future<Run> createRun(RunDraft draft) async {
    final body = await _send('POST', '/api/runs', draft.toJson());
    return Run.fromJson(body as Map<String, dynamic>);
  }
}
