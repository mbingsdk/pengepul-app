# Lame identifier transition

New installs use `id.lame.app` (debug suffix `.debug`), `lame.db`,
`lame.local/backend`, `@lame/admin-web`, Compose project `lame`, and PostgreSQL
user/database `lame`. Business IDs, device IDs, operation IDs, migration SQL,
and monetary/source hashes do not change. The repository remote and historical
GitHub links retain their real names until the repository itself is renamed.

## Existing Android pilot installations

Changing application ID creates a separate Android installation. It cannot read
the old app's Room database or Android Keystore. Do not uninstall, clear storage,
copy encrypted credential preferences, or re-provision a device as a rename step.
A new device credential cannot take over an old writer's sessions.

Use the compatibility build for an **in-place** update of an existing installation:

```sh
npm run check:android -- -PlegacyInstall=true
adb install -r android/app/build/outputs/apk/debug/app-debug.apk
```

Use the original signing certificate and the same debug/release variant. A
different developer's debug key is not interchangeable. If Android rejects the
signature or version, stop; never work around it by uninstalling. All UI and
current source packages use Lame, while this build retains `id.pengepul.app` and
`pengepul.db` to preserve the UID, Room data, DataStore and Keystore credential.
`LameWorkerFactory` translates the two historical persisted WorkManager class
names to current Lame workers. WorkManager uses this factory through the
application's configuration provider; its default startup initializer is removed.
There is no `id/pengepul` source directory. The literal old names in that mapping,
the legacy install ID/database name, credential compatibility and historical
schemas are intentional migration identifiers, not active branding. Existing
Room versions migrate additively through the current version; no data is reset.

Verify the same business/device, sessions, entry/correction counts and pending
queue before/after upgrade; test reopen offline, then synchronize and verify
receipts. Keep the old signing key and rollback APK privately. Do not run
instrumentation tests on a pilot phone: the test runner may uninstall app data.
The automated compatibility tests use a disposable emulator:

```sh
npm run test:android:device -- -PlegacyInstall=true
npm run check:android
npm run test:android:device
```

The last two commands restore and verify the default new-ID build. Cross-UID
transfer from an existing pilot to `id.lame.app` is **not automated or claimed**.
Keep that pilot on the supported compatibility build until a supervised transfer
can preserve the complete Room snapshot/outbox, re-encrypt its original credential
under the new UID and verify a single active writer. Merely draining the queue
does not reconstruct old local sessions on a fresh app. Do not use both installs
with the same device credential. New pilots can use the new-ID build immediately.

## Existing local PostgreSQL data

The default named volume is now `lame_postgres_data`. Docker does not rename or
copy `pengepul_postgres_data` automatically. Root `db:up`, `db:migrate` and
`db:rollback` refuse to silently create a new default database when only that
legacy volume exists. Direct Docker commands bypass that guard; follow this
procedure. Never run `down --volumes` on the source.

1. Stop backend processes and other writers. Retain the original private `.env`.
   With its original credentials, `docker compose -p pengepul up -d --wait postgres`
   reopens the old project/volume. Confirm that this is the expected source.
2. Create a separate ignored `.cache/lame-transition.env` using `.env.example`,
   user/database `lame`, a fresh random password and an unused loopback port
   (for example 5434). Do not overwrite `.env`. Restrict this file and subsequent
   dump files to the operator's account; Node file modes do not set Windows ACLs.
3. Start the empty target without running migrations first:

   ```sh
   docker compose -p lame --env-file .cache/lame-transition.env up -d --wait postgres
   node scripts/transition-postgres.mjs --source-container pengepul-postgres-1 --source-user pengepul --source-db pengepul --target-container lame-postgres-1 --target-user lame --target-db lame --output .cache/lame-transition.dump
   ```

   Substitute the actual source names from the original installation. The tool
   requires explicit names, distinct containers, a clean source migration and an
   empty target. It uses PostgreSQL custom dump/transactional restore without old
   ownership/ACLs, so restored objects belong to the target role. It verifies
   every public table's row count and order-independent row-content digest,
   including credentials, identities, receipts and migration history, and checks
   that source data did not change. No password/token or row payload is printed.
   An existing output file or nonempty destination is rejected. On failure the
   source remains intact; do not switch clients. Restore failure rolls back its
   transaction; a later verification failure leaves the target for investigation.
4. After successful verification, retain a private backup of the original `.env`,
   switch local `.env` to the target configuration, then run `npm run db:migrate`
   to apply any newer migrations. Start the backend, verify `/healthz` and check
   representative tenant/session/correction/receipt data before allowing writers.
   Stop the old project with `docker compose -p pengepul stop postgres`; keep its
   volume and dump until acceptance. No source volume is automatically deleted.
5. Rollback before target writes means stopping target/backend and restoring the
   original configuration/project. After any target writes, do not switch back to
   the stale source: stop writers and perform a supervised reconciliation/copy.

This tool is for the local pilot's PostgreSQL application schema, not a general
production cluster migration (roles, external extensions and grants need separate
review). Custom Compose projects/volume names need an operator to identify the
source explicitly. `LAME_ALLOW_EMPTY_DATABASE=true` explicitly bypasses the default
guard for a deliberately independent empty environment; it does not migrate data.

`npm run verify:infra` rehearses copy/restore with isolated containers, verifies
exact BIGINT/JSON data, and checks that retry into a nonempty target is rejected.
It also runs the existing migrations, integration, rollback and health checks.
