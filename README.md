# einvoicectl

A small EN 16931 / ZATCA pre-check for agents, in Go.

> Pre-check for a **subset** of EN 16931 / ZATCA UBL rules (22 rules listed in docs/rules.md). Not a compliance certificate. Does not check hashes or signatures, does not validate against XSD or Schematron, does not submit to Fatoora, Peppol, KSeF or SDI. Not affiliated with or endorsed by ZATCA.

**Status:** early scaffold. No rules are implemented yet, and there is no release.

## Build from source

Requires Go 1.25 or later.

```sh
go build ./cmd/einvoicectl
./einvoicectl version
./einvoicectl rules
```

## TODO

| Item | Milestone | Status |
|---|---|---|
| CLI scaffold, `version`, `rules` | W0 | done |
| Rule types, catalog, generated `docs/rules.md` | W0 | done |
| Hardened UBL parser, engine, first 8 rules, `check` | W1 | todo |
| Remaining 14 rules, `explain`, `qr decode`, MCP server | W2 | todo |
| Differential check against official validators, v0.1.0 | W3 | todo |
| `batch` | W4 | todo |

## License

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
