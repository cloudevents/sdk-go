# Changelog

## Unreleased

### Fixed

- Reject fractional numeric attribute values in `types.Validate` instead of
  silently truncating them to `int32`. This also affects `SetExtension`,
  `ToInteger`, `Format`, binary-mode message decoding, and protocol bindings
  such as AMQP application properties. Finite whole-number floats within the
  `int32` range remain supported.
- Require decimal integer strings in `types.ParseInteger` and string inputs to
  `ToInteger`. Fractional, decimal-point, and exponent forms now return errors,
  including fractions that would round to an integer through `float64`.
  Consumers relying on the old truncation must validate or intentionally
  normalize values before passing them to the SDK. This follows the JSON
  decoder validation introduced in #1354.
