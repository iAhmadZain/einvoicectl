# einvoicectl

A small EN 16931 / ZATCA pre-check for agents, in Go.

> Pre-check for a **subset** of EN 16931 / ZATCA UBL rules (22 rules listed in docs/rules.md). Not a compliance certificate. Does not check hashes or signatures, does not validate against XSD or Schematron, does not submit to Fatoora, Peppol, KSeF or SDI. Not affiliated with or endorsed by ZATCA.

**Status:** v0.1.0, the first tagged release. 22 rules are implemented.
`--profile en16931` runs 17 of them and `--profile zatca` runs all 22. How the
results compare with the official validators, including every disagreement, is in
[docs/differential.md](docs/differential.md).

## Install

Prebuilt archives for linux/darwin on amd64/arm64 (with `SHA256SUMS`) are on
[the Releases page](https://github.com/iAhmadZain/einvoicectl/releases). With Go
1.25 or later:

```sh
go install github.com/iAhmadZain/einvoicectl/cmd/einvoicectl@v0.1.0
```

## Build from source

Requires Go 1.25 or later.

```sh
go build ./cmd/einvoicectl
./einvoicectl check testdata/good.xml
./einvoicectl check testdata/zatca_good.xml --format json
./einvoicectl explain EINV-CO-017
./einvoicectl qr decode <base64|file>
./einvoicectl rules
```

`--profile auto` (the default) picks `zatca` when `cbc:ProfileID` is
`reporting:1.0`, otherwise `en16931`. Exit codes: 0 clean, 1 findings, 2 usage or
unreadable input, 3 internal.

Rules are listed in [docs/rules.md](docs/rules.md); what each one rests on is in
[docs/provenance.md](docs/provenance.md). `scripts/build-demo.sh` rebuilds the
demo data under `site/`.

## MCP server

`einvoicectl mcp` serves four tools over stdio: `validate_invoice`,
`explain_rule`, `list_rules` and `decode_zatca_qr`. Install the binary from a
clone with `go install ./cmd/einvoicectl` (make sure `$(go env GOPATH)/bin` is on
your `PATH`), then add it to your client:

```json
{"mcpServers":{"einvoicectl":{"command":"einvoicectl","args":["mcp"]}}}
```

`validate_invoice` takes the invoice as XML text. To let it read files too, add
`"--allow-dir", "/absolute/path/to/invoices"` to `args`; it then accepts `.xml`
files under that directory only.

The binary makes no network calls; when you call it from an AI assistant, the invoice content (or any values echoed in findings) is returned to that assistant's model provider.

The limits above apply to every tool: a subset of the rules, no hash or signature
verification, and nothing is ever submitted to Fatoora, Peppol, KSeF or SDI.

## FAQ

### Why not the official ZATCA SDK?

Use it for what it does: it is ZATCA's own validator, written in Java, and it also
handles signing. einvoicectl is a different tool: a single binary that runs a
small subset of checks quickly and returns findings an agent or a CI job can
read. It hashes nothing and signs nothing, and a clean result here does not mean
ZATCA will accept the invoice. Use both.

## TODO

| Item | Milestone | Status |
|---|---|---|
| CLI scaffold, `version`, `rules` | W0 | done |
| Rule types, catalog, generated `docs/rules.md` | W0 | done |
| Hardened UBL parser, engine, first 8 rules, `check` | W1 | done |
| Remaining 14 rules, `explain`, `qr decode`, demo page | W2 | done |
| MCP server | W2 | done |
| Differential check against official validators | W3 | done |
| v0.1.0 release | W3 | done |
| `batch` | W4 | todo |

## License

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
