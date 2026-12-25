# Dictator Speech v1 schemas

These seven files are the Speech v1 contract of [Dictator](https://github.com/tyemirov/dictator).

- Source path: `proto/dictator/speech/v1`
- Source revision: `2f45786665c30c039be084ce57df7136a6545625`, the value of `SCHEMA_COMMIT` in Dictator's `scripts/generate_grpc_stubs.py`
- Generated Go package: `internal/dictatorspeech`

Dictator owns these files. Do not edit them here.

To adopt a new revision, copy the seven files from that revision, change the revision above, and run:

```bash
make generate-dictator-bindings
```

`make check-dictator-bindings` generates the bindings again and fails when they differ from the committed files.
The template `buf.gen.yaml` pins both Go plugins, and the Makefile pins Buf.
