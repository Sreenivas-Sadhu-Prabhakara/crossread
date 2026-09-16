import 'models.dart';
import 'pricing.dart';

/// Input validation, ported from the `Validate` methods in
/// backend/domain/rate.go and backend/domain/job.go.
///
/// The service validates every request again on arrival — this is not a
/// substitute for that, and nothing here is trusted by the Go side. It is here
/// so the demo build refuses exactly what the real service refuses, and so a
/// form can name the field before a round trip.

/// Field name to the reason it was rejected. The first reason recorded for a
/// field wins, so a later, vaguer check cannot mask a specific one.
typedef FieldErrors = Map<String, String>;

void _add(FieldErrors errs, String field, String message) {
  errs.putIfAbsent(field, () => message);
}

/// Checks a rate-card edit. Lengths are counted in characters, not bytes: the
/// column constraints use SQL `length()`, and a Devanagari label is multi-byte.
FieldErrors validateRateUpdate(RateUpdate u) {
  final errs = <String, String>{};
  final labelLength = u.label.runes.length;
  if (labelLength < 1 || labelLength > 120) {
    _add(errs, 'label', 'Label must be between 1 and 120 characters.');
  }
  final unitLength = u.unit.runes.length;
  if (unitLength < 1 || unitLength > 24) {
    _add(errs, 'unit', 'Unit must be between 1 and 24 characters.');
  }
  if (u.ratePaise < 0) {
    _add(errs, 'ratePaise', 'Rate cannot be negative.');
  }
  if (u.ratePaise > maxRatePaise) {
    _add(errs, 'ratePaise', 'Rate is above the highest rate this app carries.');
  }
  if (u.minQtyMilli < 0) {
    _add(errs, 'minQtyMilli', 'Minimum quantity cannot be negative.');
  }
  if (u.stepQtyMilli <= 0) {
    _add(errs, 'stepQtyMilli', 'Billing step must be greater than zero.');
  }
  if (u.maxQtyMilli < u.minQtyMilli) {
    _add(errs, 'maxQtyMilli',
        'Maximum quantity cannot be below the minimum quantity.');
  }
  if (u.maxQtyMilli > maxQuantityMilli) {
    _add(errs, 'maxQtyMilli',
        'Maximum quantity is above the highest quantity this app carries.');
  }
  return errs;
}

/// Checks a job against the same rules the column constraints enforce, plus the
/// cross-field rules no column constraint can express.
FieldErrors validateJobDraft(JobDraft draft) {
  final errs = <String, String>{};

  final referenceLength = draft.reference.runes.length;
  if (referenceLength < 1 || referenceLength > 40) {
    _add(errs, 'reference', 'Reference must be between 1 and 40 characters.');
  }
  final titleLength = draft.title.runes.length;
  if (titleLength < 1 || titleLength > 120) {
    _add(errs, 'title', 'Title must be between 1 and 120 characters.');
  }
  if (draft.customer.runes.length > 120) {
    _add(errs, 'customer', 'Customer must be at most 120 characters.');
  }
  if (draft.notes.runes.length > 2000) {
    _add(errs, 'notes', 'Notes must be at most 2000 characters.');
  }
  if (draft.jobDate.isZero) {
    _add(errs, 'jobDate', 'Job date is required, as YYYY-MM-DD.');
  }
  if (draft.lines.isEmpty) {
    _add(errs, 'lines', 'A job needs at least one line item.');
  }
  if (draft.lines.length > maxJobLines) {
    _add(errs, 'lines',
        'A job can carry at most $maxJobLines line items.');
  }

  final seen = <String>{};
  for (var i = 0; i < draft.lines.length; i++) {
    final line = draft.lines[i];
    final field = 'lines[$i]';
    final codeLength = line.rateCode.runes.length;
    if (codeLength < 1 || codeLength > 64) {
      _add(errs, '$field.rateCode',
          'Rate code must be between 1 and 64 characters.');
    }
    if (line.description.runes.length > 200) {
      _add(errs, '$field.description',
          'Description must be at most 200 characters.');
    }
    if (line.quantityMilli <= 0) {
      _add(errs, '$field.quantityMilli',
          'Quantity must be greater than zero.');
    }
    if (line.quantityMilli > maxQuantityMilli) {
      _add(errs, '$field.quantityMilli',
          'Quantity is above the highest quantity this app carries.');
    }
    if (seen.contains(line.rateCode)) {
      _add(errs, '$field.rateCode',
          'The same rate appears on more than one line; combine them.');
    }
    seen.add(line.rateCode);
  }

  return errs;
}
