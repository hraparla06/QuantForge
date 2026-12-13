# 0004 Point-in-time availability

Preserve effective, published, first-observed and ingested times plus immutable revision identifiers. Pin the snapshot and availability policy for each replay. Treat uncertain date-only source timestamps conservatively. Preserve corrections as new revisions.

Using effective dates alone can make facts available before publication. Keeping only the latest revision breaks repeatability and can introduce lookahead.
