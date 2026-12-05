# How to work in this repository

## Layout — keep to it

- The program's code lives **only in `app/`**. The repository root is for documentation
  (`README.md`, `CHANGELOG.md`, `LICENSE`, `docs/`) and the build scripts.
- Never add a new `.go` file in the root and never put helper files there. A new source file
  goes into `app/`, unless it is documentation.
- One file, one job. Do not add functions to `app/main.go`, `app/gui_app.go` or to any file
  whose job is already something else. A new feature starts a new file.
- Everything the build needs (icon, window resources, test fixtures) lives inside `app/`.
  Sound decoding and encoding have their own folder, `audio/`, with their own tests.

## Changes

- Every change ends with a green `go build ./...` and `go test ./...`
  (the audio libraries in `_libs` must be built first — see `docs/DOCUMENTATION.md`).
- Never touch `.gitignore` to slip built programs, packs or conversion output into the repo.
- Write the user-facing description of your change in `CHANGELOG.md` and the behaviour
  description in `docs/DOCUMENTATION.md` — both in English, without engineering jargon.
- Code comments, commit messages and file names are English too.
