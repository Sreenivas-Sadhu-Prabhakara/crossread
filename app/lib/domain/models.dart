import 'decimal.dart';

/// The marker that says a saved run is made up.
///
/// db/seed/demo.sql gives every run it inserts this prefix, and the interface
/// shows a SAMPLE marker on any run whose reference carries it. It only means
/// anything while both directions hold: a made-up run must always carry it, and
/// a real one must never be able to. The service refuses to save a run whose
/// reference starts with it, so nothing of somebody's own is ever shown to them
/// as fiction.
///
/// backend/domain declares the same string, and scripts/verify.sh fails the
/// build if the two disagree.
const String sampleReferencePrefix = 'DEMO-';

/// Where a row's current values came from.
enum Source {
  seed('seed'),
  user('user');

  const Source(this.wire);
  final String wire;

  static Source parse(String value) =>
      value == 'seed' ? Source.seed : Source.user;

  /// Whether the row still carries the shipped values.
  bool get isDefault => this == Source.seed;
}

/// How much a divergence costs the reader, on the four-way axis this app
/// defines and can settle from the file alone.
class Tier {
  const Tier(this.value);

  final int value;

  static const Tier rows = Tier(1);
  static const Tier values = Tier(2);
  static const Tier order = Tier(3);
  static const Tier file = Tier(4);

  static const int lowest = 1;
  static const int highest = 4;

  bool get known => value >= lowest && value <= highest;

  /// The tier in words, with its verb agreed to a count of findings.
  String phrase(int n) {
    final one = n == 1;
    switch (value) {
      case 1:
        return one ? 'changes which rows exist' : 'change which rows exist';
      case 2:
        return one
            ? 'changes a value and loses no row'
            : 'change a value and lose no row';
      case 3:
        return one ? 'changes only the order' : 'change only the order';
      case 4:
        return one
            ? 'is about the file itself, not about a disagreement'
            : 'are about the file itself, not about a disagreement';
      default:
        return one
            ? 'sits at a severity outside the four-way scale'
            : 'sit at a severity outside the four-way scale';
    }
  }

  /// The tier in words for one finding, which is how a screen showing one rule
  /// renders it.
  String get label => phrase(1);

  String get short {
    switch (value) {
      case 1:
        return 'rows';
      case 2:
        return 'value';
      case 3:
        return 'order';
      case 4:
        return 'file';
      default:
        return 'other';
    }
  }
}

/// How one cell's text becomes a value.
class ValueRegime {
  static const String text = 'text';
  static const String int64 = 'int64';
  static const String ieee754 = 'ieee754';
  static const String sig15 = 'sig15';
  static const String fixed2 = 'fixed_2dp';
  static const String none = 'none';

  static const List<String> all = [text, int64, ieee754, sig15, fixed2, none];
  static bool isKnown(String v) => all.contains(v);
  static bool isComputable(String v) => isKnown(v) && v != none;
}

/// When two key cells count as the same key.
class IdentityRegime {
  static const String exact = 'exact';
  static const String value = 'value';
  static const String asciiFold = 'ascii_fold';
  static const String none = 'none';

  static const List<String> all = [exact, value, asciiFold, none];
  static bool isKnown(String v) => all.contains(v);
  static bool isComputable(String v) => isKnown(v) && v != none;
}

/// How two keys are put in order.
class OrderRegime {
  static const String bytes = 'bytes';
  static const String asciiFold = 'ascii_fold';
  static const String value = 'value';
  static const String none = 'none';

  static const List<String> all = [bytes, asciiFold, value, none];
  static bool isKnown(String v) => all.contains(v);
  static bool isComputable(String v) => isKnown(v) && v != none;
}

/// The reading rule one shipped golden file was captured against.
class FixtureRegimes {
  const FixtureRegimes(this.value, this.identity, this.order);
  final String value;
  final String identity;
  final String order;
}

/// Every golden file this build carries under backend/domain/testdata, against
/// the reading rule it was captured for.
///
/// It is a port of shippedFixtures in backend/domain/consumer.go, and
/// app/test/data/seed_parity_test.dart fails if the two ever drift apart. The
/// browser demo evaluates in Dart, so without this table it would have gone on
/// calling an edited consumer verified while the server did not.
const Map<String, FixtureRegimes> shippedFixtures = <String, FixtureRegimes>{
  'fixture_bytes_exact.json':
      FixtureRegimes(ValueRegime.text, IdentityRegime.exact, OrderRegime.bytes),
  'fixture_ascii_ci.json': FixtureRegimes(
      ValueRegime.text, IdentityRegime.asciiFold, OrderRegime.asciiFold),
  'fixture_int64.json':
      FixtureRegimes(ValueRegime.int64, IdentityRegime.value, OrderRegime.value),
  'fixture_ieee754.json': FixtureRegimes(
      ValueRegime.ieee754, IdentityRegime.value, OrderRegime.value),
  'fixture_sig15.json':
      FixtureRegimes(ValueRegime.sig15, IdentityRegime.value, OrderRegime.value),
  'fixture_numeric2.json': FixtureRegimes(
      ValueRegime.fixed2, IdentityRegime.value, OrderRegime.value),
};

/// One row of the consumer corpus: one way of reading a delimited file.
class Consumer {
  const Consumer({
    required this.code,
    required this.label,
    required this.valueRegime,
    required this.identityRegime,
    required this.orderRegime,
    this.fixtureId = '',
    this.capturedBy = '',
    this.basis = '',
    this.active = true,
    this.source = Source.seed,
  });

  final String code;
  final String label;
  final String valueRegime;
  final String identityRegime;
  final String orderRegime;

  /// The golden file that was captured by running this rule through a second
  /// engine. A consumer with none is UNVERIFIED: the interface says so, and
  /// every finding it produces is kept out of the headline.
  final String fixtureId;

  /// Which engines produced that file.
  final String capturedBy;

  /// The reading rule in words.
  final String basis;

  final bool active;
  final Source source;

  /// Whether a golden fixture stands behind this consumer AS IT IS NOW WRITTEN.
  ///
  /// It is not enough that the row names a fixture. The name has to be one of
  /// the golden files this build actually replays on every test run, AND that
  /// file has to have been captured against the three regimes the row holds
  /// right now. Anything weaker would let an edit that rewrites the reading
  /// rule keep the previous rule's capture note, and the interface would go on
  /// saying a named golden file and two named engines stand behind a rule
  /// nobody ever ran.
  ///
  /// This is a port of Consumer.Verified in backend/domain/consumer.go, and
  /// [shippedFixtures] is a port of the table beside it.
  bool get verified {
    final want = shippedFixtures[fixtureId.trim()];
    if (want == null) return false;
    return want.value == valueRegime &&
        want.identity == identityRegime &&
        want.order == orderRegime;
  }

  /// The case that is worse than carrying no fixture at all: the row names a
  /// real golden file, and that file was captured against a different reading
  /// rule. The interface says so in those words rather than saying "nobody has
  /// run anything through this rule", because the reader is looking at a
  /// fixture name and needs to know why it does not count.
  bool get fixtureMismatch => fixtureId.trim().isNotEmpty && !verified;

  bool get computable =>
      ValueRegime.isComputable(valueRegime) &&
      IdentityRegime.isComputable(identityRegime) &&
      OrderRegime.isComputable(orderRegime);

  Consumer copyWith({
    String? label,
    String? valueRegime,
    String? identityRegime,
    String? orderRegime,
    String? fixtureId,
    String? capturedBy,
    String? basis,
    bool? active,
    Source? source,
  }) =>
      Consumer(
        code: code,
        label: label ?? this.label,
        valueRegime: valueRegime ?? this.valueRegime,
        identityRegime: identityRegime ?? this.identityRegime,
        orderRegime: orderRegime ?? this.orderRegime,
        fixtureId: fixtureId ?? this.fixtureId,
        capturedBy: capturedBy ?? this.capturedBy,
        basis: basis ?? this.basis,
        active: active ?? this.active,
        source: source ?? this.source,
      );

  factory Consumer.fromJson(Map<String, dynamic> json) => Consumer(
        code: json['code'] as String,
        label: json['label'] as String,
        valueRegime: json['valueRegime'] as String,
        identityRegime: json['identityRegime'] as String,
        orderRegime: json['orderRegime'] as String,
        fixtureId: (json['fixtureId'] ?? '') as String,
        capturedBy: (json['capturedBy'] ?? '') as String,
        basis: (json['basis'] ?? '') as String,
        active: json['active'] as bool,
        source: Source.parse(json['source'] as String),
      );
}

/// An edit to one consumer: the whole editable row.
class ConsumerUpdate {
  const ConsumerUpdate({
    required this.label,
    required this.valueRegime,
    required this.identityRegime,
    required this.orderRegime,
    required this.basis,
    this.fixtureId = '',
    this.capturedBy = '',
  });

  final String label;
  final String valueRegime;
  final String identityRegime;
  final String orderRegime;
  final String basis;
  final String fixtureId;
  final String capturedBy;

  Map<String, dynamic> toJson() => {
        'label': label,
        'valueRegime': valueRegime,
        'identityRegime': identityRegime,
        'orderRegime': orderRegime,
        'fixtureId': fixtureId,
        'capturedBy': capturedBy,
        'basis': basis,
      };

  /// The same checks the service applies, so a form can say what is wrong
  /// before it asks.
  Map<String, String> validate() {
    final errors = <String, String>{};
    void add(String field, String message) =>
        errors.putIfAbsent(field, () => message);

    if (label.trim().isEmpty || label.runes.length > 120) {
      add('label', 'the label must be between 1 and 120 characters');
    }
    if (!ValueRegime.isKnown(valueRegime)) {
      add('valueRegime',
          'this build reads values as one of: ${ValueRegime.all.join(', ')}');
    }
    if (!IdentityRegime.isKnown(identityRegime)) {
      add('identityRegime',
          'this build groups keys by one of: ${IdentityRegime.all.join(', ')}');
    }
    if (!OrderRegime.isKnown(orderRegime)) {
      add('orderRegime',
          'this build orders keys by one of: ${OrderRegime.all.join(', ')}');
    }
    if (basis.trim().isEmpty || basis.runes.length > 600) {
      add('basis', 'the reading rule must be between 1 and 600 characters');
    }
    return errors;
  }
}

/// One row of the divergence corpus: a thing this app is willing to say.
class Rule {
  const Rule({
    required this.code,
    required this.title,
    required this.tier,
    required this.meaning,
    required this.leavesOpen,
    this.active = true,
    this.source = Source.seed,
  });

  final String code;
  final String title;
  final Tier tier;
  final String meaning;

  /// What the finding does NOT settle. Every finding here says two readings
  /// differ; none says which reading is right.
  final String leavesOpen;

  final bool active;
  final Source source;

  Rule copyWith({
    String? title,
    Tier? tier,
    String? meaning,
    String? leavesOpen,
    bool? active,
    Source? source,
  }) =>
      Rule(
        code: code,
        title: title ?? this.title,
        tier: tier ?? this.tier,
        meaning: meaning ?? this.meaning,
        leavesOpen: leavesOpen ?? this.leavesOpen,
        active: active ?? this.active,
        source: source ?? this.source,
      );

  factory Rule.fromJson(Map<String, dynamic> json) => Rule(
        code: json['code'] as String,
        title: json['title'] as String,
        tier: Tier(json['tier'] as int),
        meaning: json['meaning'] as String,
        leavesOpen: json['leavesOpen'] as String,
        active: json['active'] as bool,
        source: Source.parse(json['source'] as String),
      );
}

/// Every code this engine can produce. The corpus is what the app is willing to
/// say; this is what the engine knows how to notice.
class RuleCodes {
  static const String keyMerge = 'CR-KEY-MERGE';
  static const String keyDistinctDrop = 'CR-KEY-DISTINCT-DROP';
  static const String keyRejected = 'CR-KEY-REJECTED';
  static const String pageSkip = 'CR-PAGE-SKIP';
  static const String pageDuplicate = 'CR-PAGE-DUPLICATE';
  static const String pageNoProgress = 'CR-PAGE-NO-PROGRESS';
  static const String cellRounded = 'CR-CELL-ROUNDED';
  static const String cellRejected = 'CR-CELL-REJECTED';
  static const String totalDiverges = 'CR-TOTAL-DIVERGES';
  static const String orderDiscordant = 'CR-ORDER-DISCORDANT';
  static const String keyDuplicateExact = 'CR-KEY-DUPLICATE-EXACT';
  static const String rowRagged = 'CR-ROW-RAGGED';
  static const String bomPresent = 'CR-BOM-PRESENT';
  static const String quoteLenient = 'CR-QUOTE-LENIENT';
  static const String consumerUnverified = 'CR-CONSUMER-UNVERIFIED';
  static const String consumerNoEngine = 'CR-CONSUMER-NO-ENGINE';
  static const String corpusTooSmall = 'CR-CORPUS-TOO-SMALL';

  static const List<String> all = [
    keyMerge,
    keyDistinctDrop,
    keyRejected,
    pageSkip,
    pageDuplicate,
    pageNoProgress,
    cellRounded,
    cellRejected,
    totalDiverges,
    orderDiscordant,
    keyDuplicateExact,
    rowRagged,
    bomPresent,
    quoteLenient,
    consumerUnverified,
    consumerNoEngine,
    corpusTooSmall,
  ];
}

/// One operational default.
class Setting {
  const Setting({
    required this.key,
    required this.label,
    required this.unit,
    required this.valueInt,
    this.source = Source.seed,
  });

  final String key;
  final String label;
  final String unit;
  final int valueInt;
  final Source source;

  Setting copyWith({int? valueInt, Source? source}) => Setting(
        key: key,
        label: label,
        unit: unit,
        valueInt: valueInt ?? this.valueInt,
        source: source ?? this.source,
      );

  factory Setting.fromJson(Map<String, dynamic> json) => Setting(
        key: json['key'] as String,
        label: json['label'] as String,
        unit: json['unit'] as String,
        valueInt: json['valueInt'] as int,
        source: Source.parse(json['source'] as String),
      );
}

/// The keys the settings are stored under.
class SettingKeys {
  static const String maxFindings = 'max_findings_per_report';
  static const String maxFileBytes = 'max_file_bytes';
  static const String maxRows = 'max_rows';
  static const String exampleKeys = 'example_keys_per_finding';
  static const String pageSize = 'page_size';
  static const String pageWalkMaxKeys = 'page_walk_max_keys';
}

/// The figures a run uses, resolved from the stored rows. A missing or
/// non-positive value falls back, so a corpus that has not been seeded yet
/// still produces a report rather than an error.
class ReadSettings {
  const ReadSettings({
    this.maxFindings = 500,
    this.maxFileBytes = 2000000,
    this.maxRows = 200000,
    this.exampleKeys = 5,
    this.pageSize = 100,
    this.pageWalkMaxKeys = 5000,
  });

  final int maxFindings;
  final int maxFileBytes;
  final int maxRows;
  final int exampleKeys;
  final int pageSize;
  final int pageWalkMaxKeys;

  factory ReadSettings.from(List<Setting> settings) {
    var out = const ReadSettings();
    for (final s in settings) {
      if (s.valueInt <= 0) continue;
      switch (s.key) {
        case SettingKeys.maxFindings:
          out = out._with(maxFindings: s.valueInt);
        case SettingKeys.maxFileBytes:
          out = out._with(maxFileBytes: s.valueInt);
        case SettingKeys.maxRows:
          out = out._with(maxRows: s.valueInt);
        case SettingKeys.exampleKeys:
          out = out._with(exampleKeys: s.valueInt);
        case SettingKeys.pageSize:
          out = out._with(pageSize: s.valueInt);
        case SettingKeys.pageWalkMaxKeys:
          out = out._with(pageWalkMaxKeys: s.valueInt);
      }
    }
    return out;
  }

  ReadSettings _with({
    int? maxFindings,
    int? maxFileBytes,
    int? maxRows,
    int? exampleKeys,
    int? pageSize,
    int? pageWalkMaxKeys,
  }) =>
      ReadSettings(
        maxFindings: maxFindings ?? this.maxFindings,
        maxFileBytes: maxFileBytes ?? this.maxFileBytes,
        maxRows: maxRows ?? this.maxRows,
        exampleKeys: exampleKeys ?? this.exampleKeys,
        pageSize: pageSize ?? this.pageSize,
        pageWalkMaxKeys: pageWalkMaxKeys ?? this.pageWalkMaxKeys,
      );
}

/// Which keyset-pagination configuration to walk.
class PageMode {
  static const String off = 'off';

  /// One mismatch: the server orders and compares under the same rule, and the
  /// reader believes a different one. A key can be served twice; it cannot be
  /// skipped.
  static const String single = 'single';

  /// Two rules in one query: the ORDER BY uses one and the cursor comparison
  /// uses another. This is the one that skips rows outright.
  static const String split = 'split';

  static const List<String> all = [off, single, split];
  static bool isKnown(String v) => all.contains(v);
}

/// The keyset walk a run was asked for.
class PageConfig {
  const PageConfig({
    this.mode = PageMode.off,
    this.size = 0,
    this.sortConsumer = '',
    this.cursorConsumer = '',
  });

  final String mode;
  final int size;
  final String sortConsumer;
  final String cursorConsumer;

  bool get walks => mode == PageMode.single || mode == PageMode.split;
}

/// One thing a run has to say. Every finding is an aggregate over the file.
class Finding {
  const Finding({
    required this.findingNo,
    required this.ruleCode,
    required this.tier,
    this.consumerCode = '',
    this.otherConsumer = '',
    this.row = 0,
    this.line = 0,
    this.column = '',
    this.affectedRows = 0,
    this.detail = '',
    this.evidence = '',
    this.ruleTitle = '',
    this.leavesOpen = '',
    this.inRollup = true,
  });

  final int findingNo;
  final String ruleCode;
  final String consumerCode;
  final String otherConsumer;

  /// The row and physical line the finding first touches, or zero when it is
  /// about the whole file.
  final int row;
  final int line;
  final String column;

  /// How many rows of the file the finding covers.
  final int affectedRows;
  final String detail;
  final String evidence;
  final Tier tier;
  final String ruleTitle;
  final String leavesOpen;

  /// False for a finding from a consumer with no captured fixture. Such a
  /// finding is shown, and is never counted in the headline.
  final bool inRollup;

  List<String> get evidenceLines =>
      evidence.isEmpty ? const [] : evidence.split('\n');

  factory Finding.fromJson(Map<String, dynamic> json) => Finding(
        findingNo: json['findingNo'] as int,
        ruleCode: json['ruleCode'] as String,
        consumerCode: (json['consumerCode'] ?? '') as String,
        otherConsumer: (json['otherConsumer'] ?? '') as String,
        row: json['row'] as int,
        line: json['line'] as int,
        column: (json['column'] ?? '') as String,
        affectedRows: json['affectedRows'] as int,
        detail: json['detail'] as String,
        evidence: (json['evidence'] ?? '') as String,
        tier: Tier(json['tier'] as int),
        ruleTitle: (json['ruleTitle'] ?? '') as String,
        leavesOpen: (json['leavesOpen'] ?? '') as String,
        inRollup: (json['inRollup'] ?? true) as bool,
      );
}

/// One sentence the app is willing to put in a headline.
class Consequence {
  const Consequence({
    required this.ruleCode,
    required this.sentence,
    required this.affectedRows,
  });

  final String ruleCode;
  final String sentence;
  final int affectedRows;

  factory Consequence.fromJson(Map<String, dynamic> json) => Consequence(
        ruleCode: json['ruleCode'] as String,
        sentence: json['sentence'] as String,
        affectedRows: json['affectedRows'] as int,
      );
}

/// Everything one run found.
class Report {
  const Report({
    required this.filename,
    required this.delimiter,
    required this.keyColumn,
    required this.keyColumnUsed,
    required this.findings,
    this.keyColumnNote = '',
    this.lineCount = 0,
    this.rowCount = 0,
    this.columnCount = 0,
    this.distinctKeys = 0,
    this.consumersConsidered = 0,
    this.consumersVerified = 0,
    this.rulesConsidered = 0,
    this.consequences = const [],
    this.excludedFromRollup = 0,
    this.truncated = false,
    this.truncatedAt = 0,
    this.tooLarge = false,
    this.sizeBytes = 0,
    this.limitBytes = 0,
    this.tooManyRows = false,
    this.rowLimit = 0,
    this.unreadable = false,
    this.unreadableReason = '',
    this.notComparable = false,
    this.page = const PageConfig(),
    this.pageNote = '',
    this.text = '',
  });

  final String filename;
  final String delimiter;
  final String keyColumn;
  final String keyColumnUsed;
  final String keyColumnNote;
  final int lineCount;
  final int rowCount;
  final int columnCount;
  final int distinctKeys;
  final int consumersConsidered;
  final int consumersVerified;
  final int rulesConsidered;
  final List<Finding> findings;
  final List<Consequence> consequences;
  final int excludedFromRollup;
  final bool truncated;
  final int truncatedAt;
  final bool tooLarge;
  final int sizeBytes;
  final int limitBytes;
  final bool tooManyRows;
  final int rowLimit;
  final bool unreadable;
  final String unreadableReason;
  final bool notComparable;
  final PageConfig page;
  final String pageNote;
  final String text;

  bool get read => !tooLarge && !tooManyRows && !unreadable;
  bool get clean => read && !notComparable && findings.isEmpty;
  int get findingCount => findings.length;

  int countAtTier(Tier tier) =>
      findings.where((f) => f.tier.value == tier.value).length;

  factory Report.fromJson(Map<String, dynamic> json) => Report(
        filename: json['filename'] as String,
        delimiter: json['delimiter'] as String,
        keyColumn: (json['keyColumn'] ?? '') as String,
        keyColumnUsed: (json['keyColumnUsed'] ?? '') as String,
        keyColumnNote: (json['keyColumnNote'] ?? '') as String,
        lineCount: json['lineCount'] as int,
        rowCount: json['rowCount'] as int,
        columnCount: json['columnCount'] as int,
        distinctKeys: json['distinctKeys'] as int,
        consumersConsidered: json['consumersConsidered'] as int,
        consumersVerified: json['consumersVerified'] as int,
        rulesConsidered: json['rulesConsidered'] as int,
        findings: [
          for (final f in json['findings'] as List)
            Finding.fromJson(f as Map<String, dynamic>),
        ],
        consequences: [
          for (final c in (json['consequences'] ?? []) as List)
            Consequence.fromJson(c as Map<String, dynamic>),
        ],
        excludedFromRollup: json['excludedFromRollup'] as int,
        truncated: json['truncated'] as bool,
        truncatedAt: json['truncatedAt'] as int,
        tooLarge: json['tooLarge'] as bool,
        sizeBytes: json['sizeBytes'] as int,
        limitBytes: json['limitBytes'] as int,
        tooManyRows: json['tooManyRows'] as bool,
        rowLimit: json['rowLimit'] as int,
        unreadable: json['unreadable'] as bool,
        unreadableReason: (json['unreadableReason'] ?? '') as String,
        notComparable: json['notComparable'] as bool,
        page: PageConfig(
          mode: (json['pageMode'] ?? PageMode.off) as String,
          size: (json['pageSize'] ?? 0) as int,
          sortConsumer: (json['sortConsumer'] ?? '') as String,
          cursorConsumer: (json['cursorConsumer'] ?? '') as String,
        ),
        pageNote: (json['pageNote'] ?? '') as String,
        text: (json['text'] ?? '') as String,
      );
}

/// A saved run.
class Run {
  const Run({
    required this.id,
    required this.reference,
    required this.title,
    required this.filename,
    required this.runDate,
    required this.rowCount,
    required this.findingCount,
    this.delimiter = '',
    this.keyColumn = '',
    this.page = const PageConfig(),
    this.sourceText = '',
    this.findings = const [],
  });

  final int id;
  final String reference;
  final String title;
  final String filename;
  final String runDate;
  final String delimiter;
  final String keyColumn;
  final PageConfig page;
  final int rowCount;
  final int findingCount;
  final String sourceText;
  final List<Finding> findings;

  bool get isSample =>
      reference.toUpperCase().startsWith(sampleReferencePrefix);

  factory Run.fromJson(Map<String, dynamic> json) => Run(
        id: json['id'] as int,
        reference: json['reference'] as String,
        title: json['title'] as String,
        filename: json['filename'] as String,
        runDate: json['runDate'] as String,
        delimiter: (json['delimiter'] ?? '') as String,
        keyColumn: (json['keyColumn'] ?? '') as String,
        page: PageConfig(
          mode: (json['pageMode'] ?? PageMode.off) as String,
          size: (json['pageSize'] ?? 0) as int,
          sortConsumer: (json['sortConsumer'] ?? '') as String,
          cursorConsumer: (json['cursorConsumer'] ?? '') as String,
        ),
        rowCount: json['rowCount'] as int,
        findingCount: json['findingCount'] as int,
        sourceText: (json['sourceText'] ?? '') as String,
        findings: [
          for (final f in (json['findings'] ?? []) as List)
            Finding.fromJson(f as Map<String, dynamic>),
        ],
      );
}

/// A run somebody asked to save.
class RunDraft {
  const RunDraft({
    required this.reference,
    required this.title,
    required this.filename,
    required this.runDate,
    required this.source,
    this.keyColumn = '',
    this.delimiter = '',
    this.page = const PageConfig(),
  });

  final String reference;
  final String title;
  final String filename;
  final String runDate;
  final String source;
  final String keyColumn;
  final String delimiter;
  final PageConfig page;

  Map<String, dynamic> toJson() => {
        'reference': reference,
        'title': title,
        'filename': filename,
        'runDate': runDate,
        'source': source,
        'keyColumn': keyColumn,
        'delimiter': delimiter,
        'pageMode': page.mode,
        'pageSize': page.size,
        'sortConsumer': page.sortConsumer,
        'cursorConsumer': page.cursorConsumer,
      };

  /// The same checks the service applies.
  Map<String, String> validate() {
    final errors = <String, String>{};
    void add(String field, String message) =>
        errors.putIfAbsent(field, () => message);

    final ref = reference.trim();
    if (ref.isEmpty) {
      add('reference', 'a reference is needed so the run can be found again');
    } else if (ref.runes.length > 40) {
      add('reference', 'the reference must be 40 characters or fewer');
    } else if (ref.toUpperCase().startsWith(sampleReferencePrefix)) {
      add('reference',
          'a reference starting with $sampleReferencePrefix is reserved for '
          'the sample runs, which are made up');
    }
    if (title.trim().isEmpty || title.runes.length > 120) {
      add('title', 'the title must be between 1 and 120 characters');
    }
    if (filename.trim().isEmpty || filename.runes.length > 200) {
      add('filename', 'the file name must be between 1 and 200 characters');
    }
    if (!_isDate(runDate)) {
      add('runDate', 'the date the file was read is needed, as YYYY-MM-DD');
    }
    if (source.isEmpty) {
      add('source', 'there is no file content to read');
    }
    return errors;
  }
}

/// A strict YYYY-MM-DD check, month and day ranges included. A shape check is
/// never a semantic rule.
bool _isDate(String s) {
  if (s.length != 10 || s[4] != '-' || s[7] != '-') return false;
  final year = int.tryParse(s.substring(0, 4));
  final month = int.tryParse(s.substring(5, 7));
  final day = int.tryParse(s.substring(8, 10));
  if (year == null || month == null || day == null) return false;
  if (year < 1900 || year > 2999 || month < 1 || month > 12) return false;
  const lengths = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  var last = lengths[month - 1];
  final leap = year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
  if (month == 2 && leap) last = 29;
  return day >= 1 && day <= last;
}

/// Exposed so the form and the tests use the same check.
bool isCalendarDate(String s) => _isDate(s);

/// A reading of one cell under one consumer: what it made of it, and what it
/// would write back out.
class Reading {
  const Reading({
    required this.text,
    this.canonical = '',
    this.ok = false,
    this.reason = '',
    this.numeric = false,
    this.exact,
    this.canon,
  });

  final String text;
  final String canonical;
  final bool ok;
  final String reason;
  final bool numeric;

  /// The number the cell spells, held exactly, whatever the consumer made of it.
  final Decimal? exact;

  /// The canonical form read back as a numeral, which is what a reading is
  /// ordered by.
  final Decimal? canon;

  /// Whether this consumer writes the cell back out as a DIFFERENT NUMBER, and
  /// how many leading significant digits the two still share.
  (bool, int) get rewritten {
    final was = exact;
    if (!ok || !numeric || was == null) return (false, 0);
    final got = parseDecimal(canonical.trim());
    if (got == null) return (false, 0);
    if (was.equalTo(got)) return (false, was.digits.length);
    return (true, agreeingDigits(was, got));
  }
}
