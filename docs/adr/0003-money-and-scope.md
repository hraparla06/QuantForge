# 0003 Money, quantities and initial scope

Use checked integer cents for posted USD totals, a separate fixed scale for shares and exact intermediate arithmetic for valuation and posting. Specify rounding and residual allocation before ledger implementation. Start with weighted-average cost basis for long-only cash paper portfolios. Keep market valuation and cost basis distinct.

PostgreSQL NUMERIC allows more precision and requires matching client arithmetic and serialization. FIFO requires lot tracking. Validate accounting examples and precision bounds before freezing the ledger contract.
