# Live research smoke

- Add an opt-in command that sends the synthetic research fixture through the
  normal Python worker with a caller-provided full model digest.
- Reject lexical fallback in the smoke command. Report elapsed time,
  verified event count, and abstentions without printing model output.
- Confirm an unavailable model cannot produce a successful smoke result.
  Run the offline research evaluation independently and document any local
  service access limits.
