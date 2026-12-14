# 0003 Money, quantities and initial scope

Use checked integer cents for posted USD totals, a separate fixed scale for shares and exact intermediate arithmetic for valuation and posting. Specify rounding and residual allocation before ledger implementation. Start with weighted-average cost basis for long-only cash paper portfolios. Keep market valuation and cost basis distinct.

PostgreSQL NUMERIC allows more precision and requires matching client arithmetic and serialization. FIFO requires lot tracking. Validate accounting examples and precision bounds before freezing the ledger contract.

The ledger uses half-to-even cents and share-millionths. Purchase fees are
expensed separately from weighted-average book basis. Partial sales round
allocated basis, and closing sales receive the entire remaining basis. Splits
preserve basis and reject fractional-millionth results. An immediate reversal
appends exact inverse postings without rewriting history.
