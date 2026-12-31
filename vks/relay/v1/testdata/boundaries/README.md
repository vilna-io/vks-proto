# Signer validation boundary corpus

cases.json inventories each textproto's expected validity and exact field/rule.
Each case starts from the reviewed positive message in ../structural and changes
one constraint at a time. Negative cases must report only the named field and rule;
otherwise the test rejects a refusal caused by unrelated missing fields.

The matrix covers token/endpoint absence and empty values; enrollment time presence
with explicit zero allowed; hello and envelope protocol version required and greater
than 0, with 1 valid and a number above one schema-valid; persisted generation0..MaxInt64; well-sized malformed
hash spelling; absent/empty/valid/malformed optional error axes; backend
descriptors 1..8 with suite pattern and byte bounds; name and error message at most
256 bytes; quorum1..5 without duplicates; quorum signature at most 256 bytes;
acceptance canonical at most 206 bytes; acceptance maximum5 and lookup/bundle maximum64.
ProtocolError generationMaxUint64 remains valid because it is diagnostic correlation,
not a persisted session fence. Existing fixtures separately retain invalid display
metadata, epoch0, explicitfalse completion and unknown correlations.

Opaque canonical bytes are structural examples, not valid signed artifacts.
