import '../domain/models.dart';

/// Everything the screens need from the service, declared once.
///
/// There are two implementations behind this one interface: [HttpApiClient],
/// which talks to the Go binary on localhost, and [DemoApiClient], which is an
/// in-memory Dart implementation seeded with the same values as
/// db/seed/reference.sql and db/seed/demo.sql. The screens are identical in
/// both; nothing above this line knows which one it has.
abstract class ApiClient {
  /// The rate card, ordered by code. Retired rows are included only when
  /// [includeRetired] is true.
  Future<List<Rate>> listRates({bool includeRetired = false});

  /// Replaces the editable fields of one rate. The write marks the row as the
  /// shopkeeper's, permanently: the next reference seed will not touch it
  /// again, and nothing anywhere sets a row back to a shipped default.
  Future<Rate> updateRate(String code, RateUpdate update);

  /// Retires or restores one rate. Retiring is how a reference row is taken out
  /// of use; deleting it would only invite the next reference seed to put it
  /// back.
  Future<Rate> setRateActive(String code, {required bool active});

  /// The whole-job pricing settings, ordered by key.
  Future<List<Setting>> listSettings();

  /// Replaces one setting's value and marks the row as the shopkeeper's.
  Future<Setting> updateSetting(String key, int valueInt);

  /// Prices a job without saving it.
  Future<Quote> estimate({
    required String jobDate,
    required List<LineDraft> lines,
  });

  /// Saved jobs, newest first, without their lines. A [limit] of zero means the
  /// service's own default.
  Future<List<Job>> listJobs({int limit = 0});

  /// One saved job with its lines.
  Future<Job> getJob(int id);

  /// Saves a job at the price it was quoted.
  Future<Job> createJob(JobDraft draft);
}

/// A request the service refused.
///
/// [fieldErrors] is the service's own `{"errors":{"field":"message"}}` body, so
/// a form can put each message against the input that caused it instead of
/// showing one lump of text. [statusCode] is 0 when the request never reached
/// the service at all.
class ApiException implements Exception {
  ApiException(this.statusCode, this.fieldErrors);

  /// A failure that is nobody's field: the service could not be reached.
  ApiException.unreachable(String message)
      : statusCode = 0,
        fieldErrors = <String, String>{'request': message};

  final int statusCode;
  final Map<String, String> fieldErrors;

  /// Whether the service could not be reached at all.
  bool get isUnreachable => statusCode == 0;

  /// The message for [field], or null if that field was not the problem.
  String? forField(String field) => fieldErrors[field];

  /// Every message, in a stable order, for a summary line.
  @override
  String toString() {
    final keys = fieldErrors.keys.toList()..sort();
    return keys.map((k) => '${fieldErrors[k]}').join(' ');
  }
}
