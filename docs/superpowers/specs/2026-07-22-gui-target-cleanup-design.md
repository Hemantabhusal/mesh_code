# GUI Target Cleanup Design

## Scope

- Keep all four PlatformIO node profiles. Profiles B and C remain inactive
  unless explicitly selected; the default build remains Node A only.
- Remove the redundant `make client` alias and expose `make gui` as the only
  desktop application launch target.
- Update the README launch example to use `make gui`.
- Preserve historical B/C hardware and build evidence in the progress files.

## Verification

- Confirm `make -n gui` resolves to the existing Go/Fyne launch command.
- Confirm `make -n client` fails because the alias no longer exists.
- Run the Go test suite and verify Node A and Node Z firmware profiles compile.

