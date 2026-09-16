import 'dart:convert';

import 'package:http/http.dart' as http;

import '../domain/models.dart';
import 'api_client.dart';

/// Talks to the Go service.
///
/// The service serves this interface itself, so the default base URL is empty
/// and every request is relative: the page is already on the right origin, and
/// hard-coding a port would break the moment the server is started on another
/// one.
class HttpApiClient implements ApiClient {
  HttpApiClient({
    String baseUrl = '',
    http.Client? client,
    this.profileId = 1,
  })  : _baseUrl = _stripTrailingSlash(baseUrl),
        _client = client ?? http.Client();

  final String _baseUrl;
  final http.Client _client;

  /// The profile every request is scoped to. A one-shop install runs one, but
  /// it is always sent, because every query on the other side filters on it.
  final int profileId;

  static String _stripTrailingSlash(String s) =>
      s.endsWith('/') ? s.substring(0, s.length - 1) : s;

  Map<String, String> get _headers => <String, String>{
        'Content-Type': 'application/json; charset=utf-8',
        'Accept': 'application/json',
        'X-Profile-Id': '$profileId',
      };

  Uri _uri(String path, [Map<String, String>? query]) => Uri.parse(
        '$_baseUrl$path',
      ).replace(queryParameters: query == null || query.isEmpty ? null : query);

  @override
  Future<List<Rate>> listRates({bool includeRetired = false}) async {
    final body = await _send(
      () => _client.get(
        _uri('/api/rates', includeRetired ? {'includeRetired': 'true'} : null),
        headers: _headers,
      ),
    );
    final rates = body['rates'] as List<dynamic>? ?? <dynamic>[];
    return rates
        .map((r) => Rate.fromJson(r as Map<String, dynamic>))
        .toList(growable: false);
  }

  @override
  Future<Rate> updateRate(String code, RateUpdate update) async {
    final body = await _send(
      () => _client.put(
        _uri('/api/rates/${Uri.encodeComponent(code)}'),
        headers: _headers,
        body: jsonEncode(update.toJson()),
      ),
    );
    return Rate.fromJson(body);
  }

  @override
  Future<Rate> setRateActive(String code, {required bool active}) async {
    final body = await _send(
      () => _client.put(
        _uri('/api/rates/${Uri.encodeComponent(code)}/active'),
        headers: _headers,
        body: jsonEncode(<String, dynamic>{'active': active}),
      ),
    );
    return Rate.fromJson(body);
  }

  @override
  Future<List<Setting>> listSettings() async {
    final body = await _send(
      () => _client.get(_uri('/api/settings'), headers: _headers),
    );
    final settings = body['settings'] as List<dynamic>? ?? <dynamic>[];
    return settings
        .map((s) => Setting.fromJson(s as Map<String, dynamic>))
        .toList(growable: false);
  }

  @override
  Future<Setting> updateSetting(String key, int valueInt) async {
    final body = await _send(
      () => _client.put(
        _uri('/api/settings/${Uri.encodeComponent(key)}'),
        headers: _headers,
        body: jsonEncode(<String, dynamic>{'valueInt': valueInt}),
      ),
    );
    return Setting.fromJson(body);
  }

  @override
  Future<Quote> estimate({
    required String jobDate,
    required List<LineDraft> lines,
  }) async {
    final body = await _send(
      () => _client.post(
        _uri('/api/quotes/estimate'),
        headers: _headers,
        body: jsonEncode(<String, dynamic>{
          'jobDate': jobDate,
          'lines': lines.map((l) => l.toJson()).toList(),
        }),
      ),
    );
    return Quote.fromJson(body);
  }

  @override
  Future<List<Job>> listJobs({int limit = 0}) async {
    final body = await _send(
      () => _client.get(
        _uri('/api/jobs', limit > 0 ? {'limit': '$limit'} : null),
        headers: _headers,
      ),
    );
    final jobs = body['jobs'] as List<dynamic>? ?? <dynamic>[];
    return jobs
        .map((j) => Job.fromJson(j as Map<String, dynamic>))
        .toList(growable: false);
  }

  @override
  Future<Job> getJob(int id) async {
    final body = await _send(
      () => _client.get(_uri('/api/jobs/$id'), headers: _headers),
    );
    return Job.fromJson(body);
  }

  @override
  Future<Job> createJob(JobDraft draft) async {
    final body = await _send(
      () => _client.post(
        _uri('/api/jobs'),
        headers: _headers,
        body: jsonEncode(draft.toJson()),
      ),
    );
    return Job.fromJson(body);
  }

  /// Runs one request and returns its decoded object, or throws an
  /// [ApiException] carrying the service's field errors.
  ///
  /// A transport failure is reported as unreachable rather than as a status,
  /// because the two mean different things to the person looking at the screen:
  /// one says the shop's figures were refused, the other says the service is
  /// not running.
  Future<Map<String, dynamic>> _send(
    Future<http.Response> Function() request,
  ) async {
    late final http.Response response;
    try {
      response = await request();
    } on http.ClientException catch (e) {
      throw ApiException.unreachable(
        'The pricing service did not answer: ${e.message}',
      );
    } on FormatException catch (e) {
      throw ApiException.unreachable(
        'The pricing service address is not usable: ${e.message}',
      );
    }

    final decoded = _decode(response);
    if (response.statusCode >= 200 && response.statusCode < 300) {
      return decoded;
    }
    throw ApiException(response.statusCode, _fieldErrors(decoded));
  }

  Map<String, dynamic> _decode(http.Response response) {
    if (response.body.isEmpty) {
      return <String, dynamic>{};
    }
    try {
      final decoded = jsonDecode(response.body);
      return decoded is Map<String, dynamic> ? decoded : <String, dynamic>{};
    } on FormatException {
      return <String, dynamic>{};
    }
  }

  /// Reads the `{"errors":{...}}` envelope every non-2xx response carries. A
  /// response without one still produces a message, so a failure is never shown
  /// as a blank.
  Map<String, String> _fieldErrors(Map<String, dynamic> body) {
    final errors = body['errors'];
    if (errors is Map<String, dynamic> && errors.isNotEmpty) {
      return errors.map((k, v) => MapEntry(k, '$v'));
    }
    return <String, String>{'request': 'The request could not be completed.'};
  }
}
