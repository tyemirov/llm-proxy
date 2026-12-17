# Repository Policy Sections

## Selected Manifest Contract

Apply this section when the task changes or validates a selected application manifest.

- Keep the selected application manifest versionless.
- Keep `owner`, `release`, and `lifecycle` as the required baseline fields.
- Use the fixed `artifacts`, `publications`, and `targets` catalogs.
- Use explicit identity lists and ordered command lists.
- Declare CI and execution policy in the selected manifest's `lifecycle` field.
- After this cutover, accept each manifest that an earlier versionless gateway accepted.
- Keep each accepted field name, type, requirement, and function.
- A field added to an existing shape must be optional.
- A field added to an existing shape must have one canonical default.
- Normalize that default before manifest identity calculation.
- Add a declaration kind only with one closed shape.
- Reject unknown fields and `schema_version`.

## Static Website Hosting

Apply this section to deployment or publication work for a browser frontend.

- Use GitHub Pages as the production host for each deployable browser frontend.
- Declare the browser frontend with a `targets.github_pages.sites[]` declaration in `.mprlab/deploy/resources.yml`.
- Use `gh-pages` as the publication branch.
- The GitHub Pages repository can differ from the application repository.
- Keep API and service routes on hostnames that differ from the website hostname.
- Reserve the GitHub Pages domain and its `www` hostname for GitHub Pages.
- Treat a container as an artifact source only when its static output goes to GitHub Pages.
- Verify publication through the public website and `/.mprlab-release.json`.
- Run the Governor check after each selected manifest change and before each release, publish, or deploy operation.

## Repository CI Requirements

- During development, run only the tests and checks relevant to the change. Choose the smallest Make targets that exercise the affected behavior. Apply this rule through review, issue completion, and pull request preparation, regardless of which files changed.
- Run `make ci` only as part of `make deploy` when the user authorizes deployment, or separately when the user explicitly requests full CI for the current task. Leave deployment CI to `fwd`. Apply the same rule to scripts, wrappers, and delegated work.
- A reference to full CI in an issue, plan, or runbook does not authorize a standalone run. Complete development with the relevant focused checks. Keep deployment a separate operator action.
- For documentation, check the changed prose and links. For governance changes, run the Governor check and `git diff --check`. For deployment manifest changes, check the manifest with Governor and `make test-installed-fwd`.
- Keep the GitHub Actions unit workflow in `.github/workflows/unit-tests.yml`. On every pull request and every push to `master`, it runs only the Go unit suite and requires 100% coverage. All other checks run in `make ci`, which `make deploy` runs.
