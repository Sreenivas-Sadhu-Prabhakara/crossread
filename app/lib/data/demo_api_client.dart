import '../domain/evaluate.dart';
import '../domain/models.dart';
import 'api_client.dart';
import 'demo_seed.dart';
import 'reference_seed.dart';

/// The published demonstration's service.
///
/// It holds the corpus and the sample runs in memory and computes every report
/// with the same engine in app/lib/domain that the interface would have got
/// from the Go service. Nothing here reaches a network, and nothing is kept
/// when the page is closed: an edit made on the demonstration lasts as long as
/// the tab does.
class DemoApiClient implements ApiClient {
  DemoApiClient() {
    for (final c in referenceConsumers) {
      _consumers[c.code] = c;
    }
    for (final r in referenceRules) {
      _rules[r.code] = r;
    }
    for (final s in referenceSettings) {
      _settings[s.key] = s;
    }
    for (final sample in demoSamples) {
      final report = _evaluate(ReadRequest(
        source: sample.source,
        filename: sample.filename,
        keyColumn: sample.keyColumn,
        page: sample.page,
      ));
      _runs.add(Run(
        id: _nextId++,
        reference: sample.reference,
        title: sample.title,
        filename: sample.filename,
        runDate: sample.runDate,
        delimiter: report.delimiter,
        keyColumn: report.keyColumnUsed,
        page: report.page,
        rowCount: report.rowCount,
        findingCount: report.findingCount,
        sourceText: sample.source,
        findings: report.findings,
      ));
    }
  }

  final Map<String, Consumer> _consumers = {};
  final Map<String, Rule> _rules = {};
  final Map<String, Setting> _settings = {};
  final List<Run> _runs = [];
  int _nextId = 1;

  Report _evaluate(ReadRequest request) => evaluate(
        request,
        _consumers.values.toList(),
        _rules,
        ReadSettings.from(_settings.values.toList()),
      );

  List<Consumer> get _ordered {
    final out = _consumers.values.toList()
      ..sort((a, b) => a.code.compareTo(b.code));
    return out;
  }

  @override
  Future<List<Consumer>> listConsumers({bool includeRetired = false}) async =>
      [for (final c in _ordered) if (includeRetired || c.active) c];

  @override
  Future<Consumer> updateConsumer(String code, ConsumerUpdate update) async {
    final existing = _consumers[code];
    if (existing == null) {
      throw ApiException(404, {'request': 'not found'});
    }
    final errors = update.validate();
    if (errors.isNotEmpty) throw ApiException(400, errors);
    final next = existing.copyWith(
      label: update.label,
      valueRegime: update.valueRegime,
      identityRegime: update.identityRegime,
      orderRegime: update.orderRegime,
      fixtureId: update.fixtureId,
      capturedBy: update.capturedBy,
      basis: update.basis,
      source: Source.user,
    );
    _consumers[code] = next;
    return next;
  }

  @override
  Future<Consumer> setConsumerActive(String code, {required bool active}) async {
    final existing = _consumers[code];
    if (existing == null) {
      throw ApiException(404, {'request': 'not found'});
    }
    final next = existing.copyWith(active: active, source: Source.user);
    _consumers[code] = next;
    return next;
  }

  @override
  Future<List<Rule>> listRules({bool includeRetired = false}) async {
    final out = _rules.values.where((r) => includeRetired || r.active).toList()
      ..sort((a, b) => a.code.compareTo(b.code));
    return out;
  }

  @override
  Future<Rule> setRuleActive(String code, {required bool active}) async {
    final existing = _rules[code];
    if (existing == null) {
      throw ApiException(404, {'request': 'not found'});
    }
    final next = existing.copyWith(active: active, source: Source.user);
    _rules[code] = next;
    return next;
  }

  @override
  Future<List<Setting>> listSettings() async {
    final out = _settings.values.toList()..sort((a, b) => a.key.compareTo(b.key));
    return out;
  }

  @override
  Future<Setting> updateSetting(String key, int valueInt) async {
    final existing = _settings[key];
    if (existing == null) {
      throw ApiException(404, {'request': 'not found'});
    }
    if (valueInt <= 0) {
      throw ApiException(400, {'valueInt': 'the value must be greater than zero'});
    }
    final next = existing.copyWith(valueInt: valueInt, source: Source.user);
    _settings[key] = next;
    return next;
  }

  @override
  Future<Report> read({
    required String filename,
    required String source,
    String keyColumn = '',
    String delimiter = '',
    PageConfig page = const PageConfig(),
  }) async {
    if (source.isEmpty) {
      throw ApiException(400, {'source': 'there is no file content to read'});
    }
    return _evaluate(ReadRequest(
      source: source,
      filename: filename.trim().isEmpty ? '(pasted text)' : filename,
      keyColumn: keyColumn,
      delimiter: delimiter,
      page: page,
    ));
  }

  @override
  Future<List<Run>> listRuns({int limit = 0}) async {
    final out = [..._runs]..sort((a, b) => b.id.compareTo(a.id));
    if (limit > 0 && out.length > limit) return out.sublist(0, limit);
    return [
      for (final r in out)
        Run(
          id: r.id, reference: r.reference, title: r.title,
          filename: r.filename, runDate: r.runDate, delimiter: r.delimiter,
          keyColumn: r.keyColumn, page: r.page, rowCount: r.rowCount,
          findingCount: r.findingCount,
        ),
    ];
  }

  @override
  Future<Run> getRun(int id) async {
    for (final r in _runs) {
      if (r.id == id) return r;
    }
    throw ApiException(404, {'request': 'not found'});
  }

  @override
  Future<Run> createRun(RunDraft draft) async {
    final errors = draft.validate();
    if (errors.isNotEmpty) throw ApiException(400, errors);
    for (final r in _runs) {
      if (r.reference.toLowerCase() == draft.reference.trim().toLowerCase()) {
        throw ApiException(409,
            {'reference': 'a saved run with this reference already exists'});
      }
    }
    final report = _evaluate(ReadRequest(
      source: draft.source,
      filename: draft.filename,
      keyColumn: draft.keyColumn,
      delimiter: draft.delimiter,
      page: draft.page,
    ));
    if (!report.read) {
      throw ApiException(400, {
        'source': report.unreadable
            ? 'this file could not be read as a delimited table: '
                '${report.unreadableReason}'
            : 'this file was not read, so there is no report to save',
      });
    }
    if (report.truncated) {
      throw ApiException(400, {
        'source': 'this file produced more findings than the limit in the '
            'settings, so the list is not the whole one and saving it would be '
            'saving a part as if it were all',
      });
    }
    if (report.excludedFromRollup > 0) {
      throw ApiException(400, {
        'source': 'this report carries findings from a consumer with no '
            'captured fixture; retire it or capture one, because a saved run '
            'must not record a guess beside a capture',
      });
    }
    final run = Run(
      id: _nextId++,
      reference: draft.reference.trim(),
      title: draft.title.trim(),
      filename: draft.filename.trim(),
      runDate: draft.runDate,
      delimiter: report.delimiter,
      keyColumn: report.keyColumnUsed,
      page: report.page,
      rowCount: report.rowCount,
      findingCount: report.findingCount,
      sourceText: draft.source,
      findings: report.findings,
    );
    _runs.add(run);
    return run;
  }
}
