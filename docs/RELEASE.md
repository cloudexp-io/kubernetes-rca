# Semantic Versioning

This project uses automatic semantic versioning based on [Conventional Commits](https://www.conventionalcommits.org/).

**Current Status: Beta Releases**

The project is currently in beta phase and uses beta versioning format: `v0.x.x-beta.N`

## How It Works

The release workflow automatically:
1. Analyzes commits since the last release
2. Determines the version bump type based on commit messages
3. Creates a git tag and GitHub release (marked as prerelease)
4. Starts from version **0.1.0-beta.1**

## Beta Versioning Format

Beta versions follow the format: `v0.MAJOR.MINOR-beta.PATCH`

- **Base version** (e.g., `0.1.0`): Changes when features or fixes are added
- **Beta number** (e.g., `.1`, `.2`, `.3`): Increments for each release within the same base version

### Examples:
- `v0.1.0-beta.1` → `v0.1.0-beta.2` (same base, increment beta number)
- `v0.1.0-beta.2` → `v0.2.0-beta.1` (new feature, reset beta to 1)
- `v0.1.0-beta.3` → `v0.1.1-beta.1` (bug fix, reset beta to 1)

## Version Bump Rules

The base version is automatically bumped based on commit message prefixes:

- **Major** (0.1.0 → 0.2.0): Breaking changes
  - Commits with `BREAKING CHANGE:` in the footer
  - Commits with `feat!:` or `major:` prefix
  - Beta number resets to `.1`
  
- **Minor** (0.1.0 → 0.2.0): New features
  - Commits with `feat:` prefix
  - Beta number resets to `.1`
  
- **Patch** (0.1.0 → 0.1.1): Bug fixes
  - Commits with `fix:` prefix
  - Beta number resets to `.1`

- **Beta increment**: If no conventional commits are found, the beta number increments (e.g., `0.1.0-beta.1` → `0.1.0-beta.2`)

## Commit Message Format

Use conventional commit format:

```
<type>(<scope>): <subject>

<body>

<footer>
```

### Examples

```bash
# Major version bump (breaking change)
# v0.1.0-beta.2 → v0.2.0-beta.1
git commit -m "feat!: change API response format"

# Minor version bump (new feature)
# v0.1.0-beta.3 → v0.2.0-beta.1
git commit -m "feat: add support for custom notifiers"

# Patch version bump (bug fix)
# v0.1.0-beta.2 → v0.1.1-beta.1
git commit -m "fix: resolve memory leak in event collector"

# Beta increment (no conventional commits)
# v0.1.0-beta.1 → v0.1.0-beta.2
git commit -m "docs: update README"
```

## Manual Release

You can manually trigger a release from the GitHub Actions tab:
1. Go to Actions → Release workflow
2. Click "Run workflow"
3. Select the branch and click "Run workflow"

## Version File

The `VERSION` file contains the current base version (0.1.0-beta). This is used as a fallback if no git tags exist yet.

## Workflow

1. Developer makes commits using conventional commit format
2. Push to `main`/`master` branch
3. CI workflow runs and must pass
4. Release workflow automatically:
   - Analyzes commits
   - Calculates next version (beta format)
   - Creates git tag (e.g., `v0.1.0-beta.1`)
   - Creates GitHub release (marked as prerelease)
5. Build-and-push workflow runs and builds Docker images with the new version tag
   - Beta releases do NOT get tagged as `latest`
   - Images are tagged with the full beta version (e.g., `v0.1.0-beta.1`)

## Beta Release Notes

- All releases during beta phase are marked as **prerelease** on GitHub
- Docker images are available but not tagged as `latest`
- When ready for production, the first stable release will be `v1.0.0`
