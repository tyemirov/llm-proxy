# Dictator Speech v1 schemas

These seven files are the Speech v1 contract of [Dictator](https://github.com/tyemirov/dictator).

- Source path: `proto/dictator/speech/v1`
- Source snapshot: Dictator F001, which adds `SYNTHESIS_TEXT_FORMAT_HIGGS_CONTROL_TOKENS = 3` to the Speech v1 contract. The seven local schemas are the build inputs.
- Schema SHA-256: `82cefc37934e7d6592e1b519af1be01f090ff6add9e2aeedf2025990481cedee` for `cat proto/dictator/speech/v1/*.proto | shasum -a 256` in filename order.
- [P003 grammar fixtures](../internal/proxy/testdata/higgs-controls-v1.json) come from Dictator's `docs/higgs-controls-v1.json`.
- Generated Go package: `internal/dictatorspeech`

Dictator owns these files. Do not edit them here.

To adopt a new snapshot, copy the seven schemas and the matching grammar fixture from Dictator. Update the snapshot and digest above, then run the following commands.

```bash
make generate-dictator-bindings
make check-dictator-bindings
make test-dictator
```

`make check-dictator-bindings` generates the bindings again and fails when they differ from the committed files.
The template `buf.gen.yaml` pins both Go plugins, and the Makefile pins Buf.
