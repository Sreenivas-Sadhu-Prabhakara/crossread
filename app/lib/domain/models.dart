import 'date.dart';

/// Where a row's current values came from.
///
/// This is the whole of the reference-seed merge rule as the interface sees it:
/// a `seed` row still carries the shipped default and the next reference seed
/// may update it; a `user` row is the shopkeeper's own figure and the seed will
/// never touch it again. Every screen that shows a reference-seeded value has
/// to say which of the two it is looking at.
enum Source {
  seed('seed'),
  user('user');

  const Source(this.wire);

  /// The value the API sends and accepts.
  final String wire;

  /// Whether the row still carries a shipped default.
  bool get isDefault => this == Source.seed;

  /// Parses the wire value. An unknown value is treated as the user's, which is
  /// the safe direction: a row wrongly shown as the shopkeeper's own figure
  /// invites a second look, a row wrongly shown as a default invites a shrug.
  static Source fromWire(String? s) =>
      s == Source.seed.wire ? Source.seed : Source.user;
}

/// One named unit rate on the rate card: what one hour, one sheet or one
/// running foot costs, and the quantity rules that go with it.
class Rate {
  const Rate({
    required this.code,
    required this.label,
    required this.unit,
    required this.ratePaise,
    required this.minQtyMilli,
    required this.stepQtyMilli,
    required this.maxQtyMilli,
    required this.active,
    required this.source,
  });

  final String code;
  final String label;
  final String unit;
  final int ratePaise;

  /// The smallest quantity this rate is ever billed at.
  final int minQtyMilli;

  /// The increment the quantity is billed in.
  final int stepQtyMilli;

  /// The largest quantity one line of this rate can carry.
  final int maxQtyMilli;
  final bool active;
  final Source source;

  bool get isDefault => source.isDefault;

  factory Rate.fromJson(Map<String, dynamic> json) => Rate(
        code: json['code'] as String,
        label: json['label'] as String,
        unit: json['unit'] as String,
        ratePaise: json['ratePaise'] as int,
        minQtyMilli: json['minQtyMilli'] as int,
        stepQtyMilli: json['stepQtyMilli'] as int,
        maxQtyMilli: json['maxQtyMilli'] as int,
        active: json['active'] as bool,
        source: Source.fromWire(json['source'] as String?),
      );

  Rate copyWith({
    String? label,
    String? unit,
    int? ratePaise,
    int? minQtyMilli,
    int? stepQtyMilli,
    int? maxQtyMilli,
    bool? active,
    Source? source,
  }) =>
      Rate(
        code: code,
        label: label ?? this.label,
        unit: unit ?? this.unit,
        ratePaise: ratePaise ?? this.ratePaise,
        minQtyMilli: minQtyMilli ?? this.minQtyMilli,
        stepQtyMilli: stepQtyMilli ?? this.stepQtyMilli,
        maxQtyMilli: maxQtyMilli ?? this.maxQtyMilli,
        active: active ?? this.active,
        source: source ?? this.source,
      );
}

/// An edit to one rate-card row. Every field is replaced, so there is no
/// partial update whose omitted fields have to be guessed at.
class RateUpdate {
  const RateUpdate({
    required this.label,
    required this.unit,
    required this.ratePaise,
    required this.minQtyMilli,
    required this.stepQtyMilli,
    required this.maxQtyMilli,
  });

  final String label;
  final String unit;
  final int ratePaise;
  final int minQtyMilli;
  final int stepQtyMilli;
  final int maxQtyMilli;

  Map<String, dynamic> toJson() => <String, dynamic>{
        'label': label,
        'unit': unit,
        'ratePaise': ratePaise,
        'minQtyMilli': minQtyMilli,
        'stepQtyMilli': stepQtyMilli,
        'maxQtyMilli': maxQtyMilli,
      };
}

/// Setting keys the pricing calculation reads.
const String settingMinimumJobChargePaise = 'minimum_job_charge_paise';
const String settingQuoteValidityDays = 'quote_validity_days';

/// One whole-job pricing setting. Reference-seeded, so it carries provenance
/// exactly as a rate does.
class Setting {
  const Setting({
    required this.key,
    required this.label,
    required this.unit,
    required this.valueInt,
    required this.source,
  });

  final String key;
  final String label;
  final String unit;
  final int valueInt;
  final Source source;

  bool get isDefault => source.isDefault;

  factory Setting.fromJson(Map<String, dynamic> json) => Setting(
        key: json['key'] as String,
        label: json['label'] as String,
        unit: json['unit'] as String,
        valueInt: json['valueInt'] as int,
        source: Source.fromWire(json['source'] as String?),
      );

  Setting copyWith({int? valueInt, Source? source}) => Setting(
        key: key,
        label: label,
        unit: unit,
        valueInt: valueInt ?? this.valueInt,
        source: source ?? this.source,
      );
}

/// The settings the calculation actually uses, resolved from the stored rows.
class PricingSettings {
  const PricingSettings({
    this.minimumJobChargePaise = 0,
    this.quoteValidityDays = 0,
  });

  /// The least any job is charged at. Zero means the shop has no minimum, not
  /// that the minimum is unknown.
  final int minimumJobChargePaise;

  /// How long a quoted price stands.
  final int quoteValidityDays;

  /// Resolves the stored rows. An unknown key is ignored and a missing key
  /// stays zero, so a settings table that has not been seeded yet produces a
  /// price with no minimum rather than an error. Ported from
  /// `domain.PricingSettingsFrom`.
  factory PricingSettings.from(List<Setting> settings) {
    var minimum = 0;
    var validity = 0;
    for (final s in settings) {
      if (s.key == settingMinimumJobChargePaise && s.valueInt > 0) {
        minimum = s.valueInt;
      } else if (s.key == settingQuoteValidityDays && s.valueInt > 0) {
        validity = s.valueInt;
      }
    }
    return PricingSettings(
      minimumJobChargePaise: minimum,
      quoteValidityDays: validity,
    );
  }
}

/// One requested line: a quantity of one rate-card rate. The price is not in
/// here — it comes from the rate card, so a customer cannot be quoted a rate
/// the shop does not have.
class LineDraft {
  const LineDraft({
    required this.rateCode,
    required this.description,
    required this.quantityMilli,
  });

  final String rateCode;
  final String description;
  final int quantityMilli;

  Map<String, dynamic> toJson() => <String, dynamic>{
        'rateCode': rateCode,
        'description': description,
        'quantityMilli': quantityMilli,
      };
}

/// A job as the shopkeeper entered it, on its way to being saved.
class JobDraft {
  const JobDraft({
    required this.reference,
    required this.title,
    required this.customer,
    required this.jobDate,
    required this.notes,
    required this.lines,
  });

  final String reference;
  final String title;
  final String customer;
  final JobDate jobDate;
  final String notes;
  final List<LineDraft> lines;

  Map<String, dynamic> toJson() => <String, dynamic>{
        'reference': reference,
        'title': title,
        'customer': customer,
        'jobDate': jobDate.toString(),
        'notes': notes,
        'lines': lines.map((l) => l.toJson()).toList(),
      };
}

/// One priced line.
///
/// The four flags are on it because a billed quantity that differs from the
/// requested one is a different figure, and the screen has to be able to say
/// which rule changed it.
class QuoteLine {
  const QuoteLine({
    required this.lineNo,
    required this.rateCode,
    required this.label,
    required this.description,
    required this.unit,
    required this.quantityMilli,
    required this.billedQuantityMilli,
    required this.unitRatePaise,
    required this.amountPaise,
    required this.minimumApplied,
    required this.roundedUpToStep,
    required this.clampedAtMaximum,
    required this.notBillable,
  });

  final int lineNo;
  final String rateCode;
  final String label;
  final String description;
  final String unit;
  final int quantityMilli;
  final int billedQuantityMilli;
  final int unitRatePaise;
  final int amountPaise;
  final bool minimumApplied;
  final bool roundedUpToStep;
  final bool clampedAtMaximum;
  final bool notBillable;

  /// Whether the billed quantity differs from the requested one for any reason.
  bool get adjusted =>
      notBillable || clampedAtMaximum || minimumApplied || roundedUpToStep;

  factory QuoteLine.fromJson(Map<String, dynamic> json) => QuoteLine(
        lineNo: json['lineNo'] as int,
        rateCode: json['rateCode'] as String,
        label: json['label'] as String,
        description: json['description'] as String,
        unit: json['unit'] as String,
        quantityMilli: json['quantityMilli'] as int,
        billedQuantityMilli: json['billedQuantityMilli'] as int,
        unitRatePaise: json['unitRatePaise'] as int,
        amountPaise: json['amountPaise'] as int,
        minimumApplied: json['minimumApplied'] as bool,
        roundedUpToStep: json['roundedUpToStep'] as bool,
        clampedAtMaximum: json['clampedAtMaximum'] as bool,
        notBillable: json['notBillable'] as bool,
      );
}

/// A priced job.
///
/// When [ok] is false there is no price: [totalPaise] is zero and [note]
/// carries the neutral wording the screen shows instead of a figure.
class Quote {
  const Quote({
    required this.lines,
    required this.subtotalPaise,
    required this.minimumChargePaise,
    required this.minimumApplied,
    required this.totalPaise,
    required this.billableLines,
    required this.validUntil,
    required this.ok,
    required this.note,
  });

  final List<QuoteLine> lines;
  final int subtotalPaise;
  final int minimumChargePaise;
  final bool minimumApplied;
  final int totalPaise;
  final int billableLines;
  final JobDate validUntil;
  final bool ok;
  final String note;

  factory Quote.fromJson(Map<String, dynamic> json) => Quote(
        lines: (json['lines'] as List<dynamic>? ?? <dynamic>[])
            .map((l) => QuoteLine.fromJson(l as Map<String, dynamic>))
            .toList(),
        subtotalPaise: json['subtotalPaise'] as int,
        minimumChargePaise: json['minimumChargePaise'] as int,
        minimumApplied: json['minimumApplied'] as bool,
        totalPaise: json['totalPaise'] as int,
        billableLines: json['billableLines'] as int,
        validUntil:
            JobDate.tryParse(json['validUntil'] as String? ?? '') ?? JobDate.zero,
        ok: json['ok'] as bool,
        note: json['note'] as String? ?? '',
      );
}

/// One saved line of a saved job. Every figure on it is a snapshot taken when
/// the job was priced, so an edit to the rate card cannot move a price a
/// customer has already been given.
class JobLine {
  const JobLine({
    required this.lineNo,
    required this.rateCode,
    required this.description,
    required this.unit,
    required this.quantityMilli,
    required this.billedQuantityMilli,
    required this.unitRatePaise,
    required this.amountPaise,
    required this.minimumApplied,
    required this.roundedUpToStep,
    required this.clampedAtMaximum,
  });

  final int lineNo;
  final String rateCode;
  final String description;
  final String unit;
  final int quantityMilli;
  final int billedQuantityMilli;
  final int unitRatePaise;
  final int amountPaise;
  final bool minimumApplied;
  final bool roundedUpToStep;
  final bool clampedAtMaximum;

  bool get adjusted => minimumApplied || roundedUpToStep || clampedAtMaximum;

  factory JobLine.fromJson(Map<String, dynamic> json) => JobLine(
        lineNo: json['lineNo'] as int,
        rateCode: json['rateCode'] as String,
        description: json['description'] as String,
        unit: json['unit'] as String,
        quantityMilli: json['quantityMilli'] as int,
        billedQuantityMilli: json['billedQuantityMilli'] as int,
        unitRatePaise: json['unitRatePaise'] as int,
        amountPaise: json['amountPaise'] as int,
        minimumApplied: json['minimumApplied'] as bool,
        roundedUpToStep: json['roundedUpToStep'] as bool,
        clampedAtMaximum: json['clampedAtMaximum'] as bool,
      );
}

/// A saved, priced job.
class Job {
  const Job({
    required this.id,
    required this.reference,
    required this.title,
    required this.customer,
    required this.jobDate,
    required this.validUntil,
    required this.notes,
    required this.subtotalPaise,
    required this.minimumChargePaise,
    required this.minimumApplied,
    required this.totalPaise,
    required this.lines,
  });

  final int id;
  final String reference;
  final String title;
  final String customer;
  final JobDate jobDate;
  final JobDate validUntil;
  final String notes;
  final int subtotalPaise;
  final int minimumChargePaise;
  final bool minimumApplied;
  final int totalPaise;

  /// Populated by [ApiClient.getJob] and left empty by [ApiClient.listJobs].
  final List<JobLine> lines;

  /// Whether this row came from the sample data the server applies under
  /// `--seed=demo`. The demo seed gives every one of its jobs this prefix, and
  /// the interface uses it to keep the SAMPLE banner up: a made-up job shown
  /// without a label is a false claim.
  bool get isSample => reference.startsWith(sampleReferencePrefix);

  /// The prefix db/seed/demo.sql gives every job it inserts.
  ///
  /// This one string is what separates fiction from the shop's own work, so it
  /// is held in three places that are checked against each other rather than in
  /// this one: `domain.SampleReferencePrefix` in the Go backend rejects a real
  /// job that tries to claim it, `scripts/verify.sh` check 28 reads the string
  /// out of both languages and out of the demo-seeded database and fails if any
  /// of the three disagree. An app that rewrites db/seed/demo.sql with its own
  /// trade's samples and forgets the prefix fails the gate rather than shipping
  /// invented jobs presented as real ones.
  static const String sampleReferencePrefix = 'DEMO-';

  factory Job.fromJson(Map<String, dynamic> json) => Job(
        id: json['id'] as int,
        reference: json['reference'] as String,
        title: json['title'] as String,
        customer: json['customer'] as String,
        jobDate: JobDate.tryParse(json['jobDate'] as String? ?? '') ?? JobDate.zero,
        validUntil:
            JobDate.tryParse(json['validUntil'] as String? ?? '') ?? JobDate.zero,
        notes: json['notes'] as String? ?? '',
        subtotalPaise: json['subtotalPaise'] as int,
        minimumChargePaise: json['minimumChargePaise'] as int,
        minimumApplied: json['minimumApplied'] as bool,
        totalPaise: json['totalPaise'] as int,
        lines: (json['lines'] as List<dynamic>? ?? <dynamic>[])
            .map((l) => JobLine.fromJson(l as Map<String, dynamic>))
            .toList(),
      );
}
