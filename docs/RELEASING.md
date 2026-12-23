# Releasing Meld (macOS alpha)

`.github/workflows/release.yml` builds an ad-hoc signed Apple Silicon `.dmg` on `macos-latest` and publishes it as a GitHub prerelease. Users who install that `.dmg` need **no Telegram credentials**; the API values are compiled into the binary by CI. This is the plug-and-play path.

## One-time setup

1. **Telegram API credentials.** Create an app at [my.telegram.org](https://my.telegram.org) → **API development tools**.
2. **Add repository secrets** (Settings → Secrets and variables → Actions, or CLI):

   ```sh
   gh secret set MELD_TG_API_ID
   gh secret set MELD_TG_API_HASH
   ```

   Both commands prompt for the value, so nothing lands in shell history or git. The workflow fails early with a clear error if either is missing.
3. Make sure Actions are enabled (Settings → Actions → General) and `GITHUB_TOKEN` has the default write access used by `contents: write`.

> [!IMPORTANT]
> All official builds share one Telegram `api_id` / `api_hash`. They identify the Meld application, not a user account. If the credentials leak or get rate-limited, delete the app on my.telegram.org, create a new one, and update both secrets before the next release.

## Version and tag

The release tag is `v` + the `version` in `src-tauri/tauri.conf.json` (`tauri-action` uses `tagName: v__VERSION__`). CI enforces matching versions across `package.json`, `src-tauri/tauri.conf.json`, and `src-tauri/Cargo.toml`; also increment `bundleVersion` in `src-tauri/tauri.conf.json`.

```sh
# 1. bump version in package.json, src-tauri/tauri.conf.json (+ bundleVersion), and src-tauri/Cargo.toml
git switch main
git pull

# 2. commit
git commit -am "chore(release): v0.1.0-alpha.X"

# 3. tag the same version and push both
git tag v0.1.0-alpha.X
git push origin main --tags
```

Alternatively run the workflow manually for the current default branch:

```sh
gh workflow run "Release macOS Alpha"
gh run watch
```

## Release notes for alpha.2 and later

Every release from `v0.1.0-alpha.2` on carries the schema upgrade. `meld.db` moves to `user_version = 1` on first launch, writes a backup under `engine/backups/`, and **older builds cannot open the upgraded database**. Release notes must say so, and must mention the one-time data-path move from `org.meld.android` to `org.meld.app` for anyone who ran a pre-alpha dev build. Never ship a build without a successful backup path in the release notes smoke test.

## Verify the release

1. `gh run list --workflow "Release macOS Alpha"` shows a successful run.
2. `gh release view v0.1.0-alpha.X` shows a prerelease with the `.dmg` and `SHA256SUMS.txt` assets.
3. On a clean machine or a fresh macOS user:
   - download the `.dmg`, drag to Applications, and open it with right-click → **Open** (Gatekeeper bypass),
   - confirm WhatsApp QR linking works,
   - confirm **Telegram linking works without exporting any environment variables** (this proves the credentials were baked in),
   - confirm the version in the app matches the tag.

## Failure modes

| Symptom | Cause / fix |
| :--- | :--- |
| Workflow stops at “Verify Telegram build secrets” | `MELD_TG_API_ID` or `MELD_TG_API_HASH` is missing; set both secrets |
| Release tag does not match the app version | Tag must be `v` + `tauri.conf.json` version, for example `v0.1.0-alpha.3` |
| Build succeeds but Telegram says credentials are required | Secret values are empty or whitespace; re-set them and re-run |
| DMG is published but “damaged” on first open | Expected for ad-hoc signing; use right-click → **Open** or `xattr -cr /Applications/Meld.app` |
| `macos-latest` architecture changed | The workflow targets `aarch64-apple-darwin`; verify the runner is Apple Silicon before changing targets |

## After release

- The README already points at the latest [Releases](https://github.com/Abdulzizi/meld/releases) page; no link update is needed.
- Update any checked boxes in [ROADMAP.md](./ROADMAP.md) (R1) only after a tagged build installs and links both networks.
- Close the release plan or roadmap package per [plans/README.md](./plans/README.md), then move the plan to `plans/done/`.
- Announce the alpha with the Gatekeeper and account-risk warnings from the release body, not a bare download link.
