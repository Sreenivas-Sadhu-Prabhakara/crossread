import 'date.dart';
import 'models.dart';
import 'money.dart';

/// The pricing calculation, ported from backend/domain/pricing.go.
///
/// This is the one deliberate duplication in the app: the demo build has no Go
/// binary behind it, so the arithmetic the demo shows has to exist in Dart too.
/// It is kept small and pure, and test/domain/pricing_test.dart replays the Go
/// fixtures against it so the two cannot drift apart without a test going red.

/// The highest unit rate the app will carry, in paise.
const int maxRatePaise = 1000000000;

/// The highest quantity one line will carry, in thousandths of a unit.
const int maxQuantityMilli = 1000000000;

/// The largest number of line items one job can carry.
const int maxJobLines = 200;

/// The neutral wordings for the states that have no price.
const String noteNoLines = 'No line items entered — no price to show.';
const String noteNothingToBill =
    'No line item has a billable quantity — no price to show.';

/// What a rate's quantity rules did to a requested quantity, and which rule did
/// it.
///
/// At most one of [notBillable], [clampedAtMaximum], [minimumApplied] and
/// [roundedUpToStep] is true, and the true one names the rule that decided
/// [billedMilli]. A quantity that hit a boundary must never be rendered as an
/// ordinary number: it is a different figure from the one that was asked for,
/// and the screen has to say so.
class QuantityAdjustment {
  const QuantityAdjustment({
    required this.requestedMilli,
    this.billedMilli = 0,
    this.notBillable = false,
    this.clampedAtMaximum = false,
    this.minimumApplied = false,
    this.roundedUpToStep = false,
  });

  final int requestedMilli;
  final int billedMilli;

  /// The low boundary: nothing to bill. [billedMilli] is 0 and no minimum has
  /// been applied, because applying a minimum to a quantity of nothing would
  /// invent a charge.
  final bool notBillable;

  /// The high boundary: the rate's maximum decided the billed quantity, and it
  /// is below what was asked for.
  final bool clampedAtMaximum;

  /// The rate's minimum decided the billed quantity.
  final bool minimumApplied;

  /// The rate's billing step decided the billed quantity.
  final bool roundedUpToStep;

  bool get adjusted =>
      notBillable || clampedAtMaximum || minimumApplied || roundedUpToStep;
}

/// Applies a rate's quantity rules to a requested quantity.
///
/// The rules are applied in this order, and each one that fires clears the
/// flags of the rules before it, because only the last rule to touch the number
/// decided it:
///
///  1. requested <= 0        -> notBillable, billed 0
///  2. round up to the step  -> roundedUpToStep
///  3. raise to the minimum  -> minimumApplied
///  4. lower to the maximum  -> clampedAtMaximum
///  5. result still <= 0     -> notBillable, billed 0
///
/// Step 5 is reachable: a rate whose maximum is zero clamps everything to zero,
/// and a zero quantity billed silently at a positive rate would be a charge of
/// nothing presented as a charge.
QuantityAdjustment billQuantity(Rate rate, int requestedMilli) {
  if (requestedMilli <= 0) {
    return QuantityAdjustment(
      requestedMilli: requestedMilli,
      notBillable: true,
    );
  }

  // The column constraint keeps the step above zero. If a row ever arrives
  // without it, bill in whole thousandths rather than divide by zero.
  final step = rate.stepQtyMilli > 0 ? rate.stepQtyMilli : 1;

  var billed = _ceilToStep(requestedMilli, step);
  var roundedUpToStep = billed > requestedMilli;
  var minimumApplied = false;
  var clampedAtMaximum = false;

  if (billed < rate.minQtyMilli) {
    billed = rate.minQtyMilli;
    minimumApplied = true;
    roundedUpToStep = false;
  }

  if (billed > rate.maxQtyMilli) {
    billed = rate.maxQtyMilli;
    clampedAtMaximum = true;
    minimumApplied = false;
    roundedUpToStep = false;
  }

  if (billed <= 0) {
    return QuantityAdjustment(
      requestedMilli: requestedMilli,
      notBillable: true,
    );
  }

  return QuantityAdjustment(
    requestedMilli: requestedMilli,
    billedMilli: billed,
    roundedUpToStep: roundedUpToStep,
    minimumApplied: minimumApplied,
    clampedAtMaximum: clampedAtMaximum,
  );
}

/// Rounds [q] up to the next whole multiple of [step]. Both must be positive.
int _ceilToStep(int q, int step) {
  var whole = q ~/ step;
  if (q % step != 0) {
    whole++;
  }
  return whole * step;
}

/// The money a billed quantity at a unit rate comes to.
///
/// The quantity is in thousandths, so the product is divided by 1000. Integer
/// division truncates, which drops any fraction of a paisa: the computed amount
/// is never more than the exact product, and rounding can only ever favour the
/// customer.
int lineAmountPaise(int billedMilli, int ratePaise) {
  if (billedMilli <= 0 || ratePaise <= 0) {
    return 0;
  }
  return billedMilli * ratePaise ~/ quantityScale;
}

/// One line to be priced: a rate taken from the rate card, and how much of it
/// was asked for.
class QuoteLineInput {
  const QuoteLineInput({
    required this.rate,
    this.description = '',
    required this.quantityMilli,
  });

  final Rate rate;
  final String description;
  final int quantityMilli;
}

/// Everything the calculation needs. Nothing else is read: there is no clock,
/// no network and no global state in here, so the same input always produces
/// the same quote.
class QuoteInput {
  const QuoteInput({
    required this.jobDate,
    required this.settings,
    required this.lines,
  });

  final JobDate jobDate;
  final PricingSettings settings;
  final List<QuoteLineInput> lines;
}

/// Prices a job: every line is billed at its rate's quantity rules, the line
/// amounts are summed, and the shop's minimum charge is applied to the total if
/// the lines came to less than it.
///
/// The minimum charge is applied to the job, never to a line, and never to a
/// job with nothing billable on it.
Quote priceJob(QuoteInput input) {
  final lines = <QuoteLine>[];
  var subtotalPaise = 0;
  var billableLines = 0;

  for (var i = 0; i < input.lines.length; i++) {
    final li = input.lines[i];
    final adj = billQuantity(li.rate, li.quantityMilli);
    final line = QuoteLine(
      lineNo: i + 1,
      rateCode: li.rate.code,
      label: li.rate.label,
      description: li.description,
      unit: li.rate.unit,
      quantityMilli: li.quantityMilli,
      billedQuantityMilli: adj.billedMilli,
      unitRatePaise: li.rate.ratePaise,
      amountPaise: lineAmountPaise(adj.billedMilli, li.rate.ratePaise),
      minimumApplied: adj.minimumApplied,
      roundedUpToStep: adj.roundedUpToStep,
      clampedAtMaximum: adj.clampedAtMaximum,
      notBillable: adj.notBillable,
    );
    if (!line.notBillable) {
      billableLines++;
      subtotalPaise += line.amountPaise;
    }
    lines.add(line);
  }

  final minimumChargePaise = input.settings.minimumJobChargePaise;
  final validUntil = input.jobDate.addDays(input.settings.quoteValidityDays);

  // Degenerate inputs get a neutral state, never a computed verdict.
  if (input.lines.isEmpty) {
    return Quote(
      lines: lines,
      subtotalPaise: subtotalPaise,
      minimumChargePaise: minimumChargePaise,
      minimumApplied: false,
      totalPaise: 0,
      billableLines: 0,
      validUntil: validUntil,
      ok: false,
      note: noteNoLines,
    );
  }
  if (billableLines == 0) {
    return Quote(
      lines: lines,
      subtotalPaise: subtotalPaise,
      minimumChargePaise: minimumChargePaise,
      minimumApplied: false,
      totalPaise: 0,
      billableLines: 0,
      validUntil: validUntil,
      ok: false,
      note: noteNothingToBill,
    );
  }

  var totalPaise = subtotalPaise;
  var minimumApplied = false;
  if (minimumChargePaise > 0 && subtotalPaise < minimumChargePaise) {
    totalPaise = minimumChargePaise;
    minimumApplied = true;
  }

  return Quote(
    lines: lines,
    subtotalPaise: subtotalPaise,
    minimumChargePaise: minimumChargePaise,
    minimumApplied: minimumApplied,
    totalPaise: totalPaise,
    billableLines: billableLines,
    validUntil: validUntil,
    ok: true,
    note: '',
  );
}
