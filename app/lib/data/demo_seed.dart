import '../domain/models.dart';

/// One made-up file the demonstration ships, and how it is read.
///
/// Every one of them is self-evidently fictional: the references start with the
/// sample marker, the names in them are not names of anybody, and the interface
/// keeps a SAMPLE marker up while any of them are on screen.
///
/// The findings are NOT here. They are computed by the Dart engine from the
/// bytes below, and app/test/data/seed_parity_test.dart asserts that what it
/// computes is exactly what db/seed/demo.sql stored for the same bytes. A
/// demonstration that carried its own copy of the answers could drift from the
/// product without anything noticing.
class DemoSample {
  const DemoSample({
    required this.reference,
    required this.title,
    required this.filename,
    required this.runDate,
    required this.keyColumn,
    required this.source,
    this.page = const PageConfig(),
  });

  final String reference;
  final String title;
  final String filename;
  final String runDate;
  final String keyColumn;
  final String source;
  final PageConfig page;
}

/// The lines joined with CRLF, which is what a file exported from a spreadsheet
/// actually carries, and what db/seed/demo.sql stores.
String _crlf(List<String> lines) => '${lines.join('\r\n')}\r\n';

final List<DemoSample> demoSamples = [
  DemoSample(
    reference: '${sampleReferencePrefix}0001',
    title: 'Sample: an order export whose ids are too long for a double',
    filename: 'sample-orders.csv',
    runDate: '2026-02-03',
    keyColumn: 'order_id',
    source: _crlf([
      'order_id,customer,amount',
      '9007199254740993,Sample Trading,1.005',
      '9007199254740992,SAMPLE TRADING,2.675',
      '1000000000000000001,Made Up Supplies,10.00',
      '1000000000000000002,made up supplies,0.1',
      '7,Not A Real Firm,0.2',
    ]),
  ),
  DemoSample(
    reference: '${sampleReferencePrefix}0002',
    title: 'Sample: a file every consumer reads the same way',
    filename: 'sample-agreed.csv',
    runDate: '2026-02-03',
    keyColumn: 'id',
    source: _crlf(['id,amount', '1,10', '2,20', '3,30']),
  ),
  DemoSample(
    reference: '${sampleReferencePrefix}0004',
    title: 'Sample: one of everything, so every sentence is read once in the singular',
    filename: 'sample-singular.csv',
    runDate: '2026-02-05',
    keyColumn: 'id',
    source: _crlf([
      'id,amount,note',
      'A-1,1.005,first',
      'a-1,2,second',
      'A-1,3,third',
      'B-2,4,fourth,extra',
    ]),
  ),
  DemoSample(
    reference: '${sampleReferencePrefix}0003',
    title: 'Sample: paging with the ORDER BY and the cursor under two rules',
    filename: 'sample-paging.csv',
    runDate: '2026-02-04',
    keyColumn: 'page_key',
    page: const PageConfig(
      mode: PageMode.split,
      size: 2,
      sortConsumer: 'ascii_ci',
      cursorConsumer: 'bytes_exact',
    ),
    source: _crlf([
      'page_key',
      'apple',
      'Banana',
      'Cherry',
      'date',
      'Elder',
    ]),
  ),
];
