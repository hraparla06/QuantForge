# Data sources and rights

| Source | Role | Conditions |
| --- | --- | --- |
| Synthetic CSV and generated releases | Offline market data and evidence fixtures | Deterministic, clearly labeled and authored for the project. Introduce fixtures alongside their first consumers. |
| User-supplied CSV | Optional price and holdings imports | Require provenance and describe adjustment and timestamp conventions. The user must have permission to use the records. |
| SEC EDGAR | Optional submissions and XBRL facts | Use a descriptive User-Agent, conservative rate limit below the SEC ceiling, provenance and revision history. |
| FRED and ALFRED | Optional macro data and vintages | Requires an API key. Check each series for coverage and rights. |
| Alpaca Basic | Candidate optional equity feed | Verify eligibility, feed coverage, and redistribution restrictions before enabling. |
| Issuer releases and permitted RSS | Optional research evidence | Keep only authorized metadata or excerpts. Source documents are untrusted inputs. |

- [SEC EDGAR APIs](https://www.sec.gov/search-filings/edgar-application-programming-interfaces)
- [SEC access guidance](https://www.sec.gov/search-filings/edgar-search-assistance/accessing-edgar-data)
- [FRED API terms](https://fred.stlouisfed.org/docs/api/terms_of_use.html)
- [Alpaca market data FAQ](https://docs.alpaca.markets/us/docs/market-data-faq)
